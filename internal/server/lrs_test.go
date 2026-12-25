package server_test

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/clock"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// reader makes a reader of course (all when empty) as the Admin and returns its Authorization header and answer.
func (a *app) reader(admin, name, course string) (string, resp) {
	a.t.Helper()
	r := a.do("POST", "/api/settings/records/readers", map[string]any{"name": name, "course": course}, "Cookie", admin)
	if r.status != 201 {
		a.t.Fatalf("reader %s: %d %v", name, r.status, r.body)
	}
	return basic(r.body["key"], r.body["secret"]), r
}

func basic(key, secret any) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(fmt.Sprint(key, ":", secret)))
}

// read asks the readers' endpoint; at is the path under it, or a more link.
func (a *app) read(auth, method, at string, q url.Values, body string, headers ...string) dresp {
	a.t.Helper()
	if !strings.HasPrefix(at, "/") {
		at = "/xapi/" + at
	}
	if q != nil {
		at += "?" + q.Encode()
	}
	req, _ := http.NewRequest(method, a.url+at, strings.NewReader(body))
	req.Header.Set("Authorization", auth)
	req.Header.Set("X-Experience-API-Version", "1.0.3")
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return dresp{res.StatusCode, res.Header, string(b)}
}

// page is the IDs of a statements answer, and its more link.
func page(t *testing.T, r dresp) ([]string, string) {
	t.Helper()
	var p struct {
		Statements []struct{ ID string }
		More       string
	}
	if r.status != 200 || json.Unmarshal([]byte(r.body), &p) != nil {
		t.Fatalf("statements: %d %s", r.status, r.body)
	}
	ids := []string{}
	for _, s := range p.Statements {
		ids = append(ids, s.ID)
	}
	return ids, p.More
}

// An Admin alone makes a reader. Its secret is shown once and kept as a hash; it reads statements, and never a document
// or a preference; it writes nothing, by any syntax; and removed, it is over at once.
func TestAReaderOnlyReadsStatements(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("teacher@example.com", false, true)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.started(trainee, 0)
	st := l.stmt("initialized", l.activity, true, nil)
	if r := a.put(l, st); r.status != 204 {
		t.Fatal(r)
	}
	if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":3}`); r.status != 204 {
		t.Fatal(r)
	}
	for _, c := range []string{trainee, instructor, ""} {
		if r := a.do("POST", "/api/settings/records/readers", map[string]any{"name": "x"}, "Cookie", c); r.status != 403 && r.status != 401 {
			t.Errorf("not an Admin made a reader: %d", r.status)
		}
		if r := a.do("GET", "/api/settings/records", nil, "Cookie", c); r.status != 403 && r.status != 401 {
			t.Errorf("not an Admin reads the settings: %d", r.status)
		}
	}
	for _, bad := range []map[string]any{{"name": " "}, {"name": "x", "course": "none"}} {
		if r := a.do("POST", "/api/settings/records/readers", bad, "Cookie", admin); r.status != 400 {
			t.Errorf("%v: %d", bad, r.status)
		}
	}
	auth, made := a.reader(admin, "Warehouse", "")
	secret := made.body["secret"].(string)
	set := a.do("GET", "/api/settings/records", nil, "Cookie", admin)
	if b, _ := json.Marshal(set.body); strings.Contains(string(b), secret) || !strings.Contains(string(b), "Warehouse") {
		t.Fatalf("the settings: %s", b)
	}
	if a.dbHolds(secret) || leaks(a.logs.String(), secret, auth) != "" {
		t.Fatal("the secret is kept or logged")
	}

	ids, _ := page(t, a.read(auth, "GET", "statements", nil, ""))
	if len(ids) != 2 || ids[0] != st["id"] { // newest first; launched before it
		t.Fatalf("read %v", ids)
	}
	if r := a.read(auth, "GET", "agents", url.Values{"agent": {l.actor}}, ""); r.status != 200 || !strings.Contains(r.body, `"Person"`) {
		t.Fatalf("agents: %d %s", r.status, r.body)
	}
	k := a.kept()
	b, _ := json.Marshal(st)
	void, _ := json.Marshal(map[string]any{"actor": st["actor"], "verb": map[string]any{"id": verbIRI + "voided"}, "object": map[string]any{"objectType": "StatementRef", "id": st["id"]}})
	form := url.Values{"statementId": {stmtID()}, "content": {string(void)}}.Encode()
	profile := url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {l.actor}}
	for name, r := range map[string]dresp{
		"a statement":           a.read(auth, "POST", "statements", nil, string(b)),
		"a voiding":             a.read(auth, "POST", "statements", nil, string(void)),
		"a voiding, as a form":  a.read(auth, "POST", "statements", url.Values{"method": {"PUT"}}, form, "Content-Type", "application/x-www-form-urlencoded"),
		"state read":            a.read(auth, "GET", "activities/state", l.stateQuery("bookmark"), ""),
		"state listed":          a.read(auth, "GET", "activities/state", url.Values{"activityId": {l.activity}, "agent": {l.actor}}, ""),
		"state written":         a.read(auth, "PUT", "activities/state", l.stateQuery("bookmark"), "{}"),
		"state deleted":         a.read(auth, "DELETE", "activities/state", l.stateQuery("bookmark"), ""),
		"LaunchData":            a.read(auth, "GET", "activities/state", l.stateQuery("LMS.LaunchData"), ""),
		"preferences read":      a.read(auth, "GET", "agents/profile", profile, ""),
		"preferences written":   a.read(auth, "POST", "agents/profile", profile, "{}"),
		"an activity's profile": a.read(auth, "GET", "activities/profile", url.Values{"activityId": {l.activity}}, ""),
	} {
		if r.status != 403 {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
	if a.kept() != k {
		t.Fatal("a reader changed something")
	}
	// Neither an activity's token nor half a credential reads, and a reader's credential is no session's.
	for name, h := range map[string]string{"none": "", "an activity's token": "Basic " + l.token, "another secret": basic(made.body["key"], "x"), "no secret": basic(made.body["key"], ""),
		"a person": basic(adminEmail, adminPass)} {
		if r := a.read(h, "GET", "statements", nil, ""); r.status != 401 || strings.Contains(r.body, "statements") {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
	if r := a.xapi(l, "GET", "activities/state", l.stateQuery("bookmark"), "", "Authorization", auth); r.status != 403 {
		t.Errorf("a reader at an activity's endpoint: %d", r.status)
	}
	if r := a.read("", "GET", "about", nil, ""); r.status != 200 || !strings.Contains(r.body, "1.0.3") {
		t.Errorf("about: %d %s", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/settings/records/readers/%v/delete", made.body["id"]), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("remove: %d", r.status)
	}
	if r := a.read(auth, "GET", "statements", nil, ""); r.status != 401 {
		t.Errorf("a removed reader reads: %d", r.status)
	}
	if acts := a.auditActions(); !slices.Contains(acts, "records.reader_add") || !slices.Contains(acts, "records.reader_remove") {
		t.Errorf("audited: %v", acts)
	}
}

// A reader of one Course learns nothing of another: not by a list, its more links or a cursor of its own making, not by
// a person or an activity both have, not by a statement's ID, voided or not, nor through a reference between the two.
func TestAReaderOfOneCourseLearnsNothingOfAnother(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	a.writeCourse("ore", map[string]string{"cmi5.zip": zipOf(t, map[string]string{"cmi5.xml": strings.ReplaceAll(geologyXML, "geology", "ore"),
		"lesson one/index.html": "<p>1</p>", "quiz two/index.html": "<p>2</p>", "wrap.html": "<p>3</p>"})})
	if r := a.approveCourse(admin, a.submitFolder(admin, "ore")); r.status != 200 {
		t.Fatal(r)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "ore", "personIds": []any{a.personID(admin, "trainee@example.com")}}); r.status != 201 {
		t.Fatal(r)
	}
	const shared, secret = "https://example.com/shared/video", "Only in the other Course"
	say := func(l launched, slug string, definition any) string {
		t.Helper()
		group := func(st map[string]any) {
			st["context"].(map[string]any)["contextActivities"].(map[string]any)["grouping"] = []any{map[string]any{"id": "https://publisher.example/" + slug + "/au/how"}}
		}
		if r := a.put(l, l.stmt("initialized", l.activity, true, group)); r.status != 204 {
			t.Fatal(r)
		}
		st := l.stmt("experienced", shared, false, func(st map[string]any) {
			group(st)
			st["object"].(map[string]any)["definition"] = map[string]any{"name": definition}
		})
		if r := a.put(l, st); r.status != 204 {
			t.Fatal(r)
		}
		return st["id"].(string)
	}
	mine := a.started(trainee, 0)
	own := say(mine, "geology", map[string]any{"en-US": "Ours"})
	theirs := a.startedOf(trainee, "ore", 0, "Normal")
	other := say(theirs, "ore", map[string]any{"fr-FR": secret})
	// No credential of Guildhall's writes these: a reference from each Course to the other's statement, and one voiding each.
	insert := func(reg, verb, ref string) string {
		id := stmtID()
		body := mustJSON(map[string]any{"id": id, "object": map[string]any{"objectType": "StatementRef", "id": ref}})
		a.sql(`INSERT INTO cmi5_statements (id, registration_id, session, au_index, lms, verb, body, stored_at, ref)
			SELECT $1, r.id, '', 0, false, $2, $5, $6, $3 FROM registrations r WHERE r.code = $4`, id, verb, ref, reg, string(body), db.At(clock.Now()))
		return id
	}
	insert(theirs.reg, verbIRI+"voided", own) // voids nothing of the other registration's
	pointer := insert(mine.reg, "https://example.com/noted", other)
	gone := insert(theirs.reg, "https://example.com/gone", "")
	insert(theirs.reg, verbIRI+"voided", gone)

	one, _ := a.reader(admin, "One", "geo")
	all, _ := a.reader(admin, "All", "")
	inOwn := map[string]bool{}
	for _, s := range a.statements() {
		if s.reg == mine.reg {
			inOwn[s.id] = true
		}
	}
	seen := map[string]bool{}
	q := url.Values{"limit": {"1"}}
	for at := "statements"; at != ""; q = nil {
		var ids []string
		if ids, at = page(t, a.read(one, "GET", at, q, "")); len(ids) != 1 || !inOwn[ids[0]] || seen[ids[0]] {
			t.Fatalf("a page holds %v", ids)
		}
		seen[ids[0]] = true
	}
	if len(seen) != len(inOwn) {
		t.Errorf("read %d of %d", len(seen), len(inOwn))
	}
	// Nor does an ID in them count what the others have: the version's part of an activity ID is random.
	versionID := regexp.MustCompile(`^https://guildhall\.invalid/cmi5/lms/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}/au/0$`)
	if !versionID.MatchString(mine.activity) || strings.HasPrefix(mine.activity, strings.TrimSuffix(theirs.activity, "/au/0")) {
		t.Errorf("the activity IDs: %s, and of the other Course %s", mine.activity, theirs.activity)
	}
	for name, c := range map[string]struct {
		q    url.Values
		none bool // only the other Course has any
	}{
		"its person":               {url.Values{"agent": {mine.actor}, "related_agents": {"true"}}, false},
		"an activity both have":    {url.Values{"activity": {shared}, "related_activities": {"true"}}, false},
		"a verb both have":         {url.Values{"verb": {verbIRI + "experienced"}}, false},
		"oldest first":             {url.Values{"since": {"2020-01-01T00:00:00Z"}, "ascending": {"true"}}, false},
		"the other's activity":     {url.Values{"activity": {theirs.activity}, "related_activities": {"true"}}, true},
		"the other's publisher":    {url.Values{"activity": {"https://publisher.example/ore/au/how"}, "related_activities": {"true"}}, true},
		"the other's registration": {url.Values{"registration": {theirs.reg}}, true},
		"the other's verb":         {url.Values{"verb": {"https://example.com/gone"}}, true},
	} {
		ids, more := page(t, a.read(one, "GET", "statements", c.q, ""))
		if slices.ContainsFunc(ids, func(id string) bool { return !inOwn[id] }) || c.none != (len(ids) == 0) || more != "" {
			t.Errorf("%s: gave %v, more %q", name, ids, more)
		}
	}
	// The reference is there, and does not say that what it refers to exists or has that verb.
	if ids, _ := page(t, a.read(one, "GET", "statements", url.Values{"verb": {verbIRI + "experienced"}}, "")); slices.Contains(ids, pointer) {
		t.Error("a reference is found by what the other Course's statement says")
	}
	if ids, _ := page(t, a.read(all, "GET", "statements", url.Values{"verb": {verbIRI + "experienced"}}, "")); !slices.Contains(ids, pointer) || !slices.Contains(ids, other) {
		t.Errorf("the reader of all found %v", ids)
	}
	// Another Course's statement is as one that is nowhere.
	for _, k := range []string{"statementId", "voidedStatementId"} {
		for _, id := range []string{other, gone} {
			got, none := a.read(one, "GET", "statements", url.Values{k: {id}}, ""), a.read(one, "GET", "statements", url.Values{k: {stmtID()}}, "")
			if got.status != 404 || got.body != none.body || none.status != 404 {
				t.Errorf("%s of the other Course: %d %q, of none %d %q", k, got.status, got.body, none.status, none.body)
			}
		}
	}
	got, none := a.read(one, "GET", "statements", url.Values{"cursor": {other}}, ""), a.read(one, "GET", "statements", url.Values{"cursor": {stmtID()}}, "")
	if got.status != 400 || got.body != none.body {
		t.Errorf("the other Course's statement as a cursor: %d %q, not %q", got.status, got.body, none.body)
	}
	if r := a.read(all, "GET", "statements", url.Values{"voidedStatementId": {gone}}, ""); r.status != 200 {
		t.Errorf("the voided one, to the reader of all: %d", r.status)
	}
	if r := a.read(one, "GET", "statements", url.Values{"statementId": {own}}, ""); r.status != 200 {
		t.Errorf("its own statement, which another registration's names in a voiding: %d", r.status)
	}
	if r := a.read(one, "GET", "activities", url.Values{"activityId": {shared}}, ""); r.status != 200 || strings.Contains(r.body, secret) || !strings.Contains(r.body, "Ours") {
		t.Errorf("the activity both have: %s", r.body)
	}
	if r := a.read(all, "GET", "activities", url.Values{"activityId": {shared}}, ""); !strings.Contains(r.body, secret) || !strings.Contains(r.body, "Ours") {
		t.Errorf("the activity both have, to the reader of all: %s", r.body)
	}
	nobody := strings.Replace(mine.actor, mine.account(), "nobody", 1)
	if r := a.read(one, "GET", "agents", url.Values{"agent": {nobody}}, ""); r.status != 200 || !strings.Contains(r.body, "nobody") {
		t.Errorf("a person who is nowhere is told from others: %d %s", r.status, r.body)
	}
}

// An activity's token reaches no further than its session, whatever it says of itself: no list, no voiding, no graded
// result or satisfaction, nobody else's statement written over, and nothing after its launch.
func TestAnActivityReachesOnlyItsOwnSession(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com", "other@example.com")
	o, l := a.started(other, 0), a.started(trainee, 0)
	theirs := o.stmt("initialized", o.activity, true, nil)
	for _, x := range []struct {
		l  launched
		st map[string]any
	}{{o, theirs}, {l, l.stmt("initialized", l.activity, true, nil)}} {
		if r := a.put(x.l, x.st); r.status != 204 {
			t.Fatal(r)
		}
	}
	if r := a.xapi(o, "PUT", "activities/state", o.stateQuery("bookmark"), `{"private":1}`); r.status != 204 {
		t.Fatal(r)
	}
	k := a.kept()
	ref := func(st map[string]any) {
		st["object"] = map[string]any{"objectType": "StatementRef", "id": theirs["id"]}
	}
	stolen := l.stmt("experienced", l.activity+"/slide/1", false, func(st map[string]any) { st["id"] = theirs["id"] })
	for name, c := range map[string]struct {
		r    dresp
		want int
	}{
		"every statement":        {a.xapi(l, "GET", "statements", nil, ""), 403},
		"every statement, form":  {a.xapi(l, "POST", "statements", url.Values{"method": {"GET"}}, "limit=5", "Content-Type", "application/x-www-form-urlencoded"), 403},
		"another's state":        {a.xapi(l, "GET", "activities/state", o.stateQuery("bookmark"), ""), 403},
		"another's state, form":  {a.xapi(l, "POST", "activities/state", url.Values{"method": {"GET"}}, o.stateQuery("bookmark").Encode(), "Content-Type", "application/x-www-form-urlencoded"), 403},
		"another's voided":       {a.put(l, l.stmt("voided", "", false, ref)), 403},
		"another's referred to":  {a.put(l, l.stmt("experienced", "", false, ref)), 403},
		"a grade":                {a.put(l, l.stmt("scored", "https://guildhall.invalid/range-unit/geo/x", false, func(st map[string]any) { st["verb"] = map[string]any{"id": cmi5.VerbWaived} })), 403},
		"passed for another":     {a.put(l, o.stmt("passed", o.activity, true, func(st map[string]any) { st["result"] = map[string]any{"success": true, "duration": "PT1S"} })), 403},
		"satisfied":              {a.put(l, l.stmt(cmi5.VerbSatisfied, l.activity, true, nil)), 403},
		"another's statement ID": {a.put(l, stolen), 409},
		"malformed":              {a.put(l, l.stmt("experienced", "no IRI", false, nil)), 400},
	} {
		if c.r.status != c.want {
			t.Errorf("%s: %d %s", name, c.r.status, c.r.body)
		}
	}
	if a.kept() != k {
		t.Fatal("an activity changed what is not its own")
	}
	if r := a.put(l, l.ended(nil)); r.status != 204 {
		t.Fatal(r)
	}
	if r := a.xapi(l, "GET", "activities/state", l.stateQuery("LMS.LaunchData"), ""); r.status != 403 {
		t.Errorf("the token after its session: %d", r.status)
	}
}

// An activity may send attachments with its own statements, each as its hash says, within what a request and a
// registration may hold. They come back only inside the multipart answer to a reader who reaches their statement.
func TestAnActivitySendsAttachments(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com", "other@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "ctf", ctfCourse())
	l, o := a.started(trainee, 0), a.started(other, 0)
	for _, x := range []launched{l, o} {
		if r := a.put(x, x.stmt("initialized", x.activity, true, nil)); r.status != 204 {
			t.Fatal(r)
		}
	}
	const page = "<script>alert(1)</script>"
	hash := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	with := func(l launched, content string) map[string]any {
		return l.stmt("experienced", l.activity+"/slide/1", false, func(st map[string]any) {
			st["attachments"] = []any{map[string]any{"usageType": "https://example.com/essay", "display": map[string]any{"en": "Essay"}, "contentType": "text/html", "length": len(content), "sha2": hash(content)}}
		})
	}
	send := func(l launched, st map[string]any, files ...cmi5.File) dresp {
		t.Helper()
		js, _ := json.Marshal(st)
		body, ct, err := cmi5.Multipart(js, files)
		if err != nil {
			t.Fatal(err)
		}
		return a.xapi(l, "POST", "statements", nil, string(body), "Content-Type", ct)
	}
	essay := cmi5.File{SHA2: hash(page), Type: "text/html", Content: []byte(page)}
	st := with(l, page)
	for range 2 { // the same again changes nothing
		if r := send(l, st, essay); r.status != 200 {
			t.Fatalf("an attachment: %d %s", r.status, r.body)
		}
	}
	k := a.kept()
	big := strings.Repeat("x", 1<<20)
	for name, c := range map[string]struct {
		r    dresp
		want int
		says string
	}{
		"another hash":              {send(l, with(l, page), cmi5.File{SHA2: hash("x"), Type: "text/html", Content: []byte(page)}), 400, "hash"},
		"content nobody names":      {send(l, l.stmt("experienced", l.activity+"/slide/1", false, nil), essay), 400, "no statement names"},
		"the content left out":      {send(l, with(l, page)), 400, "did not come"},
		"another's, by its hash":    {send(o, with(o, page)), 400, "did not come"},
		"a request too big":         {send(l, with(l, big), cmi5.File{SHA2: hash(big), Type: "text/plain", Content: []byte(big)}), 413, "too long"},
		"read back by its activity": {a.xapi(l, "GET", "statements", url.Values{"statementId": {st["id"].(string)}, "attachments": {"true"}}, ""), 403, ""},
		"read by another's":         {a.xapi(o, "GET", "statements", url.Values{"statementId": {st["id"].(string)}, "attachments": {"true"}}, ""), 403, ""},
	} {
		if c.r.status != c.want || !strings.Contains(c.r.body, c.says) || strings.Contains(c.r.body, page) {
			t.Errorf("%s: %d %s", name, c.r.status, c.r.body)
		}
	}
	if a.kept() != k {
		t.Fatal("a refused attachment changed something")
	}

	q := url.Values{"attachments": {"true"}}
	geo, _ := a.reader(admin, "Geo", "geo")
	ctf, _ := a.reader(admin, "CTF", "ctf")
	r := a.read(geo, "GET", "statements", q, "")
	if r.status != 200 || !strings.HasPrefix(r.header.Get("Content-Type"), "multipart/mixed") || r.header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(r.body, page) {
		t.Fatalf("read with attachments: %d %v", r.status, r.header)
	}
	if r := a.read(geo, "GET", "statements", nil, ""); strings.Contains(r.body, page) {
		t.Error("the content came unasked")
	}
	if r := a.read(ctf, "GET", "statements", q, ""); r.status != 200 || strings.Contains(r.body, page) || strings.Contains(r.body, essay.SHA2) {
		t.Errorf("a reader of another Course: %d %s", r.status, r.body)
	}

	// The registration's room: full, it takes no more attachments, but any other statement, and others keep theirs.
	a.useRoom(l.reg, cmi5.Used{Attached: cmi5.MaxAttached - int64(len(page)) + 1})
	if r := send(l, with(l, page), essay); r.status != 413 || !strings.Contains(r.body, "20 MB") {
		t.Errorf("past the registration's room: %d %s", r.status, r.body)
	}
	if r := a.put(l, l.stmt("experienced", l.activity+"/slide/2", false, nil)); r.status != 204 {
		t.Errorf("a statement without one: %d %s", r.status, r.body)
	}
	if r := send(o, with(o, page), essay); r.status != 200 {
		t.Errorf("another registration's: %d %s", r.status, r.body)
	}

	// The same of its statements and documents, kept over its launches; Guildhall's own word of it is stored still.
	a.useRoom(l.reg, cmi5.Used{Statements: cmi5.MaxStatements - 1, Documents: cmi5.MaxDocuments - 1})
	for i, want := range []int{204, 413} {
		if r := a.put(l, l.stmt("experienced", l.activity+"/slide/3", false, nil)); r.status != want {
			t.Errorf("statement %d to a registration with room for one: %d %s", i, r.status, r.body)
		}
		if r := a.xapi(l, "PUT", "activities/state", l.stateQuery(fmt.Sprint("page", i)), "{}"); r.status != want {
			t.Errorf("document %d to a registration with room for one: %d %s", i, r.status, r.body)
		}
	}
	again := a.started(trainee, 0)
	if n := len(a.statementsOf("abandoned")); n != 1 || again.activity != l.activity {
		t.Errorf("%d abandoned, the activity %s and then %s", n, l.activity, again.activity)
	}
	if r := a.xapi(again, "PUT", "activities/state", again.stateQuery("page2"), "{}"); r.status != 413 {
		t.Errorf("a new launch found new room: %d %s", r.status, r.body)
	}
}

// The two ports answer their own credential only: activities on the publisher site's, readers on Guildhall's.
func TestEachPortTakesItsOwnCredential(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	auth, _ := a.reader(admin, "All", "")
	l := a.started(trainee, 0)
	st := l.stmt("initialized", l.activity, true, nil)
	js, _ := json.Marshal(st)
	label := l.base[strings.LastIndex(l.base, "/"):]
	version := []string{"X-Experience-API-Version", "1.0.3"}
	k := a.kept()
	for name, c := range map[string]struct {
		r    dresp
		want int
	}{
		"a reader on its port":                      {a.read(auth, "GET", "statements", nil, ""), 200},
		"a reader's path on the publisher port":     {a.deliver("GET", siteOrigin+"/xapi/statements", "", append(version, "Authorization", auth)...), 404},
		"a reader on a launch's endpoint":           {a.deliver("GET", l.base+"/lrs/statements", "", append(version, "Authorization", auth)...), 403},
		"a reader there with the launch's lease":    {a.deliver("GET", l.base+"/lrs/statements", l.lease, append(version, "Authorization", auth)...), 403},
		"an activity on the readers' endpoint":      {a.read("Basic "+l.token, "POST", "statements", nil, string(js), "Cookie", leaseCookie+"="+l.lease), 401},
		"an activity reading there":                 {a.read("Basic "+l.token, "GET", "statements", nil, ""), 401},
		"a launch's endpoint on the readers' port":  {a.read("Basic "+l.token, "POST", label+"/lrs/statements", nil, string(js), "Cookie", leaseCookie+"="+l.lease), 405},
		"an Admin's login on the readers' endpoint": {a.read("", "GET", "statements", nil, "", "Cookie", admin), 401},
	} {
		if c.r.status != c.want {
			t.Errorf("%s: %d %s", name, c.r.status, c.r.body)
		}
	}
	if a.kept() != k {
		t.Fatal("a refused request changed something")
	}
	if r := a.put(l, st); r.status != 204 {
		t.Errorf("an activity on its port: %d %s", r.status, r.body)
	}
}

// receiver is a small record store: it keeps each statement put by its ID and answers status, or not before release.
type receiver struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	got    []map[string]any
	auth   map[string]bool
	hits   int
	hold   chan struct{}
}

func newReceiver(t *testing.T) *receiver {
	v := &receiver{status: 204, auth: map[string]bool{}}
	v.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v.mu.Lock()
		status, hold := v.status, v.hold
		v.hits++
		v.auth[r.Header.Get("Authorization")] = true
		v.mu.Unlock()
		if hold != nil {
			select {
			case <-hold:
			case <-r.Context().Done():
			}
			return
		}
		var st map[string]any
		if status == 204 && (json.NewDecoder(r.Body).Decode(&st) != nil || r.Method != "PUT" || r.URL.Path != "/xapi/statements" || r.URL.Query().Get("statementId") != st["id"]) {
			status = 400
		}
		if status == 204 {
			v.mu.Lock()
			v.got = append(v.got, st)
			v.mu.Unlock()
		}
		w.Header().Set("Location", "https://"+r.Host+"/elsewhere")
		w.WriteHeader(status)
	}))
	t.Cleanup(v.Close)
	return v
}

func (v *receiver) set(status int, hold chan struct{}) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.status, v.hold = status, hold
}

func (v *receiver) seen() (got []map[string]any, hits int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.got), v.hits
}

// What waits belongs to the address it waited for: a new address gets it only when the Admin says so, and turning the
// copy off drops it.
func TestWhatWaitsGoesToANewAddressOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	gone, next := newReceiver(t), newReceiver(t)
	gone.set(503, nil)
	a.lrsRoots = x509.NewCertPool()
	a.lrsDial = new(net.Dialer).DialContext // a test's server is on this machine
	a.lrsRoots.AddCert(gone.Certificate())  // every httptest server's
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	set := func(v *receiver, enabled, keep bool) {
		t.Helper()
		if r := a.do("POST", "/api/settings/records/copy", map[string]any{"enabled": enabled, "url": v.URL + "/xapi", "key": "guildhall", "secret": "s",
			"keepWaiting": keep}, "Cookie", admin); r.status != 204 {
			t.Fatalf("set: %d %v", r.status, r.body)
		}
	}
	waiting := func() float64 { t.Helper(); return a.copyState(admin)["waiting"].(float64) }
	stored := func() { t.Helper(); a.started(trainee, 0) }

	set(gone, true, false)
	stored()
	if waiting() == 0 {
		t.Fatal("nothing waits while the other LRS is away")
	}
	next.set(503, nil)
	set(next, true, false)
	if n := waiting(); n != 0 {
		t.Fatalf("a new address, not asked to keep: %v wait", n)
	}
	stored()
	n := waiting()
	set(gone, true, true)
	if waiting() != n || n == 0 {
		t.Fatalf("a new address, asked to keep: %v of %v wait", waiting(), n)
	}
	next.set(204, nil)
	set(next, true, true)
	for range 100 {
		if waiting() == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got, _ := next.seen(); float64(len(got)) != n {
		t.Fatalf("%d of %v arrived at the new address", len(got), n)
	}
	next.set(503, nil)
	stored()
	set(next, false, true)
	if n := waiting(); n != 0 {
		t.Fatalf("turned off: %v wait", n)
	}
}

// The copy goes to an address an Admin named, on a private network too, but never to this machine or a cloud's metadata.
func TestTheCopyReachesAPrivateNetworkAndNotThisMachine(t *testing.T) {
	t.Parallel()
	try := func(ip string) int32 {
		t.Helper()
		ln, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		var came atomic.Int32
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				came.Add(1)
				c.Close()
			}
		}()
		a := newApp(t)
		admin := a.adminCookie()
		trainee := a.addPerson("trainee@example.com", false, false)
		a.geoAssigned(admin, "trainee@example.com")
		a.must(204, a.do("POST", "/api/settings/records/copy", map[string]any{"enabled": true, "url": "https://" + ln.Addr().String() + "/xapi", "key": "guildhall", "secret": "s"}, "Cookie", admin))
		a.started(trainee, 0)
		eventually(t, "a try", func() bool { return a.copyState(admin)["problem"] != "" })
		return came.Load()
	}
	if n := try("127.0.0.1"); n != 0 {
		t.Errorf("%d connections to this machine", n)
	}
	all, _ := net.InterfaceAddrs()
	for _, x := range all {
		if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			if try(n.IP.String()) == 0 {
				t.Errorf("no connection to %s", n.IP)
			}
			return
		}
	}
	t.Log("this machine is on no private network")
}

func (a *app) copyState(admin string) map[string]any {
	a.t.Helper()
	return a.do("GET", "/api/settings/records", nil, "Cookie", admin).body["copy"].(map[string]any)
}

// The copy to another LRS is off until an Admin turns it on. On, each statement goes out as it is stored, but for what
// the other store says itself. Its outage, silence, redirect or refusal never holds up or fails a grade, what waits
// outlives a restart, and each statement arrives once. The secret is sealed, never shown or logged, and never goes to
// another address than it was given for.
func TestRecordsAreCopiedToAnotherLRS(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	v := newReceiver(t)
	a.lrsRoots = x509.NewCertPool()
	a.lrsDial = new(net.Dialer).DialContext // a test's server is on this machine
	a.lrsRoots.AddCert(v.Certificate())
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	a.started(trainee, 0)
	a.rounds(recordsCopy)
	if _, hits := v.seen(); hits != 0 || a.copyState(admin)["enabled"] != false {
		t.Fatalf("%d requests while off", hits)
	}
	before := len(a.statements())

	const secret = "s3cret-of-the-other-store"
	set := func(who string, m map[string]any) int {
		t.Helper()
		return a.do("POST", "/api/settings/records/copy", m, "Cookie", who).status
	}
	good := map[string]any{"enabled": true, "url": v.URL + "/xapi/", "key": "guildhall", "secret": secret}
	with := func(k string, x any) map[string]any {
		m := map[string]any{}
		for a, b := range good {
			m[a] = b
		}
		m[k] = x
		return m
	}
	if s := set(trainee, good); s != 403 {
		t.Fatalf("a Trainee set it: %d", s)
	}
	for _, bad := range []map[string]any{with("url", "http://lrs.example.com/xapi"), with("url", "https://u:p@lrs.example.com/xapi"), with("url", "lrs"), with("url", ""),
		with("key", ""), with("key", "a:b"), with("secret", "")} {
		if s := set(admin, bad); s != 400 {
			t.Errorf("%v: %d", bad, s)
		}
	}
	if s := set(admin, good); s != 204 {
		t.Fatalf("set: %d", s)
	}
	if s := set(admin, map[string]any{"enabled": true, "url": "https://elsewhere.example.com/xapi", "key": "guildhall"}); s != 400 {
		t.Fatalf("another address with the secret there: %d", s)
	}
	if s := set(admin, with("secret", "")); s != 204 {
		t.Fatalf("the same address without the secret again: %d", s)
	}

	// arrived waits until the other store has what was stored since the copy was on, each statement once, in order.
	arrived := func() {
		t.Helper()
		var want, ids []string
		for _, s := range a.statements()[before:] {
			want = append(want, s.id)
		}
		for range 100 {
			got, _ := v.seen()
			ids = nil
			for _, st := range got {
				ids = append(ids, st["id"].(string))
				if st["authority"] != nil || st["stored"] != nil || st["actor"] == nil {
					t.Fatalf("sent %v", st)
				}
				// The launch is Guildhall's word and says so there too; what the activity says does not.
				if by := get(st, "context", "extensions", cmi5.By); (by == "lms") != (verbOf(get(st, "verb", "id").(string)) == "launched" || get(st, "object", "definition") != nil) {
					t.Fatalf("made by %v: %v", by, st)
				}
			}
			if slices.Equal(ids, want) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("arrived %v, want %v", ids, want)
	}
	// pass plays the first AU to its end, which must count at once whatever the other store does.
	pass := func(email string) {
		t.Helper()
		who := a.addPerson(email, false, false)
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, email)}}); r.status != 201 {
			t.Fatal(r)
		}
		l, start := a.started(who, 0), time.Now()
		for _, st := range []map[string]any{l.stmt("initialized", l.activity, true, nil),
			l.stmt("completed", l.activity, true, func(st map[string]any) { st["result"] = map[string]any{"completion": true, "duration": "PT1M"} }), l.ended(nil)} {
			if r := a.put(l, st); r.status != 204 {
				t.Fatalf("%v: %d %s", st["verb"], r.status, r.body)
			}
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("the grade took %s", d)
		}
	}
	problem := func(want string) {
		t.Helper()
		for range 100 {
			if p, _ := a.copyState(admin)["problem"].(string); strings.Contains(p, want) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("the copy says %v, not %q", a.copyState(admin), want)
	}
	again := func() { a.sql("UPDATE lrs_copy SET try_at = now()") } // instead of waiting the pause out
	pass("one@example.com")
	arrived()

	v.set(503, nil)
	pass("two@example.com")
	problem("answered 503")
	v.set(302, nil)
	again()
	problem("answered 302")
	_, was := v.seen()
	a.start() // Guildhall restarts while the other store is away
	a.rounds(recordsCopy)
	if _, hits := v.seen(); hits != was {
		t.Errorf("the pause did not outlive the restart: %d requests, then %d", was, hits)
	}
	v.set(204, nil)
	again()
	arrived()
	// The other store has them a moment before Guildhall keeps that it does.
	eventually(t, "nothing waiting and no problem after it came back", func() bool {
		c := a.copyState(admin)
		return c["problem"] == "" && c["waiting"] == 0.0
	})

	hold := make(chan struct{})
	defer close(hold)
	_, was = v.seen()
	v.set(204, hold)
	pass("three@example.com") // while a request hangs
	eventually(t, "the request that hangs", func() bool { _, hits := v.seen(); return hits > was })
	v.set(204, nil) // the next ones are answered: a held one is not kept, so none may hang after the change
	if s := set(admin, with("secret", "")); s != 204 {
		t.Fatalf("a change while a request hangs: %d", s)
	}
	arrived()

	v.set(400, nil)
	pass("four@example.com")
	for range 100 {
		if a.copyState(admin)["waiting"] == 0.0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if c := a.copyState(admin); c["refused"].(float64) < 4 || c["waiting"] != 0.0 {
		t.Errorf("refused statements: %v", c)
	}
	v.set(204, nil)
	if s := set(admin, with("enabled", false)); s != 204 {
		t.Fatal(s)
	}
	_, was = v.seen()
	pass("five@example.com")
	a.rounds(recordsCopy)
	if _, hits := v.seen(); hits != was || a.copyState(admin)["waiting"] != 0.0 {
		t.Error("the copy goes on while off")
	}

	shown, _ := json.Marshal(a.do("GET", "/api/settings/records", nil, "Cookie", admin).body)
	kept := fmt.Sprint(a.dbRows("SELECT * FROM lrs_copy"))
	if leaks(string(shown)+kept+a.logs.String(), secret, basic("guildhall", secret)) != "" || kept == "" {
		t.Error("the secret is shown, kept open or logged")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.auth) != 1 || !v.auth[basic("guildhall", secret)] {
		t.Errorf("sent as %d credentials", len(v.auth))
	}
	if !slices.Contains(a.auditActions(), "records.copy_change") {
		t.Error("the change is not audited")
	}
}

// Consistent-Through is exact: it covers what is committed at once, and never reaches a statement whose write is still
// under way, so a reader that asks again from it misses none, however long that write takes.
func TestConsistentThroughNeverPassesAWriteUnderWay(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	one, _ := a.reader(admin, "One", "geo")
	l := a.started(trainee, 0)

	read := func(q url.Values) (ids []string, through time.Time) {
		t.Helper()
		r := a.read(one, "GET", "statements", q, "")
		through, err := time.Parse(time.RFC3339Nano, r.header.Get("X-Experience-API-Consistent-Through"))
		if err != nil {
			t.Fatalf("%v: %v", q, err)
		}
		if r.status == 200 {
			ids, _ = page(t, r)
		}
		return ids, through
	}
	first := l.stmt("initialized", l.activity, true, nil)
	if r := a.put(l, first); r.status != 204 {
		t.Fatal(r)
	}
	stored := func(id any) time.Time {
		t.Helper()
		var at db.Time
		if err := a.pool.QueryRowContext(t.Context(), "SELECT stored_at FROM cmi5_statements WHERE id = $1", id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at.Time
	}
	time.Sleep(5 * time.Millisecond)                        // so that the answer is of a later moment
	for _, q := range []url.Values{{}, {"limit": {"no"}}} { // a refusal says it too
		if _, through := read(q); through.Before(stored(first["id"])) || through.After(time.Now()) {
			t.Errorf("%v: consistent through %v, the last statement stored at %v", q, through, stored(first["id"]))
		}
	}

	second := l.stmt("experienced", l.activity+"/slide/1", false, nil)
	reached, release := a.holdQuery("commit after AddStatement")
	done := make(chan dresp, 1)
	go func() { done <- a.put(l, second) }()
	<-reached
	time.Sleep(50 * time.Millisecond) // so that now is well past the time it is stored under
	ids, through := read(url.Values{})
	if slices.Contains(ids, second["id"].(string)) {
		t.Fatal("a statement not committed is read")
	}
	release()
	if r := <-done; r.status != 204 {
		t.Fatal(r)
	}
	if at := stored(second["id"]); !through.Before(at) {
		t.Fatalf("consistent through %v, and a statement stored at %v came after", through, at)
	}
	if ids, _ := read(url.Values{"since": {through.Format(time.RFC3339Nano)}}); !slices.Contains(ids, second["id"].(string)) {
		t.Fatalf("a reader that goes on from there misses it: %v", ids)
	}
}
