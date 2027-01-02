package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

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
	receiptsOf := func(app *app) (out []string) {
		for id, r := range app.receiptsOf(c.person) {
			out = append(out, fmt.Sprintf("%v: %s at %s", id, r.versions, r.at.UTC().Format(time.RFC3339Nano)))
		}
		return out
	}
	receipts := receiptsOf(a)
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
	same := func(was, is any) bool { return reflect.DeepEqual(plain(t, was), plain(t, is)) }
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
		if !same(before, views(b, learner, admin)) || !same(receipts, receiptsOf(b)) {
			t.Fatal("assessment changed during restore")
		}
		b.must(404, b.do("GET", c.submit, nil, "Cookie", b.signIn("former@example.com")))
		b.must(403, b.do("GET", c.review, nil, "Cookie", learner))
		return b
	}
	copied := restore(file, false)
	save(copied, copied.signIn("writer@example.com"), 1)
	if a.pool.Postgres() {
		sqlite := restore(file, true)
		pg := restore(backup(sqlite), false)
		save(sqlite, sqlite.signIn("writer@example.com"), 1)
		save(pg, pg.signIn("writer@example.com"), 1)
	}
	// A release rehearsal. This test of the release before keeps its records in a file, and its verified program makes the backup
	// before the upgrade, which stays as it is for going back.
	if keep := os.Getenv("GUILDHALL_TEST_KEEP"); keep != "" {
		data, err := json.Marshal(assessed{c.submit, c.review, c.base, c.person, version, before, receipts, file})
		checkFixture(t, err)
		checkFixture(t, os.WriteFile(keep, data, 0600))
	}
	previous := os.Getenv("GUILDHALL_TEST_PREVIOUS")
	if previous == "" {
		return
	}
	data, err := os.ReadFile(os.Getenv("GUILDHALL_TEST_PREVIOUS_RECORDS"))
	checkFixture(t, err)
	var was assessed
	checkFixture(t, json.Unmarshal(data, &was))
	c.submit, c.review, c.base, c.person, version, before, receipts = was.Submit, was.Review, was.Base, was.Person, was.Version, was.Views, was.Receipts
	same = func(was, is any) bool { // a newer release may say more, and nothing else
		lost := missing("", plain(t, was), plain(t, is))
		for _, l := range lost {
			t.Error(l)
		}
		return len(lost) == 0
	}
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
	old(original, "restore", was.File)
	preUpgrade := old(original, "backup", nil)
	upgraded := restore(preUpgrade, false)
	save(upgraded, upgraded.signIn("writer@example.com"), 1)
	rollback := newEmptyApp(t)
	old(rollback, "restore", preUpgrade)
	restore(old(rollback, "backup", nil), false)
	t.Log("verified pre-upgrade backup and rollback with", string(old(rollback, "version", nil)))
}

// assessed is what one release recorded, for the next one to find again.
type assessed struct {
	Submit, Review, Base string
	Person, Version      any
	Views                []map[string]any
	Receipts             []string
	File                 []byte
}

// plain is v as its JSON reads.
func plain(t *testing.T, v any) (out any) {
	t.Helper()
	data, err := json.Marshal(v)
	checkFixture(t, err)
	checkFixture(t, json.Unmarshal(data, &out))
	return out
}

// missing names each value of was that is not in is. What only is has is new.
func missing(at string, was, is any) (out []string) {
	switch w := was.(type) {
	case map[string]any:
		i, _ := is.(map[string]any)
		for k, v := range w {
			out = append(out, missing(at+"."+k, v, i[k])...)
		}
		return out
	case []any:
		if i, _ := is.([]any); len(i) == len(w) {
			for n := range w {
				out = append(out, missing(fmt.Sprintf("%s[%d]", at, n), w[n], i[n])...)
			}
			return out
		}
	}
	if !reflect.DeepEqual(was, is) {
		out = append(out, fmt.Sprintf("%s was %v and is %v", at, was, is))
	}
	return out
}
