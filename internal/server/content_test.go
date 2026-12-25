package server_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/server"
)

// dbRows is every row the query gives, each as text, bytes included.
func (a *app) dbRows(query string, args ...any) []string {
	a.t.Helper()
	rows, err := a.pool.QueryContext(context.Background(), query, args...)
	if err != nil {
		a.t.Fatal(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		a.t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		row, into := make([]any, len(cols)), make([]any, len(cols))
		for i := range row {
			into[i] = &row[i]
		}
		if err := rows.Scan(into...); err != nil {
			a.t.Fatal(err)
		}
		for i, v := range row {
			if b, ok := v.([]byte); ok {
				row[i] = string(b)
			}
		}
		out = append(out, strings.TrimSpace(fmt.Sprintln(row...)))
	}
	if err := rows.Err(); err != nil {
		a.t.Fatal(err)
	}
	return out
}

// dbHolds reports whether any row of any table in Guildhall's database contains s.
func (a *app) dbHolds(s string) bool {
	a.t.Helper()
	tables, err := a.pool.Tables(context.Background(), a.pool)
	if err != nil {
		a.t.Fatal(err)
	}
	return slices.ContainsFunc(tables, func(name string) bool {
		return slices.ContainsFunc(a.dbRows("SELECT * FROM "+name), func(row string) bool { return strings.Contains(row, s) })
	})
}

// keyResets is how often Ludus was asked for a new key of its user, whoever saw it.
func (a *app) keyResets(user string) int {
	n := 0
	for _, c := range a.ludus.Calls() {
		if c.Method == "GET" && c.Path == "/api/v2/user/apikey" && c.Query.Get("userID") == user {
			n++
		}
	}
	return n
}

const keysSweep = "KeysToEnd" // the Ludus keys of who may have none any more

func TestAnInstructorsLudusKeyIsTheAdminsToAllow(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	mayHave := func(cookie string) bool {
		return a.must(200, a.do("GET", "/api/me", nil, "Cookie", cookie))["ludusKey"] == true
	}
	if !mayHave(admin) || mayHave(instructor) {
		t.Fatal("on a new install an Admin alone has a Ludus key")
	}
	r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", instructor)
	if _, made := a.ludus.User("guildhallp2"); r.status != 403 || made {
		t.Fatalf("an Instructor's key on a new install: %d %v, a Ludus user made: %t", r.status, r.body, made)
	}
	allow := func(on bool) {
		set := a.do("GET", "/api/settings", nil, "Cookie", admin).body
		set["instructorKeys"] = on
		a.must(204, a.do("POST", "/api/settings", set, "Cookie", admin))
	}
	allow(true)
	if !mayHave(instructor) {
		t.Fatal("allowed, and Profile does not offer it")
	}
	user, own := a.ludusUser(instructor), a.ludusUser(admin)
	a.rounds(keysSweep)
	if n := a.keyResets(user); n != 1 {
		t.Fatalf("%d keys made for who may have one, want the one shown", n)
	}

	// Turned off, what was shown ends, and an Admin's stays.
	allow(false)
	eventually(t, "the Instructor's key ended", func() bool { return a.keyResets(user) == 2 })
	a.rounds(keysSweep)
	if n, m := a.keyResets(user), a.keyResets(own); n != 2 || m != 1 {
		t.Fatalf("the Instructor's key was replaced %d times and the Admin's %d", n-1, m-1)
	}
	if len(a.auditOf("settings.instructor_keys_on")) != 1 || len(a.auditOf("settings.instructor_keys_off")) != 1 {
		t.Fatal("the audit does not say who allowed the keys and who ended them")
	}
	if ev := a.auditEvents(admin, url.Values{"action": {"person.end_ludus_key"}}); len(ev) != 1 || ev[0]["target"] != "ludus_user:"+user {
		t.Fatalf("the end of the key in the audit: %v", ev)
	}
}

// A shown key works in Ludus, past Guildhall's logins: it ends with the right to it, also when Ludus is away just then.
func TestAShownLudusKeyEndsWithTheRightToIt(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]map[string]any{
		"disabled": {"isInstructor": true, "disabled": true},
		"demoted":  {"isAuthor": true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.instructorKeys(true)
			admin := a.adminCookie()
			staff := a.addPerson("staff@example.com", false, true)
			id := a.personID(admin, "staff@example.com")
			user := a.ludusUser(staff)
			a.ludus.FailOnce("GET", "/api/v2/user/apikey", user)
			a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", id), change, "Cookie", admin))
			eventually(t, "the key ended", func() bool { return a.count("SELECT count(*) FROM ludus_keys_shown WHERE ended") == 1 })
			a.rounds(keysSweep)
			if n := a.keyResets(user); n != 3 { // shown, refused, ended
				t.Fatalf("Ludus was asked for %d keys, want 3", n)
			}

			// Staff again, they ask for a new one, and it is theirs until the next time.
			a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"isInstructor": true}, "Cookie", admin))
			if name == "disabled" {
				r := a.do("POST", "/api/login", map[string]string{"email": "staff@example.com", "password": adminPass})
				staff = "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
			}
			a.ludusUser(staff)
			a.rounds(keysSweep)
			if n := a.count("SELECT count(*) FROM ludus_keys_shown WHERE ended"); n != 0 || a.keyResets(user) != 4 {
				t.Fatalf("the new key: ended %d, keys made %d", n, a.keyResets(user))
			}
		})
	}
}

func TestStaffGetTheirOwnLudusKeyWhichGuildhallNeverKeeps(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	trainee := a.addPerson("trainee@example.com", false, false)

	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee asks for a Ludus key: want 403, got %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/me/ludus-key", nil); r.status != 401 {
		t.Fatalf("no login: want 401, got %d", r.status)
	}

	// The Instructor has no Ludus user yet: one is made first, as a first launch makes one.
	r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", instructor)
	if r.status != 200 {
		t.Fatalf("ludus key: %d %v", r.status, r.body)
	}
	key, _ := r.body["apiKey"].(string)
	userID, _ := r.body["userID"].(string)
	if key == "" || !strings.HasPrefix(userID, "guildhallp") || r.body["url"] != a.ludus.URL {
		t.Fatalf("reply: %v", r.body)
	}
	if !strings.Contains(r.header.Get("Cache-Control"), "no-store") {
		t.Fatalf("Cache-Control: %q", r.header.Get("Cache-Control"))
	}
	if _, ok := a.ludus.User(userID); !ok {
		t.Fatalf("no Ludus user %s was made", userID)
	}
	resets := 0
	for _, c := range a.ludus.Calls() {
		if c.Method == "GET" && c.Path == "/api/v2/user/apikey" {
			if !c.KeyOK || c.Query.Get("userID") != userID {
				t.Fatalf("reset sent as %+v", c)
			}
			resets++
		}
	}
	if resets != 1 {
		t.Fatalf("key resets: %d", resets)
	}

	// Shown once: asking again resets it again.
	r2 := a.do("POST", "/api/me/ludus-key", nil, "Cookie", instructor)
	if r2.status != 200 || r2.body["apiKey"] == key || r2.body["userID"] != userID {
		t.Fatalf("second ask: %d %v", r2.status, r2.body)
	}

	// A Ludus user made an admin later is never handed out.
	a.ludus.RemoveUser(userID)
	a.ludus.AddUser(userID, true)
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", instructor); r.status != 409 || r.body["apiKey"] != nil {
		t.Fatalf("an admin Ludus user: want 409, got %d %v", r.status, r.body)
	}

	for _, k := range []string{key, r2.body["apiKey"].(string)} {
		if strings.Contains(a.logs.String(), k) {
			t.Fatal("the key reached the log")
		}
		if a.dbHolds(k) {
			t.Fatal("the key reached Postgres")
		}
	}
	n := 0
	for _, l := range a.logLines("audit") {
		if l["action"] == "person.show_ludus_key" {
			if l["actor"] != "instructor@example.com" || l["user_id"] != userID {
				t.Fatalf("audit line: %v", l)
			}
			n++
		}
	}
	if n != 2 {
		t.Fatalf("show_ludus_key audit lines: %d", n)
	}
}

// What an agent reads before it writes content: the layout, the rules, the networks it may not use, how to check and
// test, and what is approved here. Candidates are not listed, and Trainees and Instructors do not read it.
func TestTheInstructionsNameTheLayoutTheRulesAndWhatIsApproved(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.reserved = "10.42.0.0/16"
	a.start()
	a.secondPerson(false)
	admin := a.adminCookie()
	got := a.instructions(admin)
	for _, want := range []string{
		"blueprints/", "ansible/roles/", "templates/", "courses/", "blueprint.yml", "guildhall.yml", "description", "guildhall_xrdp", "banner.png",
		"guildhall-art skill", "10.42.0.0/16", "always a person's decision", "never approves or publishes",
		// Checking and testing: the person says yes before a real Range is made, and the key stays secret.
		"`guildhall check <folder>`", "GUILDHALL_URL", "GUILDHALL_API_KEY", "never print it, write it to a file here, or commit it",
		"Ask the person you work for first", "every Check must fail there", "every Check must pass",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the instructions lack %q", want)
		}
	}
	ad := a.must(200, a.submit(admin, "ad-basic"))
	if s := a.instructions(admin); strings.Contains(s, "win2022-server-x64-template") {
		t.Fatalf("a Candidate's template is listed as approved:\n%s", s)
	}
	if r := a.approve(admin, ad["id"], "C"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if s := a.instructions(admin); !strings.Contains(s, "win2022-server-x64-template") || !strings.Contains(s, "- ad-basic (") {
		t.Fatalf("the instructions after an approval:\n%s", s)
	}
	for who, cookie := range map[string]string{"nobody": "", "a Trainee": a.addPerson("trainee@example.com", false, false), "an Instructor": a.addPerson("instructor@example.com", false, true)} {
		if status, _, _ := a.raw("GET", "/api/forge/instructions", cookie); status != 401 && status != 403 {
			t.Errorf("%s reads the instructions: %d", who, status)
		}
	}
}

// The skills come with Guildhall, one by one and as a ZIP to unpack, and hold what the starter content has of them.
func TestAnAuthorGetsTheSkills(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	status, body, head := a.raw("GET", "/api/forge/skills", admin)
	z, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if status != 200 || err != nil || head.Get("Content-Type") != "application/zip" {
		t.Fatalf("the skills: %d %v %v", status, err, head)
	}
	for name, wants := range map[string][]string{
		"guildhall-course-authoring": {"guildhall check", "Preview", "Never print the key", "someone else approves it"},
		"guildhall-range-design":     {"inter_vlan_default", "ram_gb", "seeded_flag", "A person publishes it"},
		"guildhall-art":              {"pixelate.py"},
	} {
		want, err := os.ReadFile(filepath.Join("..", "..", "starter", ".agents", "skills", name, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		if _, text, _ := a.raw("GET", "/api/forge/skills/"+name, admin); text != string(want) {
			t.Errorf("%s is not the starter content's", name)
		}
		packed, err := fs.ReadFile(z, name+"/SKILL.md")
		if err != nil || string(packed) != string(want) {
			t.Errorf("%s in the ZIP is not the starter content's: %v", name, err)
		}
		for _, w := range append(wants, "name: "+name+"\n") {
			if !strings.Contains(string(want), w) {
				t.Errorf("%s lacks %q", name, w)
			}
		}
	}
	if status, _, _ := a.raw("GET", "/api/forge/skills/none", admin); status != 404 {
		t.Errorf("a skill that is not there: %d", status)
	}
}

// useRoom sets what the registration with code, or with "" every one, has used of its room.
func (a *app) useRoom(code string, used cmi5.Used) {
	a.t.Helper()
	if err := a.pool.Tx(a.t.Context(), func(tx *db.Tx) error {
		for _, id := range a.dbRows("SELECT id FROM registrations WHERE $1 = '' OR code = $1", code) {
			var kept db.JSON
			if err := tx.QueryRowContext(a.t.Context(), "SELECT progress FROM registrations WHERE id = $1", id).Scan(&kept); err != nil {
				return err
			}
			progress := map[string]any{}
			if err := json.Unmarshal(kept, &progress); err != nil {
				return err
			}
			progress["used"] = used
			if _, err := tx.ExecContext(a.t.Context(), "UPDATE registrations SET progress = $2 WHERE id = $1", id, db.JSON(mustJSON(progress))); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		a.t.Fatal(err)
	}
}

func decoded(b []byte) (v any) {
	json.Unmarshal(b, &v)
	return v
}

// What a large upload took is given back once it is done, as two in a row would not fit into the 1 GB that a small
// installation has. A small save does not pay for that. Not in parallel: it counts for the whole program.
func TestOnlyALargeUseOfASlotGivesItsMemoryBack(t *testing.T) {
	forced := func() uint32 {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.NumForcedGC
	}
	use := func(bytes int) {
		release, ok := server.Slot(httptest.NewRecorder(), make(chan struct{}, 1))
		if !ok {
			t.Fatal("no slot")
		}
		held := make([]byte, bytes)
		release()
		runtime.KeepAlive(held)
	}
	before := forced()
	use(1 << 20)
	time.Sleep(200 * time.Millisecond) // nothing is to happen
	if n := forced(); n != before {
		t.Errorf("1 MB made Guildhall read all of its memory %d times", n-before)
	}
	use(40 << 20)
	eventually(t, "40 MB given back", func() bool { return forced() > before })
}
