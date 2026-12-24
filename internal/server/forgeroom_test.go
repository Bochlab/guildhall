package server_test

import (
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/source"
)

const gb = 1 << 30

// takes is what project id takes by its row, which must be what its files and revisions add up to.
func (a *app) takes(id any) (n int64) {
	a.t.Helper()
	n = a.bytesOf(id)
	counted, err := db.New(a.pool).CountProject(context.Background(), int64(id.(float64)))
	if err != nil || counted != n {
		a.t.Fatalf("project %v says it takes %d bytes, and takes %d (%v)", id, n, counted, err)
	}
	return n
}

func (a *app) bytesOf(id any) (n int64) {
	a.t.Helper()
	if err := a.pool.QueryRowContext(context.Background(), "SELECT bytes FROM projects WHERE id = $1", id).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

func (a *app) forgeUse() int64 {
	a.t.Helper()
	st, err := a.cat.Storage(context.Background())
	if err != nil {
		a.t.Fatal(err)
	}
	return st.Used
}

func (a *app) clear(cookie string, id any, base any) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/forge/projects/%v/clear", id), map[string]any{"base": base}, "Cookie", cookie)
}

// Whatever would take the Forge past its limit is refused in the same words, an agent's save too, and leaves nothing.
// Health says so before that and names the project to look at. A deletion, a raised limit and none at all make room.
func TestTheForgeRefusesWhatGoesPastItsLimit(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	text := "# One\n"
	a.git = func(context.Context, source.Remote) (source.Commit, source.Files, error) {
		return source.Commit{ID: strings.Repeat(text[2:3], 40), Message: "a change"}, source.Files{"courses/linked/course.yml": []byte(pages("")["course.yml"]), "courses/linked/one.md": []byte(text)}, nil
	}
	a.start()
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	a.writeCourse("pages", pages("# One\n"))
	id := a.must(200, a.upload(ann, "courses/pages"))["projectId"]
	if status, b := a.post(admin, "/api/forge/sources", mustJSON(map[string]any{"url": "https://git.example/x.git", "ref": "main"})); status != 201 {
		t.Fatalf("link: %d %s", status, b)
	}
	src := sliceOf(a.must(200, a.do("GET", "/api/forge", nil, "Cookie", admin))["sources"])[0].(map[string]any)["id"]
	was := a.takes(id)

	storage := func(state string, says ...string) {
		t.Helper()
		services, _ := a.healthRead(admin)
		row := services["Forge storage"]
		for _, s := range says {
			if row["state"] != state || !strings.Contains(fmt.Sprint(row["value"], row["detail"], row["recovery"]), s) {
				t.Fatalf("Health is not %s with %q: %v", state, s, row)
			}
		}
	}
	storage("ok", "0% used", "of the 3.0 GB it may")
	a.sql("UPDATE projects SET bytes = $1 WHERE id = $2", int64(3*gb*85/100), id)
	storage("degraded", "85% used", "courses/pages takes most", "Clear old revisions")
	a.must(200, a.save(ann, id, map[string]string{"courses/pages/one.md": "# There is room yet\n"}))
	a.sql("UPDATE projects SET bytes = $1 WHERE id = $2", int64(3*gb), id)
	storage("degraded", "100% used")

	const full = "The Forge is full: it may keep 3 GB, and this would go past that."
	refused := func(what string, r resp) {
		t.Helper()
		if msg, _ := r.body["error"].(string); r.status != 409 || !strings.HasPrefix(msg, full) {
			t.Errorf("%s in a full Forge: %d %v", what, r.status, r.body)
		}
	}
	at := fmt.Sprintf("/api/forge/projects/%v", id)
	refused("a save", a.save(ann, id, map[string]string{"courses/pages/one.md": "# Two\n"}))
	refused("a restore", a.do("POST", at+"/restore", map[string]any{"base": 2, "revision": 1}, "Cookie", ann))
	refused("a release", a.do("POST", at+"/release", map[string]any{"base": 2}, "Cookie", ann))
	a.writeCourse("other", pages("# New\n"))
	refused("an upload", a.upload(ann, "courses/other"))
	refused("a new project", a.do("POST", "/api/forge/projects", map[string]any{"kind": "course", "slug": "third", "title": "Third"}, "Cookie", ann))
	text = "# Two\n"
	refused("a pull", a.do("POST", fmt.Sprintf("/api/forge/sources/%v/pull", src), nil, "Cookie", admin))
	g := &agent{a: a, key: a.key(ann), version: newest}
	g.refused("save_files", map[string]any{"project": id, "revision": 2, "note": "changed", "files": []any{map[string]any{"path": "courses/pages/one.md", "text": "# By an agent\n"}}}, full)
	if n := len(a.revisions(ann, id)); n != 2 || a.bytesOf(id) != 3*gb {
		t.Fatalf("a refused save left something: %d revisions, %d bytes", n, a.bytesOf(id))
	}
	if n := len(sliceOf(a.must(200, a.do("GET", "/api/forge", nil, "Cookie", ann))["projects"])); n != 2 {
		t.Fatalf("a refused upload left a project: %d", n)
	}

	set := a.do("GET", "/api/settings", nil, "Cookie", admin).body
	change := func(gb int, on bool) {
		t.Helper()
		set["forgeLimitGB"], set["forgeLimitOn"] = gb, on
		a.must(204, a.do("POST", "/api/settings", set, "Cookie", admin))
	}
	set["forgeLimitGB"] = -1
	if r := a.setSettings(admin, set); r.status != 400 {
		t.Fatalf("a limit below nothing: %d %v", r.status, r.body)
	}
	change(4, true)
	storage("ok", "75% used", "of the 4.0 GB")
	a.must(200, a.save(ann, id, map[string]string{"courses/pages/one.md": "# Two\n"}))
	change(3, true)
	refused("a save past a lowered limit", a.save(ann, id, map[string]string{"courses/pages/one.md": "# Three\n"}))
	change(3, false)
	storage("ok", "has no limit")
	a.must(200, a.save(ann, id, map[string]string{"courses/pages/one.md": "# Three\n"}))
	change(3, true)
	a.must(200, a.clear(ann, id, 4)) // counts it anew
	if n := a.takes(id); n > 2*was {
		t.Fatalf("it takes %d bytes, and took %d when it was made", n, was)
	}
	a.must(200, a.save(ann, id, map[string]string{"courses/pages/one.md": "# Four\n"}))
}

// Saves, releases and deletions at the same time leave a total that is right, and of many saves for the last of the
// room only those that fit are taken.
func TestParallelSavesKeepTheForgesTotalRight(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	var ids []any
	for i := range 4 {
		slug := fmt.Sprintf("pages%d", i)
		a.writeCourse(slug, pages("# One\n"))
		ids = append(ids, a.must(200, a.upload(admin, "courses/"+slug))["projectId"])
	}
	save := func(i, base int, text string) resp {
		return a.do("POST", fmt.Sprintf("/api/forge/projects/%v/save", ids[i]), map[string]any{"base": base, "note": "changed",
			"files": map[string]string{fmt.Sprintf("courses/pages%d/one.md", i): b64(text)}}, "Cookie", admin)
	}
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() {
			for n := range 4 {
				if r := save(i, n+1, fmt.Sprintf("# Text %d\n%s", n, strings.Repeat("x", 1000*i))); r.status != 200 {
					t.Errorf("save %d of project %d: %d %v", n, i, r.status, r.body)
				}
			}
			end, body := "/release", map[string]any{"base": 5}
			if i == 0 {
				end = "/delete"
			}
			if r := a.do("POST", fmt.Sprintf("/api/forge/projects/%v%s", ids[i], end), body, "Cookie", admin); r.status >= 300 {
				t.Errorf("%s of project %d: %d %v", end, i, r.status, r.body)
			}
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	ids = ids[1:]
	sum := func() (all int64) {
		for _, id := range ids {
			all += a.takes(id)
		}
		var released int64
		if err := a.pool.QueryRowContext(context.Background(), "SELECT CAST(sum(bytes) AS bigint) FROM releases").Scan(&released); err != nil || released == 0 {
			t.Fatalf("the releases take %d bytes: %v", released, err)
		}
		return all + released
	}
	if got, want := a.forgeUse(), sum(); got != want {
		t.Fatalf("the Forge says it keeps %d bytes, and keeps %d", got, want)
	}

	// 25 kB are left, and each save brings 10 kB.
	a.sql("UPDATE releases SET bytes = bytes + $1 WHERE project_id = $2", 3*gb-a.forgeUse()-25_000, ids[0])
	var mu sync.Mutex
	taken := 0
	for i := range ids {
		wg.Go(func() {
			base := 5
			for n := range 2 {
				r := a.do("POST", fmt.Sprintf("/api/forge/projects/%v/save", ids[i]), map[string]any{"base": base, "note": "large",
					"files": map[string]string{fmt.Sprintf("courses/pages%d/one.md", i+1): b64(fmt.Sprintf("# %d %d\n%s", i, n, strings.Repeat("y", 10_000)))}}, "Cookie", admin)
				if r.status == 200 {
					base++
					mu.Lock()
					taken++
					mu.Unlock()
				} else if !strings.Contains(fmt.Sprint(r.body), "The Forge is full") {
					t.Errorf("save %d of project %d: %d %v", n, i, r.status, r.body)
				}
			}
		})
	}
	wg.Wait()
	if use := a.forgeUse(); taken != 2 || use > 3*gb {
		t.Fatalf("%d saves were taken, and the Forge keeps %d of %d bytes", taken, use, 3*gb)
	}
}

// Old revisions go with the files only they held. The newest stays, and what a release was made from, and whoever made
// something stays a maker of the release it comes into, also when it comes back from an old revision after the clearing.
func TestClearingOldRevisionsForgetsNoMaker(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann, bob, cy := a.author("ann@example.com"), a.author("bob@example.com"), a.author("cy@example.com")
	a.secondPerson(true)
	const page = "courses/pages/one.md"
	a.writeCourse("pages", pages("# One\n"))
	id := a.must(200, a.upload(ann, "courses/pages"))["projectId"]
	at := fmt.Sprintf("/api/forge/projects/%v", id)
	large := func(n int) string { return fmt.Sprintf("# Large %d\n%s", n, strings.Repeat("x", 100_000)) }
	for n := range 5 { // 2 to 6
		a.must(200, a.save(ann, id, map[string]string{page: large(n)}))
	}
	a.must(200, a.save(bob, id, map[string]string{page: "# Bob's\n"})) // 7
	for n := range 5 {                                                 // 8 to 12
		a.must(200, a.save(ann, id, map[string]string{page: large(10 + n)}))
	}
	a.must(200, a.save(ann, id, map[string]string{page: "# Ann's\n"})) // 13
	first := a.must(200, a.do("POST", at+"/release", map[string]any{"base": 13}, "Cookie", ann))["id"]
	a.must(200, a.step(ann, first, "submit", map[string]any{}))
	a.must(200, a.save(ann, id, map[string]string{page: "# Next\n"}))   // 14
	a.must(200, a.save(ann, id, map[string]string{page: "# Newest\n"})) // 15

	before := a.takes(id)
	if d := a.must(200, a.do("GET", at, nil, "Cookie", ann)); d["bytes"] != float64(before) {
		t.Fatalf("the project's page says it takes %v bytes, not %d", d["bytes"], before)
	}
	if r := a.do("POST", at+"/clear", map[string]any{"base": 15}, "Authorization", "Bearer "+a.key(ann)); r.status != 403 {
		t.Fatalf("an API key clears: %d %v", r.status, r.body)
	}
	if r := a.clear(ann, id, 14); r.status != 409 || r.body["code"] != "moved" {
		t.Fatalf("clearing what was not the newest any more: %d %v", r.status, r.body)
	}
	got := a.must(200, a.clear(cy, id, 15))
	after := a.takes(id)
	if got["bytes"] != float64(before-after) || got["bytes"].(float64) < 1_000_000 {
		t.Fatalf("cleared: %v, from %d bytes to %d", got, before, after)
	}
	var left []float64
	for _, r := range a.revisions(ann, id) {
		left = append(left, r["number"].(float64), r["before"].(float64))
	}
	if want := []float64{15, 14, 14, 13, 13, 7, 7, 1, 1, 0}; !slices.Equal(left, want) || got["revisions"] != 10.0 {
		t.Fatalf("the revisions left, each with the one before it: %v, not %v; %v", left, want, got)
	}
	var files int
	if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM project_files WHERE project_id = $1", id).Scan(&files); err != nil || files != 6 {
		t.Fatalf("%d files are left: %v", files, err) // five pages and course.yml
	}
	if again := a.must(200, a.clear(ann, id, 15)); again["revisions"] != 0.0 || again["bytes"] != 0.0 {
		t.Fatalf("clearing again: %v", again)
	}

	// The release in review has the makers it had, and is what it was.
	if r := a.approve(bob, first, ""); r.status != 403 {
		t.Fatalf("Bob, whose page was in it once, approves it: %d %v", r.status, r.body)
	}
	a.must(200, a.approve(cy, first, ""))
	// Bob's page comes back by Ann's Restore.
	a.must(200, a.do("POST", at+"/restore", map[string]any{"base": 15, "revision": 7}, "Cookie", ann))
	second := a.must(200, a.do("POST", at+"/release", map[string]any{"base": 16}, "Cookie", ann))["id"]
	a.must(200, a.step(ann, second, "submit", map[string]any{}))
	if r := a.approve(bob, second, ""); r.status != 403 {
		t.Fatalf("Bob approves a release with his page: %d %v", r.status, r.body)
	}
	a.must(200, a.approve(admin, second, ""))
	if lines := a.auditOf("forge.approve"); len(lines) != 2 {
		t.Fatalf("approvals: %v", lines)
	}
}

// saved is a revision as the second-person rule sees it.
type saved struct {
	by    []string        // who saved it, and who had linked the repository it came from
	files map[string]bool // by their SHA-256
}

func (a *app) history(id any) map[int]saved {
	a.t.Helper()
	rows, err := a.pool.QueryContext(context.Background(), "SELECT r.number, r.email, r.linked_email, f.sha256 FROM revisions r JOIN revision_files f ON f.revision_id = r.id WHERE r.project_id = $1", id)
	if err != nil {
		a.t.Fatal(err)
	}
	defer rows.Close()
	out := map[int]saved{}
	for rows.Next() {
		var n int
		var by, linker, sum string
		if err := rows.Scan(&n, &by, &linker, &sum); err != nil {
			a.t.Fatal(err)
		}
		if out[n].files == nil {
			out[n] = saved{[]string{by}, map[string]bool{}}
			if linker != "" {
				out[n] = saved{[]string{by, linker}, map[string]bool{}}
			}
		}
		out[n].files[sum] = true
	}
	if err := rows.Err(); err != nil {
		a.t.Fatal(err)
	}
	return out
}

// makers of a release of these files, made from revision upTo: who saved since the one that is live, and who ever had a
// file of it that the live one has not.
func makers(all map[int]saved, files map[string]bool, upTo, live int) string {
	out := map[string]bool{}
	for n, r := range all {
		if n > upTo {
			continue
		}
		made := n > live
		for f := range files {
			if r.files[f] && !all[live].files[f] {
				made = true
			}
		}
		for _, by := range r.by {
			if made {
				out[by] = true
			}
		}
	}
	return strings.Join(slices.Sorted(maps.Keys(out)), " ")
}

// Of any history, every release has the makers it had, whichever one is live, and so has one made from any revision
// that is left.
func TestClearingKeepsTheMakersOfAnyHistory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	who := []string{a.adminCookie(), a.author("ann@example.com"), a.author("bob@example.com")}
	const seed = 7
	rnd := rand.New(rand.NewPCG(seed, seed))
	cleared := 0
	for round := range 6 {
		slug := fmt.Sprintf("pages%d", round)
		a.writeCourse(slug, pages("# One\n"))
		id := a.must(200, a.upload(who[0], "courses/"+slug))["projectId"]
		newest, live := 1, []int{0}
		for range 25 {
			by := who[rnd.IntN(len(who))]
			f := []string{"one.md", "a.txt", "b.txt"}[rnd.IntN(3)]
			r := a.do("POST", fmt.Sprintf("/api/forge/projects/%v/save", id), map[string]any{"base": newest, "note": "changed",
				"files": map[string]string{"courses/" + slug + "/" + f: b64(fmt.Sprintf("# %d\n", rnd.IntN(8)))}}, "Cookie", by)
			newest = int(a.must(200, r)["revision"].(float64))
			if rnd.IntN(6) == 0 {
				if r := a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": newest}, "Cookie", by); r.status == 200 {
					// The same content as an earlier release's is that release, of its own revision.
					var of int
					if err := a.pool.QueryRowContext(t.Context(), "SELECT revision FROM releases WHERE id = $1", r.body["id"]).Scan(&of); err != nil {
						t.Fatal(err)
					}
					if !slices.Contains(live, of) {
						live = append(live, of)
					}
				} else if r.status != 409 { // the same as the last one
					t.Fatalf("release: %d %v", r.status, r.body)
				}
			}
		}
		for n := range newest { // some were pulled from a repository
			if l := rnd.IntN(8); l < 2 {
				a.sql("UPDATE revisions SET linked_by = $1, linked_email = $2 WHERE project_id = $3 AND number = $4", 101+l, []string{"dee@example.com", "eve@example.com"}[l], id, n+1)
			}
		}
		before := a.history(id)
		cleared += int(a.must(200, a.clear(who[1], id, newest))["revisions"].(float64))
		a.takes(id)
		after := a.history(id)
		for n, r := range after {
			for _, l := range live {
				if slices.Contains(live, n) && l < n {
					if was, is := makers(before, r.files, n, l), makers(after, r.files, n, l); was != is {
						t.Fatalf("round %d, seed %d: the release of %d over %d was made by %s, and now by %s", round, seed, n, l, was, is)
					}
				}
				if was, is := makers(before, r.files, newest, l), makers(after, r.files, newest, l); was != is {
					t.Fatalf("round %d, seed %d: revision %d brought back over %d was made by %s, and now by %s", round, seed, n, l, was, is)
				}
			}
		}
	}
	if cleared < 20 {
		t.Fatalf("only %d revisions were cleared: this proves little", cleared)
	}
}

// A release is of a revision that is there: one saved and a clearing while the release was being made refuse it. Without
// its revision, whoever saved what the release holds would be nobody to the second-person rule.
func TestAReleaseIsNeverOfAClearedRevision(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	ann, bob := a.author("ann@example.com"), a.author("bob@example.com")
	const page = "courses/pages/one.md"
	a.writeCourse("pages", pages("# One\n"))
	id := a.must(200, a.upload(bob, "courses/pages"))["projectId"]
	a.must(200, a.save(bob, id, map[string]string{page: "# Two\n"}))
	a.must(200, a.save(bob, id, map[string]string{page: "# Three\n"}))
	made := make(chan resp)
	if err := a.pool.Write(t.Context(), func(q *db.Queries) error {
		// It reads revision 3 as the newest, and waits for its turn to write.
		waiting := a.queries.waitingHTTP.Load()
		go func() {
			made <- a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": 3}, "Cookie", ann)
		}()
		a.waitsForWriter(waiting, made)
		project := int64(id.(float64))
		if _, err := q.AddRevision(t.Context(), db.AddRevisionParams{ProjectID: project, Number: 4, Email: "bob@example.com"}); err != nil {
			return err
		}
		return q.DropRevisions(t.Context(), db.DropRevisionsParams{ProjectID: project, Numbers: db.In([]int32{3})})
	}); err != nil {
		t.Fatal(err)
	}
	if r := <-made; r.status != 409 || r.body["code"] != "moved" {
		t.Fatalf("a release of a revision that went: %d %v", r.status, r.body)
	}
}
