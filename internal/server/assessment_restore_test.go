package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
)

func TestAssessmentRestore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	c := a.assessedCampaign()
	checkFixture(t, os.WriteFile(filepath.Join(a.dataDir, "secret.key"), []byte(a.secret), 0600))
	version := a.publicCourse(c.admin, "journal", twoActsCourse("Journal"))
	const notes = "/api/learn/courses/journal/notebook"
	save := func(app *app, cookie string, rev int) {
		app.must(204, app.do("POST", notes, map[string]any{"viewer": c.person, "version": version, "revision": rev, "notes": "private notes", "report": "private report"}, "Cookie", cookie))
	}
	save(a, c.learner, 0)
	a.must(204, a.reportUnit(c.learner, "journal", "practice", version, "wrong", "synthetic report"))
	submit := func(rev int) {
		a.must(204, a.do("POST", c.submit, api.PortfolioRequest{Revision: rev, Text: fmt.Sprintf("evidence %d", rev)}, "Cookie", c.learner))
	}
	submit(0)
	mark := api.MarkingRequest{Revision: 1, Marks: map[string]float64{"proof": 7}, ShareFeedback: true, Feedback: "shared draft"}
	a.must(204, a.do("POST", c.review, mark, "Cookie", c.admin))
	submit(2)
	mark.Revision, mark.ShareFeedback, mark.Release, mark.Feedback = 3, false, true, "released"
	a.must(204, a.do("POST", c.review, mark, "Cookie", c.admin))
	gone := a.addPersonAs(c.admin, "former@example.com", false, false)
	former := a.personID(c.admin, "former@example.com")
	a.must(204, a.joinClass(c.admin, former, c.class))
	a.must(204, a.do("POST", c.submit, api.PortfolioRequest{Text: "former work"}, "Cookie", gone))
	a.must(204, a.leaveClass(c.admin, former, c.class))
	a.sql("INSERT INTO campaign_receipts(person_id,assignment_id,title) SELECT $1,id,'Writing' FROM assignments WHERE kind='campaign'", c.person)
	a.sql("INSERT INTO campaign_receipt_courses(receipt_id,position,slug,course_id) SELECT r.id,cc.position,cc.slug,co.id FROM campaign_receipts r JOIN campaign_courses cc ON cc.assignment_id=r.assignment_id JOIN courses co ON co.slug=cc.slug")
	key := a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": "temporary", "days": 1}, "Cookie", c.admin))
	a.must(204, a.do("POST", fmt.Sprintf("/api/me/keys/%v/delete", key["id"]), nil, "Cookie", c.admin))
	views := func(app *app, learner, admin string) []map[string]any {
		var out []map[string]any
		for _, item := range [][2]string{{c.submit, learner}, {c.review, admin}, {notes, learner}, {c.base + "/impact", admin}} {
			out = append(out, app.must(200, app.do("GET", item[0], nil, "Cookie", item[1])))
		}
		return out
	}
	before := views(a, c.learner, c.admin)
	if before[1]["previous"] == nil || before[0]["sharedFeedback"] == nil || before[3]["drafts"] != float64(1) || before[3]["grades"] != float64(1) || before[3]["submissions"] != float64(2) {
		t.Fatal("incomplete fixture")
	}
	receipts := a.receiptsOf(c.person)
	if len(receipts) != 1 {
		t.Fatal("missing receipt")
	}
	backup := func(app *app) []byte {
		code, file, msg := app.backupCmd(nil, "backup")
		if code != 0 {
			t.Fatal(msg)
		}
		return file
	}
	file := backup(a)
	bad := newEmptyApp(t)
	if code, _, _ := bad.backupCmd(file[:len(file)/2], "restore"); code == 0 {
		t.Fatal("accepted truncated backup")
	}
	if !reflect.DeepEqual(before, views(a, c.learner, c.admin)) {
		t.Fatal("failed restore affected source")
	}
	restore := func(data []byte, sqlite bool) *app {
		t.Helper()
		b := newEmptyApp(t)
		if sqlite {
			b.dbURL = ""
		}
		if code, _, msg := b.backupCmd(data, "restore"); code != 0 {
			t.Fatal(msg)
		}
		b.open()
		b.pool.Close()
		b.open()
		b.start()
		if b.count("SELECT count(*) FROM unit_reports WHERE note = 'synthetic report'") != 1 {
			t.Fatal("lost unit report")
		}
		b.must(401, b.do("GET", "/api/me", nil, "Cookie", c.admin))
		if b.count("SELECT count(*) FROM api_keys") != 0 {
			t.Fatal("restored credentials")
		}
		learner, admin := b.signIn("writer@example.com"), b.signIn(adminEmail)
		if !reflect.DeepEqual(before, views(b, learner, admin)) || !reflect.DeepEqual(receipts, b.receiptsOf(c.person)) {
			t.Fatal("assessment changed during restore")
		}
		b.must(404, b.do("GET", c.submit, nil, "Cookie", b.signIn("former@example.com")))
		b.must(403, b.do("GET", c.review, nil, "Cookie", learner))
		return b
	}
	// A release rehearsal supplies an independently verified earlier executable.
	// Make its backup before the upgrade and keep it untouched for rollback.
	if previous := os.Getenv("GUILDHALL_TEST_PREVIOUS"); previous != "" {
		old := func(target *app, action string, input []byte) []byte {
			t.Helper()
			cmd := exec.CommandContext(t.Context(), previous, action)
			cmd.Env = []string{"GUILDHALL_DATA_DIR=" + target.dataDir, "DATABASE_URL=" + target.dbURL, "GUILDHALL_FENCED=true", "TMPDIR=" + os.TempDir()}
			cmd.Stdin = bytes.NewReader(input)
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("previous release %s failed: %v", action, err)
			}
			return out
		}
		original := newEmptyApp(t)
		// The v0.2.0 CLI accepts schema 4. Seed it with the same synthetic
		// records, omitting only the empty table added by migration 5.
		// The pre-upgrade backup and rollback below use its original bytes.
		seed := file
		if string(bytes.TrimSpace(old(original, "version", nil))) == "v0.2.0" {
			if a.count("SELECT count(*) FROM release_reviewers") != 0 {
				t.Fatal("unexpected reviewer in seed")
			}
			seed = rewrite(t, file, func(name string, body []byte) (string, []byte) {
				if name != "manifest.json" {
					return name, body
				}
				var m struct {
					Format int              `json:"format"`
					Schema int              `json:"schema"`
					Made   json.RawMessage  `json:"made"`
					Tables []map[string]any `json:"tables"`
				}
				if err := json.Unmarshal(body, &m); err != nil || m.Schema != 5 {
					t.Fatalf("expected schema 5 seed: %v", err)
				}
				m.Schema = 4
				m.Tables = slices.DeleteFunc(m.Tables, func(row map[string]any) bool { return row["name"] == "release_reviewers" })
				data, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				return name, data
			})
		}
		old(original, "restore", seed)
		preUpgrade := old(original, "backup", nil)
		upgraded := restore(preUpgrade, false)
		save(upgraded, upgraded.signIn("writer@example.com"), 1)
		rollback := newEmptyApp(t)
		old(rollback, "restore", preUpgrade)
		restore(old(rollback, "backup", nil), false)
		t.Log("verified pre-upgrade backup and rollback with", string(old(rollback, "version", nil)))
	}
	same := restore(file, false)
	save(same, same.signIn("writer@example.com"), 1)
	if a.pool.Postgres() {
		sqlite := restore(file, true)
		pg := restore(backup(sqlite), false)
		save(sqlite, sqlite.signIn("writer@example.com"), 1)
		save(pg, pg.signIn("writer@example.com"), 1)
	}
}
