package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// rawGet is a GET whose body the test parses itself, as an independent reader of an export would.
func (a *app) rawGet(path, cookie string) (int, []byte) {
	a.t.Helper()
	req, _ := http.NewRequest("GET", a.url+path, nil)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

// A person with learning records is kept: the Admin reads what a removal would take first, and a Delete of them is
// refused before anything is queued, audited, while a person with none (an invite never used) is removed. A removal
// an older release queued before Guildhall kept records, found on upgrade, keeps the person, disabled, and their
// records. Only Admins read the impact.
func TestAPersonWithRecordsIsKeptNotRemoved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	carol := a.addPerson("carol@example.com", false, false)
	instructor := a.addPerson("teach@example.com", false, true)
	if r := a.invite(admin, "dan@example.com"); r.status != 201 {
		t.Fatalf("invite dan: %d %v", r.status, r.body)
	}
	version := a.geoAssigned(admin, "carol@example.com")
	l := a.started(carol, 0)
	for _, st := range []map[string]any{l.stmt("initialized", l.activity, true, nil), l.stmt("experienced", l.activity+"/slide/rocks", false, nil)} {
		if r := a.put(l, st); r.status != 204 {
			t.Fatalf("%v: %d", st["verb"], r.status)
		}
	}
	cid := a.personID(admin, "carol@example.com")
	impact := func(cookie string, id any) resp {
		t.Helper()
		return a.do("GET", fmt.Sprintf("/api/people/%v/impact", id), nil, "Cookie", cookie)
	}
	for who, cookie := range map[string]string{"instructor": instructor, "trainee": carol, "nobody": ""} {
		if r := impact(cookie, cid); r.status != map[string]int{"instructor": 403, "trainee": 403, "nobody": 401}[who] {
			t.Fatalf("the impact to %s: %d", who, r.status)
		}
	}
	if r := impact(admin, 999999); r.status != 404 {
		t.Fatalf("the impact of no one: %d", r.status)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", cid), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("disable carol: %d %v", r.status, r.body)
	}
	im := impact(admin, cid)
	if im.status != 200 || im.body["retained"] != true || im.body["registrations"] != 1.0 || im.body["launches"] != 1.0 || im.body["actor"] != true ||
		im.body["attempts"] != 0.0 || !slices.Contains(im.body["held"].([]any), "registrations") || slices.Contains(im.body["held"].([]any), "sessions") {
		t.Fatalf("carol's impact: %d %v", im.status, im.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete", cid), map[string]any{}, "Cookie", admin); r.status != 409 || r.body["code"] != "records_retained" {
		t.Fatalf("delete carol: %d %v", r.status, r.body)
	}
	if got := a.auditOf("person.delete_refused"); len(got) != 1 {
		t.Fatalf("the refusal's audit: %v", got)
	}
	for _, p := range a.people(admin) {
		if p["email"] == "carol@example.com" && (p["deleting"] != false || p["disabled"] != true) {
			t.Fatalf("carol after a refused delete: %v", p)
		}
	}
	dan := a.personID(admin, "dan@example.com")
	if im := impact(admin, dan); im.body["retained"] != false || len(im.body["held"].([]any)) != 0 {
		t.Fatalf("an invite's impact: %v", im.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete", dan), map[string]any{}, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete an invite: %d %v", r.status, r.body)
	}
	eventually(t, "the invite removed", func() bool {
		return !slices.ContainsFunc(a.people(admin), func(p map[string]any) bool { return p["email"] == "dan@example.com" })
	})

	// A removal an older release queued (setup: the person marked deleting and its job, as that release left them),
	// run by this one after an upgrade: carol stays, disabled, with her records.
	a.sql("UPDATE people SET deleting = true WHERE email = 'carol@example.com'")
	a.sql("INSERT INTO jobs (kind, target, run_at) VALUES ('ludus_user', $1, $2)", cid, db.At(time.Now()))
	a.start()
	eventually(t, "the queued removal refused", func() bool { return len(a.auditOf("person.remove_refused")) == 1 })
	var kept map[string]any
	for _, p := range a.people(admin) {
		if p["email"] == "carol@example.com" {
			kept = p
		}
	}
	if kept == nil || kept["deleting"] != false || kept["disabled"] != true || len(a.auditOf("person.removed")) != 1 {
		t.Fatalf("carol after the old removal: %v (removed: %v)", kept, a.auditOf("person.removed"))
	}
	if im := impact(admin, cid); im.body["retained"] != true || im.body["launches"] != 1.0 {
		t.Fatalf("carol's records after the old removal: %v", im.body)
	}
	_, items := a.exported(admin, "statements", map[string]any{"person": cid, "version": version}, 50)
	if !slices.ContainsFunc(items, func(s exportedStatement) bool {
		return s.Class == "interaction" && strings.Contains(s.Statement, "/slide/rocks")
	}) {
		t.Fatalf("her statements after the old removal: %v", items)
	}
}

// Any history keeps a person, whatever table it is in: every table with a foreign key to people but the ephemeral
// ones counts, read from the database itself. An Exam sitting ended before its first launch, with no result, Attempt
// or actor yet, keeps its Trainee: at the impact, at Delete (409, nothing queued) and at a removal an older release
// queued, and the sitting can still be signed off. So does a Course launch an older release kept alone.
func TestAnyHistoryKeepsAPerson(t *testing.T) {
	t.Parallel()
	impact := func(a *app, admin string, id any) map[string]any {
		t.Helper()
		r := a.do("GET", fmt.Sprintf("/api/people/%v/impact", id), nil, "Cookie", admin)
		if r.status != 200 {
			t.Fatalf("impact: %d %v", r.status, r.body)
		}
		return r.body
	}
	keeps := func(a *app, admin string, id any, table string) {
		t.Helper()
		if r := a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
			t.Fatalf("disable: %d %v", r.status, r.body)
		}
		if im := impact(a, admin, id); im["retained"] != true || fmt.Sprint(im["held"]) != "["+table+"]" {
			t.Fatalf("the impact: %v", im)
		}
		if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete", id), map[string]any{}, "Cookie", admin); r.status != 409 || r.body["code"] != "records_retained" {
			t.Fatalf("delete: %d %v", r.status, r.body)
		}
		for _, p := range a.people(admin) {
			if fmt.Sprint(p["id"]) == fmt.Sprint(id) && (p["deleting"] != false || p["disabled"] != true) {
				t.Fatalf("after a refused delete: %v", p)
			}
		}
		// A removal an older release queued (setup: the person marked deleting and its job, as that release left them).
		a.sql("UPDATE people SET deleting = true WHERE id = $1", id)
		a.sql("INSERT INTO jobs (kind, target, run_at) VALUES ('ludus_user', $1, $2)", id, db.At(time.Now()))
		a.start()
		eventually(t, "the queued removal refused", func() bool { return len(a.auditOf("person.remove_refused")) == 1 })
		if im := impact(a, admin, id); im["retained"] != true || fmt.Sprint(im["held"]) != "["+table+"]" || len(a.auditOf("person.removed")) != 0 {
			t.Fatalf("after the old removal: %v", im)
		}
	}
	t.Run("an Exam ended before its first launch", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		admin := a.adminCookie()
		a.addPerson("trainee@example.com", false, false)
		tid := a.personID(admin, "trainee@example.com")
		_, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
		if r := a.endExam(admin, asg, tid); r.status != 204 {
			t.Fatalf("end: %d %v", r.status, r.body)
		}
		keeps(a, admin, tid, "exam_takes")
		if r := a.signOff(admin, asg, tid, "failed", ""); r.status != 204 {
			t.Fatalf("sign off the kept sitting: %d %v", r.status, r.body)
		}
	})
	t.Run("a Course launch of an older release", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		admin := a.adminCookie()
		a.addPerson("bob@example.com", false, false)
		bid := a.personID(admin, "bob@example.com")
		a.sql("INSERT INTO course_launches (person_id, course) VALUES ($1, 'retired-course')", bid) // setup: an older release's launch
		keeps(a, admin, bid, "course_launches")
	})
}

// exportHead is an export as an independent reader parses it.
type exportHead struct {
	ID     int64          `json:"id"`
	Kind   string         `json:"kind"`
	Counts map[string]int `json:"counts"`
	Total  int            `json:"total"`
}

// exportRow is a results export row as an independent reader parses it.
type exportRow struct {
	Seq          int       `json:"seq"`
	Kind         string    `json:"kind"`
	ID           int64     `json:"id"`
	Person       int64     `json:"person"`
	VersionID    int64     `json:"versionId"`
	Unit         string    `json:"unit"`
	Registration string    `json:"registration"`
	At           time.Time `json:"at"`
	State        string    `json:"state"`
	Satisfied    bool      `json:"satisfied"`
	AUs          int       `json:"aus"`
}

// exportedStatement is a statements export item as an independent reader parses it.
type exportedStatement struct {
	Seq          int    `json:"seq"`
	ID           string `json:"id"`
	Class        string `json:"class"`
	VersionID    int64  `json:"versionId"`
	Registration string `json:"registration"`
	Unit         string `json:"unit"`
	Statement    string `json:"statement"`
}

// startExport starts an export of kind with filters; it gives the status, the export and the answer's bytes.
func (a *app) startExport(admin, kind string, filters map[string]any) (int, exportHead, []byte) {
	a.t.Helper()
	b, _ := json.Marshal(map[string]any{"kind": kind, "filters": filters})
	req, _ := http.NewRequest("POST", a.url+"/api/records/exports", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", admin)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	var x exportHead
	json.Unmarshal(body, &x)
	return res.StatusCode, x, body
}

// pagesOf reads export id to its end, limit items a page, and gives each item's bytes. Every page names the export's
// counts, its items are numbered on from the last page's, and the last is complete.
func (a *app) pagesOf(admin string, x exportHead, limit int) []json.RawMessage {
	a.t.Helper()
	var items []json.RawMessage
	for after := 0; ; {
		st, b := a.rawGet(fmt.Sprintf("/api/records/exports/%d?limit=%d&after=%d", x.ID, limit, after), admin)
		var p struct {
			Export   exportHead        `json:"export"`
			Items    []json.RawMessage `json:"items"`
			Next     int               `json:"next"`
			Complete bool              `json:"complete"`
		}
		if st != 200 || json.Unmarshal(b, &p) != nil || fmt.Sprint(p.Export.Counts) != fmt.Sprint(x.Counts) || p.Export.Total != x.Total {
			a.t.Fatalf("export %d after %d: %d %s", x.ID, after, st, b)
		}
		for _, it := range p.Items {
			var head struct {
				Seq int `json:"seq"`
			}
			json.Unmarshal(it, &head)
			if head.Seq != len(items)+1 {
				a.t.Fatalf("item %d where %d was next: %s", head.Seq, len(items)+1, it)
			}
			items = append(items, it)
		}
		if p.Complete != (p.Next == 0) {
			a.t.Fatalf("a page both complete and with a next: %s", b)
		}
		if p.Complete {
			if len(items) != x.Total {
				a.t.Fatalf("export %d gave %d items of %d", x.ID, len(items), x.Total)
			}
			return items
		}
		after = p.Next
	}
}

// exported starts an export and reads it whole; for statements it parses each item, for results the rows.
func (a *app) exported(admin, kind string, filters map[string]any, limit int) (exportHead, []exportedStatement) {
	a.t.Helper()
	st, x, b := a.startExport(admin, kind, filters)
	if st != 201 {
		a.t.Fatalf("start a %s export of %v: %d %s", kind, filters, st, b)
	}
	var out []exportedStatement
	for _, it := range a.pagesOf(admin, x, limit) {
		var s exportedStatement
		if json.Unmarshal(it, &s) != nil {
			a.t.Fatalf("an item: %s", it)
		}
		out = append(out, s)
	}
	tally := map[string]int{}
	for _, s := range out {
		tally[s.Class]++
	}
	if kind == "statements" && fmt.Sprint(tally) != fmt.Sprint(x.Counts) {
		a.t.Fatalf("counts %v of items %v", x.Counts, tally)
	}
	return x, out
}

// resultRows starts a results export with filters and reads it whole, limit rows a page.
func (a *app) resultRows(admin string, filters map[string]any, limit int) (exportHead, []exportRow) {
	a.t.Helper()
	st, x, b := a.startExport(admin, "results", filters)
	if st != 201 {
		a.t.Fatalf("start a results export of %v: %d %s", filters, st, b)
	}
	return x, a.rowsOf(admin, x, limit)
}

// rowsOf reads results export x whole and checks its counts are of its rows.
func (a *app) rowsOf(admin string, x exportHead, limit int) []exportRow {
	a.t.Helper()
	var rows []exportRow
	tally := map[string]int{}
	for _, it := range a.pagesOf(admin, x, limit) {
		var r exportRow
		if json.Unmarshal(it, &r) != nil {
			a.t.Fatalf("a row: %s", it)
		}
		rows = append(rows, r)
		tally[r.Kind]++
	}
	if fmt.Sprint(tally) != fmt.Sprint(x.Counts) {
		a.t.Fatalf("counts %v of rows %v", x.Counts, tally)
	}
	return rows
}

// keyOf is an export row's identity: its kind and ID.
func keyOf(r exportRow) string { return fmt.Sprintf("%s/%d", r.Kind, r.ID) }

// onceEach fails unless rows hold each row once.
func onceEach(t *testing.T, rows []exportRow) map[string]exportRow {
	t.Helper()
	out := map[string]exportRow{}
	for _, r := range rows {
		if _, dup := out[keyOf(r)]; dup {
			t.Fatalf("%s twice", keyOf(r))
		}
		out[keyOf(r)] = r
	}
	return out
}

// byStatement indexes a statements export by statement ID, failing on an ID given twice.
func byStatement(t *testing.T, items []exportedStatement) map[string]exportedStatement {
	t.Helper()
	out := map[string]exportedStatement{}
	for _, s := range items {
		if s.ID == "" {
			continue
		}
		if _, dup := out[s.ID]; dup {
			t.Fatalf("%s twice: %v", s.ID, items)
		}
		if (s.Class == "unverified" || s.Class == "missing" || s.Class == "unresolved") != (s.Statement == "") {
			t.Fatalf("a statement given or held back against its class: %+v", s)
		}
		out[s.ID] = s
	}
	return out
}

// The results export is fixed when it starts: every Attempt, signed Exam record and standing once, read in one
// snapshot. Its pages, of any size and asked again, give the same rows; a write that commits while it starts, or after,
// never shows in it or moves its counts. It expires after a day. Its filters bound it. It holds no email, note or answer.
// Admins only, each start and page audited.
func TestTheResultsExportIsFixedWhenItStarts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	carol := a.addPerson("carol@example.com", false, false)     // guildhallp3
	bob := a.addPerson("bob@example.com", false, false)         // guildhallp4
	instructor := a.addPerson("teach@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	exam, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(0))
	a.examTaken(admin, trainee, exam, tid)
	a.endExam(admin, asg, tid)
	if r := a.signOff(admin, asg, tid, "passed", "Good."); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	v1 := a.publicCourse(admin, "one-flag", carryCourse("One", "kali-desktop"))
	a.passOne(carol, "guildhallp3", "one-flag")
	a.graded(carol, "one-flag", map[string]string{"fixed": "abc"})
	a.passOne(bob, "guildhallp4", "one-flag")
	a.graded(bob, "one-flag", map[string]string{"fixed": "abc"})
	cid, bid := a.personID(admin, "carol@example.com"), a.personID(admin, "bob@example.com")
	person := func(id any) int64 { return int64(id.(float64)) }

	x, whole := a.resultRows(admin, map[string]any{}, 500)
	all := onceEach(t, whole)
	if n := x.Counts; n["attempt"] < 6 || n["exam_record"] != 2 || n["standing"] != 3 || x.Total != len(whole) {
		t.Fatalf("the counts %v of %d rows", n, len(whole))
	}
	for _, u := range []struct {
		cookie string
		who    any
	}{{carol, cid}, {bob, bid}} {
		for _, at := range a.unit(u.cookie, "one-flag")["attempts"].([]any) {
			r, ok := all[fmt.Sprintf("attempt/%v", at.(map[string]any)["id"])]
			if !ok || r.Person != person(u.who) || r.VersionID != person(v1) || r.State != "graded" {
				t.Fatalf("attempt %v in the export: %+v", at, r)
			}
		}
	}
	for _, r := range whole {
		switch r.Kind {
		case "exam_record":
			if r.State != "signed" || r.Person != person(tid) {
				t.Fatalf("a signed record: %+v", r)
			}
		case "standing":
			if r.Registration == "" || !r.Satisfied || r.State != "satisfied" {
				t.Fatalf("a standing: %+v", r)
			}
		}
	}
	for _, it := range a.pagesOf(admin, x, 500) {
		if s := string(it); strings.Contains(s, "@") || strings.Contains(s, "Good.") || strings.Contains(s, `"abc"`) {
			t.Fatalf("the results export holds an email, a note or an answer: %s", s)
		}
	}

	// Any page size gives the same rows, and a page asked again is the same bytes. A write that commits while an
	// export starts, or after, is not in it, and its counts stay.
	for _, size := range []int{1, 2, 7} {
		if got := a.rowsOf(admin, x, size); fmt.Sprint(got) != fmt.Sprint(whole) {
			t.Fatalf("by %d: %v\nwhole: %v", size, got, whole)
		}
	}
	page := fmt.Sprintf("/api/records/exports/%d?limit=3&after=3", x.ID)
	if _, b1 := a.rawGet(page, admin); func() bool { _, b2 := a.rawGet(page, admin); return string(b1) != string(b2) }() {
		t.Fatal("a page asked again differs")
	}
	a.graded(carol, "one-flag", map[string]string{"fixed": "abc"}) // an Attempt made after the first export started
	if again := a.rowsOf(admin, x, 500); fmt.Sprint(again) != fmt.Sprint(whole) {
		t.Fatalf("the first export after a new Attempt: %v", again)
	}
	reached, release := a.holdQuery("turn") // the rows are read, the export not yet kept
	type started struct {
		status int
		x      exportHead
		body   []byte
	}
	starting := make(chan started, 1)
	go func() {
		st, x, b := a.startExport(admin, "results", map[string]any{})
		starting <- started{st, x, b}
	}()
	<-reached
	a.graded(carol, "one-flag", map[string]string{"fixed": "abc"}) // and one that commits while another starts
	release()
	s := <-starting
	st, during, b := s.status, s.x, s.body
	if st != 201 || during.Counts["attempt"] != x.Counts["attempt"]+1 {
		t.Fatalf("the export started during a write: %d %s", st, b)
	}
	if got, by2 := a.rowsOf(admin, during, 500), a.rowsOf(admin, during, 2); fmt.Sprint(got) != fmt.Sprint(by2) {
		t.Fatalf("read after the write committed: %v", got)
	}
	if after, _ := a.resultRows(admin, map[string]any{}, 500); after.Counts["attempt"] != x.Counts["attempt"]+2 {
		t.Fatalf("a new export: %v, the first: %v", after.Counts, x.Counts)
	}
	a.sql("UPDATE record_exports SET expires_at = $2 WHERE id = $1", during.ID, db.At(time.Now())) // setup: a day has passed
	if st, b := a.rawGet(fmt.Sprintf("/api/records/exports/%d", during.ID), admin); st != 404 {
		t.Fatalf("an expired export: %d %s", st, b)
	}

	// Filters bound it; bad ones are refused.
	_, whole = a.resultRows(admin, map[string]any{}, 500)
	hourAgo := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	for _, c := range []struct {
		f    map[string]any
		want func(r exportRow) bool
	}{
		{map[string]any{"person": bid}, func(r exportRow) bool { return r.Person == person(bid) }},
		{map[string]any{"version": v1}, func(r exportRow) bool { return r.VersionID == person(v1) }},
		{map[string]any{"course": "exam"}, func(r exportRow) bool { return r.VersionID == person(exam) }},
		{map[string]any{"since": hourAgo}, func(exportRow) bool { return true }},
	} {
		_, got := a.resultRows(admin, c.f, 4)
		var expect []exportRow
		for _, r := range whole {
			if c.want(r) {
				r.Seq = len(expect) + 1
				expect = append(expect, r)
			}
		}
		if len(got) == 0 || fmt.Sprint(got) != fmt.Sprint(expect) {
			t.Fatalf("filtered by %v: %v\nwant %v", c.f, got, expect)
		}
	}
	for _, body := range []string{"{}", `{"kind":"all"}`, `{"kind":"results","filters":{"email":"bob@example.com"}}`,
		`{"kind":"results","filters":{"person":-1}}`, `{"kind":"results","filters":{"since":"yesterday"}}`,
		`{"kind":"results","filters":{"since":"2026-12-02T00:00:00Z","until":"2026-12-01T00:00:00Z"}}`,
		`{"kind":"statements","filters":{}}`, `{"kind":"statements","filters":{"person":1,"course":"exam"}}`} {
		req, _ := http.NewRequest("POST", a.url+"/api/records/exports", strings.NewReader(body))
		req.Header.Set("Cookie", admin)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 400 {
			t.Fatalf("start %s: %d", body, res.StatusCode)
		}
	}
	for q, want := range map[string]int{"limit=0": 400, "limit=501": 400, "after=-1": 400, "after=99999": 400, "email=x": 400, "after=1&after=2": 400} {
		if st, b := a.rawGet(fmt.Sprintf("/api/records/exports/%d?%s", x.ID, q), admin); st != want {
			t.Fatalf("page ?%s: %d %s", q, st, b)
		}
	}
	if st, _ := a.rawGet("/api/records/exports/999999", admin); st != 404 {
		t.Fatalf("no such export: %d", st)
	}

	if _, got := a.resultRows(admin, map[string]any{"until": hourAgo}, 4); len(got) != 0 {
		t.Fatalf("rows until an hour ago: %v", got)
	}

	for who, cookie := range map[string]string{"instructor": instructor, "trainee": carol, "nobody": ""} {
		want := map[string]int{"instructor": 403, "trainee": 403, "nobody": 401}[who]
		if st, _, _ := a.startExport(cookie, "results", map[string]any{}); st != want {
			t.Fatalf("start to %s: %d", who, st)
		}
		for _, path := range []string{fmt.Sprintf("/api/records/exports/%d", x.ID), "/api/records/actors"} {
			if st, _ := a.rawGet(path, cookie); st != want {
				t.Fatalf("%s to %s: %d", path, who, st)
			}
		}
	}
	if len(a.auditOf("records.export_results")) < 9 || len(a.auditOf("records.export_read")) < 30 || len(a.auditOf("records.export_actors")) != 0 {
		t.Fatalf("the exports' audit: %d started, %d read", len(a.auditOf("records.export_results")), len(a.auditOf("records.export_read")))
	}
}

// A Course with no Range, completed, is in the results export by its verified standing: one row of its
// registration, satisfied, with its provenance, once across pages, filtered by person, version and time, and no
// Attempt or credit. Its registration is the one its statements are in.
func TestACompletedCourseWithoutRangesIsInTheResults(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	dave := a.addPerson("dave@example.com", false, false)
	a.writeCourse("quiz", map[string]string{"course.yml": "title: Quiz\nunits:\n  - kind: quiz\n    key: q\n    title: Q\n    move_on: Completed\n    pass_mark: 1\n" +
		"    questions:\n      - {key: q, prompt: \"Pick a\", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}\n"})
	id := a.submitFolder(admin, "quiz")
	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	did := a.personID(admin, "dave@example.com")
	a.assign(admin, map[string]any{"kind": "course", "slug": "quiz", "personIds": []any{did}})
	l, _ := a.playAU(dave, "quiz", a.auIndex(dave, "quiz", "q"), "")
	if r := a.auDo(dave, l, "responses", map[string]any{"responses": map[string]string{"q": "a"}}); r.status != 200 {
		t.Fatalf("answer: %d %v", r.status, r.body)
	}
	if r := a.auDo(dave, l, "close", nil); r.status != 204 {
		t.Fatalf("close: %d %v", r.status, r.body)
	}
	filters := map[string]any{"person": did, "version": id, "since": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}
	var rows []exportRow
	eventually(t, "the standing verified", func() bool {
		_, rows = a.resultRows(admin, filters, 1)
		return len(rows) == 1 && rows[0].Satisfied
	})
	r := rows[0]
	if r.Kind != "standing" || r.State != "satisfied" || r.AUs != 1 || r.Person != person64(did) || r.VersionID != id || r.Registration == "" {
		t.Fatalf("the standing: %+v", r)
	}
	_, items := a.exported(admin, "statements", map[string]any{"person": did, "version": id}, 50)
	if len(items) == 0 || slices.ContainsFunc(items, func(s exportedStatement) bool {
		return s.Registration != r.Registration && s.Class != "missing" && s.Class != "unresolved"
	}) {
		t.Fatalf("its statements: %v", items)
	}
	if _, none := a.resultRows(admin, map[string]any{"person": did, "until": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}, 10); len(none) != 0 {
		t.Fatalf("before it: %v", none)
	}
}

// The statements export of one person gives every statement of their registrations once, byte for byte as Guildhall keeps it,
// with what it is, whatever size its pages are, and none of anyone else's. A version or a time bounds it.
func TestTheStatementsExportGivesEveryStatementOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false) // guildhallp2
	bob := a.addPerson("bob@example.com", false, false)
	aid, bid := a.personID(admin, "alice@example.com"), a.personID(admin, "bob@example.com")
	geo := a.geoAssigned(admin, "alice@example.com")
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{bid}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.approvedKali(admin)
	v1 := a.publicCourse(admin, "one-flag", carryCourse("One", "kali-desktop"))
	a.passOne(alice, "guildhallp2", "one-flag")
	for _, who := range []string{alice, bob} {
		l := a.started(who, 0)
		for _, st := range []map[string]any{l.stmt("initialized", l.activity, true, nil), l.stmt("answered", l.activity+"/q1", false, func(st map[string]any) {
			st["result"] = map[string]any{"response": "rock & roll,  twice", "success": true}
		})} {
			if r := a.put(l, st); r.status != 204 {
				t.Fatalf("%v: %d %s", st["verb"], r.status, r.body)
			}
		}
	}
	// Past one page of anything: 1,001 more of alice's own interactions.
	ids := make([]string, 1001)
	for i := range ids {
		ids[i] = "('" + stmtID() + "')"
	}
	if err := a.pool.Tx(t.Context(), func(tx *db.Tx) error {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO cmi5_statements (id, registration_id, session, au_index, lms, verb, body, stored_at)
			SELECT v.column1, s.registration_id, s.session, s.au_index, s.lms, s.verb, s.body, s.stored_at FROM (SELECT s.* FROM cmi5_statements s
			JOIN registrations r ON r.id = s.registration_id WHERE r.person_id = $1 AND s.verb LIKE '%/answered' LIMIT 1) s
			CROSS JOIN (VALUES `+strings.Join(ids, ", ")+`) v`, aid)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	hers := map[string]string{}
	rows, err := a.pool.QueryContext(context.Background(), "SELECT s.id, s.body FROM cmi5_statements s JOIN registrations r ON r.id = s.registration_id WHERE r.person_id = $1", aid)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, body string
		if err := rows.Scan(&id, &body); err != nil {
			t.Fatal(err)
		}
		hers[id] = body
	}
	if rows.Err() != nil || len(hers) < 1008 {
		t.Fatalf("%d statements of alice's: %v", len(hers), rows.Err())
	}
	x, items := a.exported(admin, "statements", map[string]any{"person": aid}, 500)
	got := byStatement(t, items)
	if len(got) != len(hers) {
		t.Fatalf("%d of alice's %d statements", len(got), len(hers))
	}
	for id, body := range hers {
		if s := got[id]; s.Statement != body || s.Registration == "" || s.VersionID != geo && s.VersionID != person64(v1) {
			t.Fatalf("statement %s: %+v, kept as %s", id, s, body)
		}
	}
	if c := x.Counts; c["interaction"] != 1002 || c["au"] == 0 || c["course"] != 1 {
		t.Fatalf("the classes: %v", c)
	}
	page := fmt.Sprintf("/api/records/exports/%d?limit=500&after=500", x.ID)
	if s1, b1 := a.rawGet(page, admin); s1 != 200 || func() bool { _, b2 := a.rawGet(page, admin); return string(b1) != string(b2) }() {
		t.Fatalf("a page read again: %d %s", s1, b1)
	}

	_, byVersion := a.exported(admin, "statements", map[string]any{"person": aid, "version": v1}, 50)
	if len(byVersion) == 0 || slices.ContainsFunc(byVersion, func(s exportedStatement) bool { return s.VersionID != person64(v1) }) {
		t.Fatalf("by version: %v", byVersion)
	}
	if _, later := a.exported(admin, "statements", map[string]any{"person": aid, "since": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, 50); len(later) != 0 {
		t.Fatalf("since an hour from now: %v", later)
	}
	if st, _, _ := a.startExport(admin, "statements", map[string]any{"person": 999999}); st != 404 {
		t.Fatalf("the statements of no one: %d", st)
	}
}

// person64 is a JSON ID as int64.
func person64(id any) int64 { return int64(id.(float64)) }

// The identity map is its own export, under its own audit action: each person's ID as the other exports name them,
// their email, and their actor once they have one.
func TestTheIdentityMapIsItsOwnExport(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	carol := a.addPerson("carol@example.com", false, false)
	a.addPerson("bob@example.com", false, false)
	a.geoAssigned(admin, "carol@example.com")
	l := a.started(carol, 0)
	var actor struct {
		Account struct{ HomePage, Name string } `json:"account"`
	}
	json.Unmarshal([]byte(l.actor), &actor)
	var people []map[string]any
	for after := ""; ; {
		path := "/api/records/actors?limit=1"
		if after != "" {
			path += "&after=" + url.QueryEscape(after)
		}
		r := a.do("GET", path, nil, "Cookie", admin)
		if r.status != 200 {
			t.Fatalf("the identity map: %d %v", r.status, r.body)
		}
		for _, p := range r.body["people"].([]any) {
			people = append(people, p.(map[string]any))
		}
		if r.body["complete"] == true {
			break
		}
		after = r.body["next"].(string)
	}
	byEmail := map[string]map[string]any{}
	for _, p := range people {
		if _, dup := byEmail[p["email"].(string)]; dup {
			t.Fatalf("%v twice", p["email"])
		}
		byEmail[p["email"].(string)] = p
	}
	c, b := byEmail["carol@example.com"], byEmail["bob@example.com"]
	if len(people) != 3 || c == nil || b == nil || fmt.Sprint(c["person"]) != fmt.Sprint(a.personID(admin, "carol@example.com")) ||
		fmt.Sprint(c["actor"]) != fmt.Sprintf("map[homePage:%s name:%s]", actor.Account.HomePage, actor.Account.Name) || b["actor"] != nil {
		t.Fatalf("the identity map: %v", people)
	}
	one := a.do("GET", fmt.Sprintf("/api/records/actors?person=%v", a.personID(admin, "bob@example.com")), nil, "Cookie", admin)
	if ps := one.body["people"].([]any); len(ps) != 1 || ps[0].(map[string]any)["email"] != "bob@example.com" {
		t.Fatalf("bob's entry: %v", one.body)
	}
	if r := a.do("GET", "/api/records/actors?version=1", nil, "Cookie", admin); r.status != 400 {
		t.Fatalf("the identity map by version: %d", r.status)
	}
	if n := len(a.auditOf("records.export_actors")); n != 4 || len(a.auditOf("records.export_results")) != 0 {
		t.Fatalf("the identity map's audit: %d", n)
	}
}
