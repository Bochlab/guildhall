package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bochlab/guildhall/internal/backup"
)

// olderSchema is the first n schema files.
func olderSchema(t *testing.T, n int) fstest.MapFS {
	t.Helper()
	files, err := os.ReadDir("../db/schema")
	checkFixture(t, err)
	out := fstest.MapFS{}
	for _, f := range files {
		if f.Name() < fmt.Sprintf("%04d", n+1) {
			b, err := os.ReadFile("../db/schema/" + f.Name())
			checkFixture(t, err)
			out[f.Name()] = &fstest.MapFile{Data: b}
		}
	}
	return out
}

// tableColumns is a table and its columns, as the manifest of a backup lists them.
type tableColumns struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
}

// asOf makes of a backup the one that a Guildhall of schema n would have made of the same records.
func asOf(t *testing.T, file []byte, n int) ([]byte, []tableColumns) {
	t.Helper()
	empty := newEmptyApp(t)
	empty.open()
	empty.pool.UseSchema(olderSchema(t, n))
	checkFixture(t, empty.pool.Migrate(t.Context()))
	tables, err := empty.pool.Tables(t.Context(), empty.pool)
	checkFixture(t, err)
	var then []tableColumns
	for _, name := range tables {
		if name == "schema_version" {
			continue
		}
		rows, err := empty.pool.QueryContext(t.Context(), "SELECT * FROM "+name+" WHERE false")
		checkFixture(t, err)
		columns, err := rows.Columns()
		checkFixture(t, err)
		checkFixture(t, rows.Close())
		then = append(then, tableColumns{name, columns})
	}
	keep := map[string][]int{} // the places of the older columns in a newer row
	out := rewrite(t, file, func(name string, body []byte) (string, []byte) {
		if name == "manifest.json" {
			var m map[string]any
			checkFixture(t, json.Unmarshal(body, &m))
			var now struct{ Tables []tableColumns }
			checkFixture(t, json.Unmarshal(body, &now))
			for _, was := range then {
				i := slices.IndexFunc(now.Tables, func(x tableColumns) bool { return x.Name == was.Name })
				for _, c := range was.Columns {
					keep[was.Name] = append(keep[was.Name], slices.Index(now.Tables[i].Columns, c))
				}
			}
			m["schema"], m["tables"] = n, then
			b, err := json.Marshal(m)
			checkFixture(t, err)
			return name, b
		}
		if name == "db/last-ids.json" {
			last := map[string]int64{}
			checkFixture(t, json.Unmarshal(body, &last))
			for table := range last {
				if keep[table] == nil {
					delete(last, table)
				}
			}
			b, err := json.Marshal(last)
			checkFixture(t, err)
			return name, b
		}
		if !strings.HasPrefix(name, "db/") {
			return name, body
		}
		places := keep[path.Base(path.Dir(name))]
		if places == nil {
			return "", nil
		}
		var lines bytes.Buffer
		for line := range bytes.Lines(body) {
			var row, old []json.RawMessage
			checkFixture(t, json.Unmarshal(line, &row))
			for _, i := range places {
				old = append(old, row[i])
			}
			b, err := json.Marshal(old)
			checkFixture(t, err)
			lines.Write(append(b, '\n'))
		}
		return name, lines.Bytes()
	})
	return out, then
}

// recordsIn are the rows of tables, by the columns named alone: SELECT * would find what a newer schema added.
func (a *app) recordsIn(tables []tableColumns) map[string][]string {
	a.t.Helper()
	out := map[string][]string{}
	for _, x := range tables {
		out[x.Name] = slices.Sorted(slices.Values(a.dbRows("SELECT " + strings.Join(x.Columns, ", ") + " FROM " + x.Name)))
	}
	return out
}

// changesIn are the requests that change something in Ludus since the first n.
func (a *app) changesIn(n int) []string {
	var out []string
	for _, c := range a.ludus.Calls()[n:] {
		if c.Method != "GET" {
			out = append(out, c.Method+" "+c.Path)
		}
	}
	return out
}

// nobodyGains checks that the runs from before are their Instructor's alone, besides the Admins, and all of their seats open.
func (a *app) nobodyGains(admin string, others, runs []string) {
	a.t.Helper()
	for _, path := range runs {
		_, list := a.list(admin, path)
		who := list[0]["runners"].(map[string]any)
		if got := sliceOf(who["people"]); who["by"] != "named" || len(got) != 1 || got[0].(map[string]any)["email"] != "coach@example.com" || who["lead"].(map[string]any)["email"] != "coach@example.com" {
			a.t.Errorf("%s is run by %v", path, who)
		}
		for _, x := range sliceOf(list[0]["seats"]) {
			if x := x.(map[string]any); x["access"] != "open" {
				a.t.Errorf("a seat of %s is %v", path, x["access"])
			}
		}
		for _, email := range others {
			if s, body, _ := a.raw("GET", path, a.signIn(email)); s != 403 && strings.TrimSpace(body) != "[]" {
				a.t.Errorf("%s reads %s: %d %s", email, path, s, body)
			}
		}
	}
}

// An installation with an ended run, a live seat, a private draft and a released result is upgraded from the schemas before,
// or recovered beside the one that still runs. Nothing it holds changes, a fenced copy calls no Ludus and starts no job, and
// what is sent again makes no second Range.
func TestAnActiveSimulationSurvivesUpgradeAndRecovery(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	checkFixture(t, os.WriteFile(a.dataDir+"/secret.key", []byte(a.secret), 0o600))
	coach := a.addPerson("coach@example.com", false, true)
	alex, bea := a.addPerson("alex@example.com", false, false), a.addPerson("bea@example.com", false, false)
	people := []any{a.personID(admin, "alex@example.com"), a.personID(admin, "bea@example.com")}
	// Who teaches a Class of theirs or runs their Organization has no part in the runs, before or after.
	others := []string{"other@example.com", "soc-owner@example.com"}
	other := a.addPerson(others[0], false, true)
	class := a.must(201, a.newClass(other, "Evening"))["id"]
	soc := a.organization(admin, "SOC", others[1])
	for i, email := range []string{"alex@example.com", "bea@example.com"} {
		if r := a.joinClass(other, people[i], class); r.status >= 300 {
			t.Fatal(r.status)
		}
		soc.invites(soc.owner, map[string]any{"list": email})
	}
	a.approvedKali(admin)
	course := a.publicCourse(admin, "capture", ctfCourse())
	draft := a.publicCourse(admin, "journal", twoActsCourse("Journal"))
	const notebook = "/api/learn/courses/journal/notebook"
	a.must(204, a.do("POST", notebook, map[string]any{"viewer": people[0], "version": draft, "revision": 0, "notes": "private notes", "report": "private draft"}, "Cookie", alex))
	a.must(200, a.do("POST", fmt.Sprintf("/api/courses/%v/guide", course), map[string]any{"revision": 0, "notes": "Watch the clock"}, "Cookie", admin))
	_, choices := a.list(admin, "/api/forge/scenarios/choices")
	i := slices.IndexFunc(choices, func(c map[string]any) bool { return c["courseId"] == course })
	choices[i]["name"], choices[i]["description"] = "Capture", "Find both flags."
	scenario := a.must(200, a.do("POST", "/api/forge/scenarios", choices[i], "Cookie", admin))["id"]
	run := func(name string) string {
		id := a.must(200, a.do("POST", "/api/teach/simulations", map[string]any{"scenarioId": scenario, "name": name, "people": people, "startsAt": time.Now().Add(time.Hour)}, "Cookie", coach))["id"]
		return fmt.Sprintf("/api/teach/simulations/%v", id)
	}
	seats := func(app *app, cookie, path string) (out []map[string]any, review any) {
		_, list := app.list(cookie, path)
		for _, x := range list[0]["seats"].([]any) {
			out = append(out, x.(map[string]any))
		}
		return out, list[0]["review"]
	}
	act := func(app *app, cookie, path, action string, more map[string]any) resp {
		_, review := seats(app, cookie, path)
		body := map[string]any{"review": review}
		for k, v := range more {
			body[k] = v
		}
		return app.do("POST", path+"/"+action, body, "Cookie", cookie)
	}
	live := func(path string) {
		a.must(200, act(a, coach, path, "deploy", nil))
		both, _ := seats(a, coach, path)
		for _, x := range both {
			a.waitState(admin, x["rangeId"].(float64), "deploying")
		}
		for range both {
			a.ludus.FinishDeploy(a.deployingRange(), "SUCCESS")
		}
		for _, x := range both {
			a.waitState(admin, x["rangeId"].(float64), "deployed")
		}
		a.must(200, act(a, coach, path, "launch", nil))
		n := strings.TrimPrefix(path, "/api/teach/")
		a.must(202, a.do("POST", "/api/learn/"+n+"/submit", map[string]any{"rangeId": both[0]["rangeId"], "action": newAction(), "answers": map[string]string{"small": "abc"}}, "Cookie", alex))
		eventually(t, "graded", func() bool { both, _ := seats(a, coach, path); return both[0]["counted"] != nil })
	}
	ended, active := run("Last week"), run("Today")
	live(ended)
	a.must(200, act(a, coach, ended, "end", nil))
	eventually(t, "the first run's Ranges gone", func() bool {
		both, _ := seats(a, coach, ended)
		return both[0]["cleanup"] == "removed" && both[1]["cleanup"] == "removed"
	})
	a.must(200, a.do("POST", ended+"/help", map[string]any{"action": "feedback", "personId": people[0], "feedback": "Well found."}, "Cookie", coach))
	live(active)
	a.must(200, a.do("POST", strings.Replace(active, "teach", "learn", 1)+"/help", map[string]any{"task": "Connection"}, "Cookie", bea))
	eventually(t, "no job left", func() bool {
		return a.count("SELECT count(*) FROM jobs WHERE kind IN ('range','destroy','grade')") == 0
	})

	views := func(app *app, admin, coach, alex, bea string) []string {
		var out []string
		for _, x := range [][2]string{{ended, coach}, {active, coach}, {ended, admin}, {active, admin}, {strings.Replace(ended, "teach", "learn", 1), alex}, {strings.Replace(active, "teach", "learn", 1), alex},
			{strings.Replace(active, "teach", "learn", 1), bea}, {"/api/ranges", alex}, {"/api/forge/scenarios", admin}} {
			status, list := app.list(x[1], x[0])
			for _, run := range list {
				delete(run, "review") // rests on the login's own answer
			}
			b, _ := json.Marshal(list)
			out = append(out, fmt.Sprint(x[0], status, string(b)))
		}
		for _, x := range [][2]string{{notebook, alex}, {ended + "/guide", coach}, {"/api/learn/history/page", alex}, {"/api/teach/simulations/page", coach}} {
			b, _ := json.Marshal(app.must(200, app.do("GET", x[0], nil, "Cookie", x[1])))
			out = append(out, x[0]+string(b))
		}
		return out
	}
	before := views(a, admin, coach, alex, bea)
	code, file, msg := a.backupCmd(nil, "backup")
	if code != 0 {
		t.Fatal(msg)
	}
	a.rg.Stop(t.Context()) // the original stays stopped, or the copy fenced
	calls := len(a.ludus.Calls())

	for _, from := range []int{14, 15} {
		older, tables := asOf(t, file, from)
		b := newEmptyApp(t)
		b.open()
		b.ludus, b.vm, b.cfg, b.secret = a.ludus, a.vm, a.cfg, a.secret
		b.pool.UseSchema(olderSchema(t, from))
		if _, err := backup.Restore(t.Context(), b.pool, b.dataDir, bytes.NewReader(older)); err != nil {
			t.Fatal(err)
		}
		was := b.recordsIn(tables)
		if len(was["simulation_seats"]) != 4 || len(was["simulations"]) != 2 || len(was["attempts"]) != 2 {
			t.Fatalf("not the records of the fixture: %v", was)
		}
		b.pool.UseSchema(os.DirFS("../db/schema"))
		if err := b.pool.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
		if now := b.recordsIn(tables); !reflect.DeepEqual(now, was) {
			for name := range was {
				if !reflect.DeepEqual(now[name], was[name]) {
					t.Errorf("the upgrade from %d changed %s\n%v\nto\n%v", from, name, was[name], now[name])
				}
			}
			t.FailNow()
		}
		signedIn := func() []string {
			return []string{b.signIn(adminEmail), b.signIn("coach@example.com"), b.signIn("alex@example.com"), b.signIn("bea@example.com")}
		}
		same := func(when string) (c []string) {
			c = signedIn()
			after := views(b, c[0], c[1], c[2], c[3])
			for i := range before {
				if after[i] != before[i] {
					t.Fatalf("%s, from schema %d:\n%s\nwas\n%s", when, from, after[i], before[i])
				}
			}
			return c
		}

		b.fenced = true
		b.start()
		c := same("fenced")
		b.nobodyGains(c[0], others, []string{ended, active})
		for _, x := range []struct {
			as     string
			action string
			more   map[string]any
		}{{c[1], "deploy", nil}, {c[1], "deploy", map[string]any{"personId": people[0]}}, {c[1], "launch", nil}} {
			b.must(409, act(b, x.as, active, x.action, x.more))
		}
		b.must(200, act(b, c[1], active, "end", nil))
		time.Sleep(500 * time.Millisecond) // what a worker would have done by now: a fenced copy has none, so nothing tells
		if got := a.ludus.Calls()[calls:]; len(got) != 0 {
			t.Fatalf("the fenced copy called Ludus: %v", got)
		}
		if n := b.count("SELECT count(*) FROM jobs WHERE kind = 'destroy' AND attempts = 0"); n != 2 {
			t.Fatalf("%d removals wait on the fenced copy, want 2 that nobody began", n)
		}
	}

	// The original is gone for good, and the recovered one takes its place.
	b := newEmptyApp(t)
	b.ludus, b.vm, b.cfg, b.secret = a.ludus, a.vm, a.cfg, a.secret
	if code, _, msg := b.backupCmd(file, "restore"); code != 0 {
		t.Fatal(msg)
	}
	b.open()
	b.start()
	c := []string{b.signIn(adminEmail), b.signIn("coach@example.com"), b.signIn("alex@example.com"), b.signIn("bea@example.com")}
	if after := views(b, c[0], c[1], c[2], c[3]); !slices.Equal(after, before) {
		t.Fatalf("recovered\n%v\nwas\n%v", after, before)
	}
	b.nobodyGains(c[0], others, []string{ended, active})
	for range 2 {
		b.must(409, act(b, c[1], active, "deploy", map[string]any{"personId": people[1]}))
	}
	b.worked()
	if got := a.changesIn(calls); len(got) != 0 {
		t.Fatalf("starting on recovered records changed Ludus: %v", got)
	}
	b.must(200, act(b, c[1], active, "end", nil))
	eventually(t, "the recovered run's Ranges gone", func() bool {
		both, _ := seats(b, c[1], active)
		return both[0]["cleanup"] == "removed" && both[1]["cleanup"] == "removed"
	})
	if both, _ := seats(b, c[1], active); both[0]["counted"] == nil {
		t.Fatal("the result went with the Range")
	}
}

// A backup is made while the seats' Ranges are on their way, and the original goes on for a while. Started again from the
// backup, Guildhall finds in Ludus the Ranges it made and makes no second one. Of a person whose Ludus user is newer than
// the backup too, it can neither use nor remove the Range,
// and does not say that it did.
func TestARecoveredLaunchMakesNoSecondRange(t *testing.T) {
	t.Parallel()
	for _, known := range []bool{true, false} {
		t.Run(map[bool]string{true: "known in Ludus", false: "new in Ludus"}[known], func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			checkFixture(t, os.WriteFile(a.dataDir+"/secret.key", []byte(a.secret), 0o600))
			var alex, bea string
			path := a.practicePair(admin, admin, &alex, &bea)
			users := []string{"guildhallp2", "guildhallp3"}
			if known {
				for i, cookie := range []string{alex, bea} {
					id, _ := a.deployedKali(cookie, users[i], a.count("SELECT min(id) FROM blueprints WHERE slug = 'kali-desktop' AND status = 'approved'"))
					a.destroyed(cookie, id)
				}
			}
			inLudus := func() []string { return slices.Sorted(maps.Keys(a.ludus.Ranges())) }
			others := inLudus()
			a.rg.Stop(t.Context())
			a.must(200, a.do("POST", path+"deploy", a.reviewPair(admin), "Cookie", admin))
			x, y := a.pairSeats(admin)
			seats := []map[string]any{x, y}
			code, file, msg := a.backupCmd(nil, "backup")
			if code != 0 {
				t.Fatal(msg)
			}
			a.start()
			var made []string
			for i, seat := range seats {
				a.waitState(admin, seat["rangeId"].(float64), "deploying")
				made = append(made, rangeOf(t, a.ludus, users[i]).RangeID)
			}
			a.rg.Stop(t.Context())
			want := inLudus()

			b := newEmptyApp(t)
			b.ludus, b.vm, b.cfg, b.secret = a.ludus, a.vm, a.cfg, a.secret
			if code, _, msg := b.backupCmd(file, "restore"); code != 0 {
				t.Fatal(msg)
			}
			b.open()
			b.start()
			admin = b.signIn(adminEmail)
			for i, seat := range seats {
				if known {
					b.waitState(admin, seat["rangeId"].(float64), "deploying")
				} else {
					eventually(t, "the Range found", func() bool {
						return b.count("SELECT count(*) FROM ranges WHERE id = $1 AND number = $2", seat["rangeId"], a.ludus.Ranges()[made[i]].RangeNumber) == 1
					})
				}
				b.must(409, b.do("POST", path+"deploy", map[string]any{"review": b.reviewPair(admin)["review"], "personId": seat["personId"]}, "Cookie", admin))
			}
			if now := inLudus(); !slices.Equal(now, want) {
				t.Fatalf("Ludus has %v, and had %v", now, want)
			}
			if known {
				for i, seat := range seats {
					a.ludus.FinishDeploy(made[i], "SUCCESS")
					b.waitState(admin, seat["rangeId"].(float64), "deployed")
				}
			}
			b.must(200, b.do("POST", path+"end", b.reviewPair(admin), "Cookie", admin))
			if !known { // Ludus lets the new user delete nothing of the old one's
				for _, id := range made {
					a.ludus.FinishDeploy(id, "SUCCESS")
				}
				eventually(t, "a refused delete", func() bool { return strings.Contains(b.logs.String(), `"kind":"destroy"`) })
				x, y := b.pairSeats(admin)
				if x["cleanup"] == "removed" || y["cleanup"] == "removed" || !slices.Equal(inLudus(), want) {
					t.Fatalf("Ludus still has %v of %v, and the run says %v and %v", inLudus(), want, x["cleanup"], y["cleanup"])
				}
				return
			}
			eventually(t, "the seats' Ranges gone from Ludus", func() bool { return slices.Equal(inLudus(), others) })
		})
	}
}
