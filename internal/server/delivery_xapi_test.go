package server_test

import (
	"context"
	"crypto/rand"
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

// launched is a publisher's AU as its page holds it once started: its lease and host, the browser token of its
// fetch, and the launch parameters of its entry.
type launched struct {
	id                   any
	lease, base, token   string
	actor, reg, activity string
	session              string
}

// started launches AU index of geo for the person, opens its handoff and spends its fetch, as the AU's page does.
func (a *app) started(cookie string, index int) launched {
	a.t.Helper()
	return a.startedIn(cookie, index, "Normal")
}

// startedIn is started in mode, through the authenticated launch POST.
func (a *app) startedIn(cookie string, index int, mode string) launched {
	a.t.Helper()
	return a.startedOf(cookie, "geo", index, mode)
}

// startedOf is startedIn for the Course slug.
func (a *app) startedOf(cookie, slug string, index int, mode string) launched {
	a.t.Helper()
	r := a.launchAU(cookie, slug, index, map[string]any{"mode": mode})
	if r.status != 201 {
		a.t.Fatalf("launch AU %d in %s: %d %v", index, mode, r.status, r.body)
	}
	handoff := r.body["url"].(string)
	lease, entry := a.openHandoff(handoff)
	base := baseOf(handoff)
	b := a.fetchAll(base, lease, 1)[0]
	if b["auth-token"] == "" {
		a.t.Fatalf("fetch: %v", b)
	}
	q, _ := url.ParseQuery(strings.SplitN(entry, "?", 2)[1])
	// The learner preferences come first, as cmi5 has an AU read them before any statement (11.0.0.0-3).
	if p := a.xapiAs(base, lease, b["auth-token"], "GET", "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {q.Get("actor")}}, ""); p.status != 404 && p.status != 200 {
		a.t.Fatalf("preferences: %d", p.status)
	}
	ls := a.launches()
	return launched{id: r.body["id"], lease: lease, base: base, token: b["auth-token"], actor: q.Get("actor"), reg: q.Get("registration"),
		activity: q.Get("activityId"), session: ls[len(ls)-1].session}
}

// ended is the stmt of a defined terminated, with the duration cmi5 requires.
func (l launched) ended(change func(st map[string]any)) map[string]any {
	return l.stmt("terminated", l.activity, true, func(st map[string]any) {
		st["result"] = map[string]any{"duration": "PT1M"}
		if change != nil {
			change(st)
		}
	})
}

// account is the name of the launch actor's account.
func (l launched) account() string {
	var actor struct {
		Account struct{ Name string } `json:"account"`
	}
	json.Unmarshal([]byte(l.actor), &actor)
	return actor.Account.Name
}

// xapi asks the launch's xAPI endpoint as its page would: the lease cookie, its token as Basic, its own Origin.
// headers are name, value pairs that replace those; an empty value removes one.
func (a *app) xapi(l launched, method, resource string, query url.Values, body string, headers ...string) dresp {
	a.t.Helper()
	return a.xapiAs(l.base, l.lease, l.token, method, resource, query, body, headers...)
}

func (a *app) xapiAs(base, lease, token, method, resource string, query url.Values, body string, headers ...string) dresp {
	a.t.Helper()
	l := launched{base: base, lease: lease, token: token}
	u := l.base + "/lrs/" + resource
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequest(method, u, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Cookie", leaseCookie+"="+l.lease)
	req.Header.Set("Authorization", "Basic "+l.token)
	req.Header.Set("Origin", siteOrigin)
	req.Header.Set("X-Experience-API-Version", "1.0.3")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i+1] == "" {
			req.Header.Del(headers[i])
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	res, err := a.dclient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return dresp{res.StatusCode, res.Header, string(b)}
}

// stateQuery is the query of the launch's own state document stateId.
func (l launched) stateQuery(stateID string) url.Values {
	return url.Values{"stateId": {stateID}, "activityId": {l.activity}, "agent": {l.actor}, "registration": {l.reg}}
}

const (
	verbIRI     = "http://adlnet.gov/expapi/verbs/"
	cmi5Cat     = "https://w3id.org/xapi/cmi5/context/categories/cmi5"
	moveOnCat   = "https://w3id.org/xapi/cmi5/context/categories/moveon"
	sessionExtn = "https://w3id.org/xapi/cmi5/context/extensions/sessionid"
)

// stmtID is a random statement ID.
func stmtID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// stmt is a statement of the launch with verb on object, in its context template: the publisher's grouping (AU 0 of
// geology) and the session ID. cmi5 adds the cmi5 category. change edits it before it is written.
func (l launched) stmt(verb, object string, cmi5 bool, change func(st map[string]any)) map[string]any {
	var actor map[string]any
	json.Unmarshal([]byte(l.actor), &actor)
	if !strings.Contains(verb, "/") {
		verb = verbIRI + verb
	}
	ca := map[string]any{"grouping": []any{map[string]any{"id": "https://publisher.example/geology/au/how"}}}
	if cmi5 {
		ca["category"] = []any{map[string]any{"id": cmi5Cat}}
		if slices.Contains([]string{verbIRI + "completed", verbIRI + "passed", verbIRI + "failed"}, verb) {
			ca["category"] = []any{map[string]any{"id": cmi5Cat}, map[string]any{"id": moveOnCat}}
		}
	}
	st := map[string]any{
		"id":        stmtID(),
		"actor":     actor,
		"verb":      map[string]any{"id": verb},
		"object":    map[string]any{"id": object},
		"timestamp": "2026-12-18T10:00:00.000Z",
		"context": map[string]any{"registration": l.reg, "contextActivities": ca,
			"extensions": map[string]any{sessionExtn: l.session}},
	}
	if change != nil {
		change(st)
	}
	return st
}

// put sends one statement as cmi5.js does: PUT statements?statementId=<its id>.
func (a *app) put(l launched, st map[string]any) dresp {
	a.t.Helper()
	b, _ := json.Marshal(st)
	return a.xapi(l, "PUT", "statements", url.Values{"statementId": {fmt.Sprint(st["id"])}}, string(b))
}

// A publisher's AU talks to Guildhall through its own path only, from start to end: LaunchData, the learner preferences the
// person keeps, initialized, a slide, a question, a bookmark written and read back with its ETag, and terminated. Each
// statement is kept as the page sent it.
func TestAPublisherAUTalksToGuildhallThroughItsLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.started(trainee, 0)

	ld := a.xapi(l, "GET", "activities/state", l.stateQuery("LMS.LaunchData"), "")
	var data map[string]any
	if ld.status != 200 || json.Unmarshal([]byte(ld.body), &data) != nil || data["launchMode"] != "Normal" || ld.header.Get("ETag") == "" {
		t.Fatalf("LaunchData: %d %v %q", ld.status, ld.header, ld.body)
	}
	siteHeaders(t, "LaunchData", ld)
	if ld.header.Get("X-Experience-API-Version") != "1.0.3" {
		t.Fatalf("no xAPI version header: %v", ld.header)
	}
	const prefs = `{"languagePreference":"en-US,fr","audioPreference":"off"}`
	a.sql("UPDATE actors SET preferences = $2 WHERE name = $1", l.account(), prefs)
	if p := a.xapi(l, "GET", "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {l.actor}}, ""); p.status != 200 || p.body != prefs {
		t.Fatalf("preferences: %d %q", p.status, p.body)
	}
	steps := []map[string]any{
		l.stmt("initialized", l.activity, true, nil),
		l.stmt("experienced", l.activity+"/slide/rocks", false, nil),
		l.stmt("answered", l.activity+"/test/t1/question/q1", false, func(st map[string]any) {
			st["result"] = map[string]any{"success": true, "response": "igneous"}
		}),
	}
	for _, st := range steps {
		if r := a.put(l, st); r.status != 204 {
			t.Fatalf("%v: %d %q", st["verb"], r.status, r.body)
		}
	}
	// A bookmark, written, then read back with its ETag; a write against a stale ETag is refused.
	if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":3}`, "If-None-Match", "*"); r.status != 204 {
		t.Fatalf("bookmark: %d %q", r.status, r.body)
	}
	bm := a.xapi(l, "GET", "activities/state", l.stateQuery("bookmark"), "")
	if bm.status != 200 || bm.body != `{"page":3}` || bm.header.Get("ETag") == "" {
		t.Fatalf("bookmark read: %d %v %q", bm.status, bm.header, bm.body)
	}
	if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":4}`, "If-Match", `"stale"`); r.status != 412 {
		t.Fatalf("a stale ETag: %d %q", r.status, r.body)
	}
	if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":4}`, "If-Match", bm.header.Get("ETag")); r.status != 204 {
		t.Fatalf("the current ETag: %d %q", r.status, r.body)
	}
	// A create that must not overwrite (If-None-Match: *) conflicts with the bookmark there, which stays as it was.
	if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":9}`, "If-None-Match", "*"); r.status != 412 {
		t.Fatalf("If-None-Match over a bookmark: %d %q", r.status, r.body)
	}
	if r := a.xapi(l, "GET", "activities/state", l.stateQuery("bookmark"), ""); r.status != 200 || r.body != `{"page":4}` {
		t.Fatalf("the bookmark after a refused create: %d %q", r.status, r.body)
	}
	if r := a.put(l, l.ended(nil)); r.status != 204 {
		t.Fatalf("terminated: %d %q", r.status, r.body)
	}
	got := slices.DeleteFunc(a.statements(), func(s said) bool { return s.lms })
	if len(got) != 4 {
		t.Fatalf("kept %v", a.verbs())
	}
	for i, st := range steps {
		for k, v := range st {
			if !jsonEqual(got[i].body[k], v) {
				t.Fatalf("statement %d: %s is kept as %v", i, k, got[i].body[k])
			}
		}
	}
	// The browser's token and the lease never reach the log.
	if leak := leaks(a.logs.String(), l.token, l.lease); leak != "" {
		t.Fatal("the log holds a token")
	}
}

// Nothing but the launch's own AU traffic is taken. With the lease, the token and the origin of a started,
// initialized launch, each of these is refused and changes nothing: another credential or origin, a read the AU
// does not need, another person's or AU's state, LaunchData written, another agent's preferences, a statement of
// another actor, registration, session or grouping, a verb only the LMS sends, a defined statement about anything but
// exactly the AU, an allowed statement about another unit of the Course, a category the cmi5 rules forbid, and
// malformed JSON. The geology slide, question and video statements of its own pass.
func TestOnlyTheLaunchsOwnAUTrafficIsTaken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com", "other@example.com")
	o := a.started(other, 0)
	l := a.started(trainee, 0)
	if r := a.xapi(l, "GET", "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {l.actor}}, ""); r.status != 404 {
		t.Fatalf("preferences: %d", r.status)
	}
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized: %d %q", r.status, r.body)
	}
	lms := strings.TrimSuffix(l.activity, "/au/0")
	quiz := lms + "/au/1"
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	edit := func(verb, object string, cmi5 bool, change func(map[string]any)) string {
		return js(l.stmt(verb, object, cmi5, change))
	}
	putQ := func(body string) url.Values {
		var st map[string]any
		json.Unmarshal([]byte(body), &st)
		return url.Values{"statementId": {fmt.Sprint(st["id"])}}
	}
	stateOf := func(change func(url.Values)) url.Values {
		q := l.stateQuery("bookmark")
		change(q)
		return q
	}
	type req struct {
		method, resource string
		query            url.Values
		body             string
		headers          []string
		status           int
	}
	put := func(body string) req { return req{"PUT", "statements", putQ(body), body, nil, 403} }
	ctx := func(f func(ctx map[string]any)) func(map[string]any) {
		return func(st map[string]any) { f(st["context"].(map[string]any)) }
	}
	// A statement that passes but for one key written twice, with the same value: only the duplicate refuses it.
	okStmt := edit("experienced", l.activity+"/slide/dup", false, nil)
	var okID map[string]any
	json.Unmarshal([]byte(okStmt), &okID)
	dupKey := `{"id":"` + fmt.Sprint(okID["id"]) + `",` + okStmt[1:]
	cases := map[string]req{
		// The credential and the origin.
		"no token":             {"GET", "activities/state", l.stateQuery("bookmark"), "", []string{"Authorization", ""}, 403},
		"another's token":      {"GET", "activities/state", l.stateQuery("bookmark"), "", []string{"Authorization", "Basic " + o.token}, 403},
		"a forged token":       {"GET", "activities/state", l.stateQuery("bookmark"), "", []string{"Authorization", "Basic x" + l.token}, 403},
		"no lease":             {"GET", "activities/state", l.stateQuery("bookmark"), "", []string{"Cookie", ""}, 403},
		"another's lease":      {"GET", "activities/state", l.stateQuery("bookmark"), "", []string{"Cookie", leaseCookie + "=" + o.lease}, 403},
		"another origin":       {"PUT", "activities/state", l.stateQuery("bookmark"), "{}", []string{"Origin", appURL}, 403},
		"a write, no origin":   {"PUT", "activities/state", l.stateQuery("bookmark"), "{}", []string{"Origin", ""}, 403},
		"a read, other origin": {"GET", "activities/state", l.stateQuery("bookmark"), "", []string{"Origin", appURL}, 403},
		// Reads and operations an AU does not need.
		"statements read":       {"GET", "statements", url.Values{"registration": {l.reg}}, "", nil, 403},
		"a statement by its ID": {"GET", "statements", url.Values{"statementId": {stmtID()}}, "", nil, 403},
		"voided statements":     {"GET", "statements", url.Values{"voidedStatementId": {stmtID()}}, "", nil, 403},
		"agents":                {"GET", "agents", url.Values{"agent": {l.actor}}, "", nil, 403},
		"activities":            {"GET", "activities", url.Values{"activityId": {l.activity}}, "", nil, 403},
		"activity profile":      {"GET", "activities/profile", url.Values{"activityId": {l.activity}, "profileId": {"x"}}, "", nil, 403},
		"about":                 {"GET", "about", nil, "", nil, 403},
		"a preflight":           {"OPTIONS", "statements", nil, "", nil, 403},
		"alternate syntax":      {"POST", "statements", url.Values{"method": {"GET"}}, "", nil, 403},
		"every state deleted":   {"DELETE", "activities/state", stateOf(func(q url.Values) { q.Del("stateId") }), "", nil, 403},
		"state since":           {"GET", "activities/state", stateOf(func(q url.Values) { q.Set("since", "2026-01-01T00:00:00Z") }), "", nil, 403},
		// State and preferences of anyone or anything else.
		"another AU's state":    {"GET", "activities/state", stateOf(func(q url.Values) { q.Set("activityId", quiz) }), "", nil, 403},
		"another agent's state": {"GET", "activities/state", stateOf(func(q url.Values) { q.Set("agent", o.actor) }), "", nil, 403},
		"an mbox's state":       {"GET", "activities/state", stateOf(func(q url.Values) { q.Set("agent", `{"mbox":"mailto:trainee@example.com"}`) }), "", nil, 403},
		"another registration":  {"GET", "activities/state", stateOf(func(q url.Values) { q.Set("registration", o.reg) }), "", nil, 403},
		"no registration":       {"GET", "activities/state", stateOf(func(q url.Values) { q.Del("registration") }), "", nil, 403},
		"LaunchData written":    {"PUT", "activities/state", l.stateQuery("LMS.LaunchData"), "{}", nil, 403},
		"LaunchData deleted":    {"DELETE", "activities/state", l.stateQuery("LMS.LaunchData"), "", nil, 403},
		"Guildhall's own state": {"PUT", "activities/state", l.stateQuery("https://guildhall.invalid/cmi5/state/au"), `{"cards":{"x":{}}}`, nil, 403},
		"another's preferences": {"GET", "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {o.actor}}, "", nil, 403},
		"preferences written":   {"PUT", "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {l.actor}}, `{"languagePreference":"en","audioPreference":"on"}`, nil, 403},
		"another profile":       {"GET", "agents/profile", url.Values{"profileId": {"notes"}, "agent": {l.actor}}, "", nil, 403},
		"every state":           {"GET", "activities/state", stateOf(func(q url.Values) { q.Del("stateId") }), "", nil, 200}, // its own documents' IDs
		"a repeated query key":  {"GET", "activities/state", url.Values{"stateId": {"bookmark", "other"}, "activityId": {l.activity}, "agent": {l.actor}, "registration": {l.reg}}, "", nil, 400},
		// Statements of someone or something else.
		"another actor":                  put(edit("experienced", l.activity+"/slide/1", false, func(st map[string]any) { st["actor"] = json.RawMessage(o.actor) })),
		"an mbox actor":                  put(edit("experienced", l.activity+"/slide/1", false, func(st map[string]any) { st["actor"] = map[string]any{"mbox": "mailto:trainee@example.com"} })),
		"another registration statement": put(edit("experienced", l.activity+"/slide/1", false, ctx(func(c map[string]any) { c["registration"] = o.reg }))),
		"another session":                put(edit("experienced", l.activity+"/slide/1", false, ctx(func(c map[string]any) { c["extensions"] = map[string]any{sessionExtn: o.session} }))),
		"no grouping":                    put(edit("experienced", l.activity+"/slide/1", false, ctx(func(c map[string]any) { delete(c["contextActivities"].(map[string]any), "grouping") }))),
		"another AU's grouping": put(edit("experienced", l.activity+"/slide/1", false, ctx(func(c map[string]any) {
			c["contextActivities"].(map[string]any)["grouping"] = []any{map[string]any{"id": "https://publisher.example/geology/au/quiz"}}
		}))),
		"another AU in context": put(edit("experienced", l.activity+"/slide/1", false, ctx(func(c map[string]any) {
			c["contextActivities"].(map[string]any)["parent"] = []any{map[string]any{"id": quiz}}
		}))),
		"an authority": put(edit("experienced", l.activity+"/slide/1", false, func(st map[string]any) { st["authority"] = map[string]any{"mbox": "mailto:x@example.com"} })),
		"no attachment there": {"POST", "statements", nil, edit("experienced", l.activity+"/slide/1", false, func(st map[string]any) {
			st["attachments"] = []any{map[string]any{"usageType": "https://example.com/u", "display": map[string]any{"en": "f"}, "contentType": "text/plain", "length": 1, "sha2": strings.Repeat("a", 64)}}
		}), nil, 400},
		"a sub-statement": put(edit("experienced", l.activity+"/slide/1", false, func(st map[string]any) { st["object"] = map[string]any{"objectType": "SubStatement", "id": l.activity} })),
		// Reserved verbs.
		"voided":            put(edit("voided", l.activity, false, nil)),
		"launched":          put(edit("launched", l.activity, true, nil)),
		"satisfied":         put(edit("https://w3id.org/xapi/adl/verbs/satisfied", l.activity, false, nil)),
		"waived":            put(edit("https://w3id.org/xapi/adl/verbs/waived", l.activity, true, nil)),
		"abandoned":         put(edit("https://w3id.org/xapi/adl/verbs/abandoned", l.activity, true, nil)),
		"cmi5, not defined": put(edit("experienced", l.activity, true, nil)),
		// Defined statements about anything but exactly the AU.
		"passed, trailing slash":  put(edit("completed", l.activity+"/", true, nil)),
		"passed, other case":      put(edit("completed", strings.ToUpper(l.activity), true, nil)),
		"completed, definition":   put(edit("completed", l.activity, true, func(st map[string]any) { st["object"].(map[string]any)["definition"] = map[string]any{"type": "x"} })),
		"completed, another AU":   put(edit("completed", quiz, true, nil)),
		"completed, publisher ID": put(edit("completed", "https://publisher.example/geology/au/how", true, nil)),
		"initialized again":       put(edit("initialized", l.activity, true, nil)),
		// Allowed statements about other units of the Course; categories cmi5 forbids.
		"another AU":                put(edit("experienced", quiz, false, nil)),
		"under another AU":          put(edit("answered", quiz+"/test/t1/question/q1", false, nil)),
		"another AU's publisher ID": put(edit("experienced", "https://publisher.example/geology/au/quiz", false, nil)),
		"under its publisher ID":    put(edit("experienced", "https://publisher.example/geology/au/quiz/slide/1", false, nil)),
		"its own publisher ID":      put(edit("experienced", "https://publisher.example/geology/au/how", false, nil)),
		"a block":                   put(edit("experienced", "https://publisher.example/geology/block/intro", false, nil)),
		"a block's LMS ID":          put(edit("experienced", lms+"/block/0", false, nil)),
		"the course":                put(edit("experienced", "https://publisher.example/geology", false, nil)),
		"the course's LMS ID":       put(edit("experienced", lms, false, nil)),
		"moveOn without cmi5": put(edit("experienced", l.activity+"/slide/1", false, ctx(func(c map[string]any) {
			c["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": moveOnCat}}
		}))),
		"moveOn on terminated": put(js(l.ended(ctx(func(c map[string]any) {
			c["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": cmi5Cat}, map[string]any{"id": moveOnCat}}
		})))),
		"passed without cmi5": put(edit("passed", l.activity, false, func(st map[string]any) { st["result"] = map[string]any{"success": true} })),
		// Bodies and queries read one way only.
		"a duplicate key":     {"PUT", "statements", putQ(dupKey), dupKey, nil, 400},
		"trailing data":       {"POST", "statements", nil, edit("experienced", l.activity+"/slide/1", false, nil) + " {}", nil, 400},
		"not JSON":            {"POST", "statements", nil, "id=1", nil, 400},
		"another statementId": {"PUT", "statements", url.Values{"statementId": {stmtID()}}, edit("experienced", l.activity+"/slide/1", false, nil), nil, 403},
		"multipart":           {"POST", "statements", nil, edit("experienced", l.activity+"/slide/1", false, nil), []string{"Content-Type", "multipart/mixed; boundary=x"}, 400},
		"too big":             {"PUT", "activities/state", l.stateQuery("bookmark"), strings.Repeat("x", 1<<20+1), nil, 413},
	}
	k := a.kept()
	for name, c := range cases {
		r := a.xapi(l, c.method, c.resource, c.query, c.body, c.headers...)
		if r.status != c.status {
			t.Errorf("%s: %d %q", name, r.status, r.body)
		}
		if a.kept() != k {
			t.Fatalf("%s changed something", name)
		}
	}
	// What the AU may say about its own things passes.
	allowed := []string{
		okStmt,
		edit("experienced", l.activity+"/slide/rocks", false, nil),
		edit("answered", l.activity+"/test/t1/question/q1", false, func(st map[string]any) {
			st["object"] = map[string]any{"objectType": "Activity", "id": l.activity + "/test/t1/question/q1",
				"definition": map[string]any{"type": "http://adlnet.gov/expapi/activities/cmi.interaction", "interactionType": "choice"}}
			st["result"] = map[string]any{"success": true, "completion": true, "response": "a[,]b"}
		}),
		// The video profile's initialized and completed, without the cmi5 category, on the video's own ID.
		edit("initialized", "https://example.com/vid/id1924", false, ctx(func(c map[string]any) {
			c["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": "https://w3id.org/xapi/video"}}
		})),
		edit("completed", "https://example.com/vid/id1924", false, func(st map[string]any) {
			st["context"].(map[string]any)["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": "https://w3id.org/xapi/video"}}
			st["result"] = map[string]any{"completion": true, "duration": "PT30S"}
		}),
		edit("experienced", l.activity, false, nil),
		edit("completed", l.activity, true, func(st map[string]any) {
			st["object"] = map[string]any{"objectType": "Activity", "id": l.activity}
			st["result"] = map[string]any{"completion": true, "duration": "PT1M"}
			st["context"].(map[string]any)["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": cmi5Cat}, map[string]any{"id": moveOnCat}}
		}),
	}
	for i, body := range allowed {
		if r := a.xapi(l, "PUT", "statements", putQ(body), body); r.status != 204 {
			t.Fatalf("allowed %d: %d %q", i, r.status, r.body)
		}
		if got := a.verbs(); len(got) != i+2 {
			t.Fatalf("allowed %d was not kept: %v", i, got)
		}
	}
	// A list by POST passes too, in order.
	list := "[" + edit("experienced", l.activity+"/slide/a", false, nil) + "," + edit("experienced", l.activity+"/slide/b", false, nil) + "]"
	if r := a.xapi(l, "POST", "statements", nil, list); r.status != 200 {
		t.Fatalf("a list: %d %q", r.status, r.body)
	}
	if got := a.verbs(); len(got) != len(allowed)+3 {
		t.Fatalf("the list was not kept: %v", got)
	}
	if !strings.Contains(a.logs.String(), "publisher xAPI refused") {
		t.Fatal("refusals are not logged")
	}
	if leak := leaks(a.logs.String(), l.token, l.lease, o.token); leak != "" {
		t.Fatal("the log holds a token")
	}
}

// Nothing of a session is taken after it ends: once terminated is recorded, a statement, a state write
// and the fetch are refused; a relaunch ends the earlier launch for its page too. Before initialized only initialized
// passes. A relaunch reads back the bookmark its registration kept.
func TestLateTrafficOfASessionIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.started(trainee, 0)
	a.xapi(l, "GET", "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {l.actor}}, "")
	k := a.kept()
	for name, st := range map[string]map[string]any{
		"a slide before initialized":    l.stmt("experienced", l.activity+"/slide/1", false, nil),
		"completed before initialized":  l.stmt("completed", l.activity, true, nil),
		"terminated before initialized": l.stmt("terminated", l.activity, true, nil),
	} {
		if r := a.put(l, st); r.status != 403 {
			t.Fatalf("%s: %d", name, r.status)
		}
	}
	if a.kept() != k {
		t.Fatal("a statement before initialized changed something")
	}
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized: %d", r.status)
	}
	if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":7}`, "If-None-Match", "*"); r.status != 204 {
		t.Fatalf("bookmark: %d", r.status)
	}
	// A list holding terminated and anything after it is refused whole.
	list, _ := json.Marshal([]any{l.ended(nil), l.stmt("experienced", l.activity+"/slide/2", false, nil)})
	if r := a.xapi(l, "POST", "statements", nil, string(list)); r.status != 403 {
		t.Fatalf("a statement after terminated in one list: %d", r.status)
	}
	// A defined terminated without the duration cmi5 requires is refused here and ends nothing; terminated
	// about something of the AU's own, without the cmi5 category, is an interaction like any other.
	k = a.kept()
	if r := a.put(l, l.stmt("terminated", l.activity, true, nil)); r.status != 403 || a.kept() != k {
		t.Fatalf("terminated without a duration: %d", r.status)
	}
	if r := a.put(l, l.stmt("terminated", l.activity+"/video/1", false, nil)); r.status != 204 {
		t.Fatalf("an interaction terminated: %d %q", r.status, r.body)
	}
	if r := a.xapi(l, "GET", "activities/state", l.stateQuery("bookmark"), ""); r.status != 200 || r.body != `{"page":7}` {
		t.Fatalf("the session after an interaction terminated: %d %q", r.status, r.body)
	}
	if st := a.launchState(trainee, l.id); st.body["state"] != "active" {
		t.Fatalf("the launch before terminated: %v", st.body)
	}
	if r := a.put(l, l.ended(nil)); r.status != 204 {
		t.Fatalf("terminated: %d", r.status)
	}
	if st := a.launchState(trainee, l.id); st.status != 200 || st.body["state"] != "ended" {
		t.Fatalf("the launch after terminated: %d %v", st.status, st.body)
	}
	k = a.kept()
	for name, r := range map[string]dresp{
		"a statement":   a.put(l, l.stmt("experienced", l.activity+"/slide/3", false, nil)),
		"a state write": a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":8}`),
		"a state read":  a.xapi(l, "GET", "activities/state", l.stateQuery("bookmark"), ""),
		"the page":      a.deliver("GET", l.base+"/content/wrap.html", l.lease),
		"the fetch":     a.deliver("POST", l.base+"/fetch", l.lease, "Origin", siteOrigin),
	} {
		if r.status != 403 {
			t.Fatalf("%s after terminated: %d %q", name, r.status, r.body)
		}
	}
	if a.kept() != k {
		t.Fatal("late traffic changed something")
	}
	// A relaunch in the same registration reads back the bookmark; the earlier launch's page is refused.
	l2 := a.started(trainee, 0)
	if r := a.xapi(l2, "GET", "activities/state", l2.stateQuery("bookmark"), ""); r.status != 200 || r.body != `{"page":7}` {
		t.Fatalf("the bookmark after a relaunch: %d %q", r.status, r.body)
	}
	l3 := a.started(trainee, 0)
	k = a.kept()
	if r := a.xapi(l2, "GET", "activities/state", l2.stateQuery("bookmark"), ""); r.status != 403 {
		t.Fatalf("a relaunched page: %d", r.status)
	}
	if a.kept() != k || l3.reg != l2.reg {
		t.Fatal("the relaunched page changed something")
	}
}

// 70 KiB of launch parameters, as a package's cmi5.xml may give its AU, reach the AU in its LaunchData unchanged.
func TestLongLaunchParametersReachTheAU(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	params := "start=" + strings.Repeat("0123456789abcdef", 70<<10/16) + `|C:\course`
	xml := strings.Replace(geologyXML, "mode=framed</url>", "mode=framed</url>\n      <launchParameters>"+params+"</launchParameters>", 1)
	a.writeCourse("geo", map[string]string{"cmi5.zip": zipOf(t, map[string]string{"cmi5.xml": xml, "lesson one/index.html": "<p>1</p>", "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>"})})
	if r := a.approveCourse(admin, a.submitFolder(admin, "geo")); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	l := a.started(trainee, 0)
	ld := a.xapi(l, "GET", "activities/state", l.stateQuery("LMS.LaunchData"), "")
	var data map[string]any
	if ld.status != 200 || json.Unmarshal([]byte(ld.body), &data) != nil || data["launchParameters"] != params {
		t.Fatalf("LaunchData: %d, %d bytes", ld.status, len(ld.body))
	}
}

// A question the AU reports as answered correctly, or a video it reports completed, meets nothing: the quiz's moveOn
// is Passed (mastery 0.8), and it is passed only on its defined passed, the positive control. Neither
// changes what Guildhall grades: no Attempt, no XP, no record written for the person.
func TestAnInteractionReportingSuccessChangesNoGrade(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	v1 := a.geoAssigned(admin, "trainee@example.com")
	type view struct {
		attempts, status, units any
		xp                      float64
		records                 int
	}
	read := func() view {
		me := a.trainees(admin, v1)["trainee@example.com"]
		if me == nil {
			t.Fatal("the Trainee is not on the Trainees tab")
		}
		return view{attempts: me["attempts"], status: me["status"], units: me["unitsPassed"], xp: a.xp(trainee), records: a.examRecords()}
	}
	l := a.started(trainee, 1) // the quiz
	// What Guildhall keeps of the quiz in the registration.
	passed := func() (ok bool) {
		var progress db.JSON
		if err := a.pool.QueryRowContext(context.Background(), "SELECT progress FROM registrations WHERE code = $1", l.reg).Scan(&progress); err != nil {
			t.Fatal(err)
		}
		ok, _ = get(decoded(progress), "aus", "1", "passed").(bool)
		return ok
	}
	before := read()
	a.xapi(l, "GET", "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {l.actor}}, "")
	grouping := func(st map[string]any) {
		st["context"].(map[string]any)["contextActivities"].(map[string]any)["grouping"] = []any{map[string]any{"id": "https://publisher.example/geology/au/quiz"}}
	}
	for _, st := range []map[string]any{
		l.stmt("initialized", l.activity, true, grouping),
		nil,
		l.stmt("answered", l.activity+"/test/t1/question/q1", false, func(st map[string]any) {
			grouping(st)
			st["result"] = map[string]any{"success": true, "completion": true, "score": map[string]any{"scaled": 1, "raw": 10, "min": 0, "max": 10}}
		}),
		l.stmt("completed", "https://example.com/vid/id1924", false, func(st map[string]any) {
			grouping(st)
			st["context"].(map[string]any)["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": "https://w3id.org/xapi/video"}}
			st["result"] = map[string]any{"completion": true, "success": true, "duration": "PT30S"}
		}),
	} {
		if st == nil { // after initialized
			if passed() {
				t.Fatal("the quiz is passed before anything")
			}
			continue
		}
		if r := a.put(l, st); r.status != 204 {
			t.Fatalf("%v: %d %q", st["verb"], r.status, r.body)
		}
	}
	if passed() {
		t.Fatal("an interaction passed the quiz")
	}
	if after := read(); after != before {
		t.Fatalf("an interaction changed a grade:\nbefore %+v\nafter  %+v", before, after)
	}
	// The positive control: the quiz's own defined passed, at its mastery, passes it.
	if r := a.put(l, l.stmt("passed", l.activity, true, func(st map[string]any) {
		grouping(st)
		c := st["context"].(map[string]any)
		c["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": cmi5Cat}, map[string]any{"id": moveOnCat}}
		c["extensions"].(map[string]any)["https://w3id.org/xapi/cmi5/context/extensions/masteryscore"] = 0.8
		st["result"] = map[string]any{"success": true, "score": map[string]any{"scaled": 0.9}, "duration": "PT2M"}
	})); r.status != 204 {
		t.Fatalf("passed: %d %q", r.status, r.body)
	}
	if !passed() {
		t.Fatal("the defined passed did not pass the quiz")
	}
}

// The publisher site and Guildhall's app each answer with a policy of their own. The site's lets a package run its
// scripts but connect, load, frame and submit only on the publisher site, and be framed by nothing else; it opens no
// socket. The app's runs only its own scripts, connects only to itself, is never framed and sends no referrer off
// its origin; its API answers are not cached unless a route says so, and file downloads keep their sandbox.
func TestTheAppAndThePublisherSiteEachKeepTheirPolicy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	v1 := a.geoAssigned(admin, "trainee@example.com")
	lease, entry, origin := a.handedOver(trainee, 0)
	page := a.deliver("GET", entry, lease)
	csp := page.header.Get("Content-Security-Policy")
	for _, d := range []string{"default-src 'self'", "connect-src 'self'", "frame-ancestors 'self'", "object-src 'none'", "base-uri 'self'", "form-action 'self'"} {
		if !strings.Contains(csp, d) {
			t.Fatalf("the site's CSP lacks %s: %q", d, csp)
		}
	}
	if page.header.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("the site's framing: %v", page.header)
	}
	k := a.kept()
	for _, p := range []string{"/content/wrap.html", "/lrs/statements", "/fetch"} {
		if r := a.deliver("GET", origin+p, lease, "Upgrade", "websocket", "Connection", "Upgrade"); r.status != 403 {
			t.Fatalf("a socket on %s: %d", p, r.status)
		}
	}
	if a.kept() != k {
		t.Fatal("a socket request changed something")
	}

	for _, path := range []string{"/", "/learn", "/api/me", "/api/setup", "/api/nope"} {
		h := a.do("GET", path, nil, "Cookie", trainee).header
		csp := h.Get("Content-Security-Policy")
		for _, d := range []string{"default-src 'self'", "script-src 'self'", "connect-src 'self'", "frame-ancestors 'none'", "object-src 'none'", "base-uri 'none'"} {
			if !strings.Contains(csp, d) {
				t.Fatalf("%s: the app's CSP lacks %s: %q", path, d, csp)
			}
		}
		if script, _, _ := strings.Cut(strings.SplitN(csp, "script-src", 2)[1], ";"); strings.Contains(script, "unsafe") {
			t.Fatalf("%s: the app's CSP lets scripts run inline: %q", path, csp)
		}
		for k, v := range map[string]string{"X-Frame-Options": "DENY", "Referrer-Policy": "same-origin", "X-Content-Type-Options": "nosniff",
			"Cross-Origin-Resource-Policy": "same-origin"} {
			if h.Get(k) != v {
				t.Fatalf("%s: %s is %q", path, k, h.Get(k))
			}
		}
		if strings.HasPrefix(path, "/api/") && h.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: Cache-Control %q", path, h.Get("Cache-Control"))
		}
	}
	// A route that sets its own keeps it: a stored file is cached for good and sandboxed.
	files := a.do("GET", fmt.Sprintf("/api/courses/%d/files", v1), nil, "Cookie", admin)
	if files.status != 200 {
		t.Fatalf("files: %d %v", files.status, files.body)
	}
	h := a.do("GET", fmt.Sprintf("/api/courses/%d/package/effective", v1), nil, "Cookie", admin).header
	if h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("a package download: %v", h)
	}
}

// heldXAPI starts an xAPI request of the launch as xapi does, sending its body up to first only, and returns what
// sends the rest and reads the answer: a request whose body is slow to come.
func (a *app) heldXAPI(l launched, method, resource string, query url.Values, first, rest string) func() dresp {
	a.t.Helper()
	pr, pw := io.Pipe()
	req, err := http.NewRequest(method, l.base+"/lrs/"+resource+"?"+query.Encode(), pr)
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Cookie", leaseCookie+"="+l.lease)
	req.Header.Set("Authorization", "Basic "+l.token)
	req.Header.Set("Origin", siteOrigin)
	req.Header.Set("X-Experience-API-Version", "1.0.3")
	req.Header.Set("Content-Type", "application/json")
	done := make(chan dresp, 1)
	go func() {
		res, err := a.dclient.Do(req)
		if err != nil {
			done <- dresp{status: -1, body: err.Error()}
			return
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		done <- dresp{res.StatusCode, res.Header, string(b)}
	}()
	io.WriteString(pw, first)
	time.Sleep(300 * time.Millisecond) // the headers are in, the handler waits on the body: it asks the database nothing before, so nothing tells
	return func() dresp {
		io.WriteString(pw, rest)
		pw.Close()
		return <-done
	}
}

// geoAssignment is the ID of the Assignment of geo.
func (a *app) geoAssignment(admin string) any {
	a.t.Helper()
	for id, x := range a.assignments(admin) {
		if x["slug"] == "geo" {
			return id
		}
	}
	a.t.Fatal("no Assignment of geo")
	return nil
}

// examRecords is how many Exam results Guildhall holds.
func (a *app) examRecords() (n int) {
	a.t.Helper()
	if err := a.pool.QueryRowContext(context.Background(), "SELECT count(*) FROM exam_records").Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// A request is judged once its whole body came, by the access, delivery and launch as they are then: a bookmark
// write that was still arriving when the last Assignment went, or when the session's terminated was taken, is
// refused. A fresh launch with access reads the bookmark as it was.
func TestARequestIsJudgedOnceItsBodyCame(t *testing.T) {
	t.Parallel()
	for _, meanwhile := range []string{"Assignment removed", "terminated"} {
		t.Run(meanwhile, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.geoAssigned(admin, "trainee@example.com")
			l := a.started(trainee, 0)
			if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
				t.Fatalf("initialized: %d", r.status)
			}
			if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":1}`, "If-None-Match", "*"); r.status != 204 {
				t.Fatalf("bookmark: %d", r.status)
			}
			held := a.heldXAPI(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":`, `2}`)
			switch meanwhile {
			case "Assignment removed":
				if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", a.geoAssignment(admin)), nil, "Cookie", admin); r.status != 204 {
					t.Fatalf("remove: %d %v", r.status, r.body)
				}
			case "terminated":
				if r := a.put(l, l.ended(nil)); r.status != 204 {
					t.Fatalf("terminated: %d", r.status)
				}
			}
			k := a.kept()
			if r := held(); r.status != 403 {
				t.Fatalf("the held write: %d %q", r.status, r.body)
			}
			if meanwhile == "terminated" && a.kept() != k {
				t.Fatal("the held write changed something")
			}
			if meanwhile == "Assignment removed" {
				if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "trainee@example.com")}}); r.status != 201 {
					t.Fatalf("assign again: %d %v", r.status, r.body)
				}
			}
			l2 := a.started(trainee, 0)
			if r := a.xapi(l2, "GET", "activities/state", l2.stateQuery("bookmark"), ""); r.status != 200 || r.body != `{"page":1}` {
				t.Fatalf("the bookmark on a fresh launch: %d %q", r.status, r.body)
			}
		})
	}
}

// A Review revisits the registration read-only: it reads the bookmark a Normal launch saved, and initializes and
// terminates as cmi5 lets it, but no state or profile write of it is taken. The next Normal launch reads
// the bookmark with the same bytes and ETag.
func TestAReviewLeavesTheSavedWorkAsItWas(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.started(trainee, 0)
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized: %d", r.status)
	}
	if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":3}`, "If-None-Match", "*"); r.status != 204 {
		t.Fatalf("bookmark: %d", r.status)
	}
	saved := a.xapi(l, "GET", "activities/state", l.stateQuery("bookmark"), "")
	if saved.status != 200 || saved.header.Get("ETag") == "" {
		t.Fatalf("the saved bookmark: %d %v", saved.status, saved.header)
	}
	rv := a.startedIn(trainee, 0, "Review")
	if ld := a.xapi(rv, "GET", "activities/state", rv.stateQuery("LMS.LaunchData"), ""); !strings.Contains(ld.body, `"launchMode":"Review"`) {
		t.Fatalf("the Review's LaunchData: %d %q", ld.status, ld.body)
	}
	if r := a.put(rv, rv.stmt("initialized", rv.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized in Review: %d %q", r.status, r.body)
	}
	if r := a.xapi(rv, "GET", "activities/state", rv.stateQuery("bookmark"), ""); r.status != 200 || r.body != saved.body {
		t.Fatalf("the bookmark in Review: %d %q", r.status, r.body)
	}
	k := a.kept()
	prefs := url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {rv.actor}}
	for _, w := range []struct {
		method, resource string
		query            url.Values
		body             string
	}{
		{"PUT", "activities/state", rv.stateQuery("bookmark"), `{"page":1}`},
		{"POST", "activities/state", rv.stateQuery("bookmark"), `{"page":1}`},
		{"DELETE", "activities/state", rv.stateQuery("bookmark"), ""},
		{"PUT", "agents/profile", prefs, `{"languagePreference":"en"}`},
		{"POST", "agents/profile", prefs, `{"languagePreference":"en"}`},
		{"DELETE", "agents/profile", prefs, ""},
	} {
		if r := a.xapi(rv, w.method, w.resource, w.query, w.body); r.status != 403 {
			t.Fatalf("%s %s in Review: %d", w.method, w.resource, r.status)
		}
	}
	if a.kept() != k {
		t.Fatal("a write in Review changed something")
	}
	if r := a.put(rv, rv.ended(nil)); r.status != 204 {
		t.Fatalf("terminated in Review: %d %q", r.status, r.body)
	}
	l2 := a.started(trainee, 0)
	if r := a.xapi(l2, "GET", "activities/state", l2.stateQuery("bookmark"), ""); r.status != 200 || r.body != saved.body || r.header.Get("ETag") != saved.header.Get("ETag") {
		t.Fatalf("the bookmark after the Review: %d %q %q", r.status, r.body, r.header.Get("ETag"))
	}
}

// Every version of the Course is foreign to a launch but its own AU: once moved to v2, v1's AU activity ID, as
// the object of an interaction or in its context, and anything else in Guildhall's namespace of course IDs, are
// refused. v2's own slide, question and the independent video still pass.
func TestAnEarlierVersionsAUIsForeign(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	v1 := a.started(trainee, 0)
	z := zipOf(t, map[string]string{"cmi5.xml": geologyXML, "lesson one/index.html": "<p>new</p>", "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(2)"})
	a.writeCourse("geo", map[string]string{"cmi5.zip": z})
	v2 := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	a.moved(admin, v2, 0, true)
	l := a.started(trainee, 0)
	if l.activity == v1.activity {
		t.Fatal("v2 kept v1's activity ID")
	}
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized: %d", r.status)
	}
	space := v1.activity[:strings.LastIndex(strings.TrimSuffix(v1.activity, "/au/0"), "/")+1]
	inContext := func(id string) func(map[string]any) {
		return func(st map[string]any) {
			st["context"].(map[string]any)["contextActivities"].(map[string]any)["parent"] = []any{map[string]any{"id": id}}
		}
	}
	k := a.kept()
	for name, st := range map[string]map[string]any{
		"v1's AU":                l.stmt("experienced", v1.activity, false, nil),
		"under v1's AU":          l.stmt("answered", v1.activity+"/test/t1/question/q1", false, nil),
		"v1's AU in context":     l.stmt("experienced", l.activity+"/slide/1", false, inContext(v1.activity)),
		"v1's course":            l.stmt("experienced", strings.TrimSuffix(v1.activity, "/au/0"), false, nil),
		"v1's block":             l.stmt("experienced", strings.TrimSuffix(v1.activity, "/au/0")+"/block/0", false, nil),
		"another course":         l.stmt("experienced", space+"ffffffff-0000-4000-8000-000000000000/au/0", false, nil),
		"a player ID in context": l.stmt("experienced", l.activity+"/slide/1", false, inContext(space+"ffffffff-0000-4000-8000-000000000000")),
	} {
		if r := a.put(l, st); r.status != 403 {
			t.Fatalf("%s: %d %q", name, r.status, r.body)
		}
	}
	if a.kept() != k {
		t.Fatal("a foreign unit changed something")
	}
	for _, st := range []map[string]any{
		l.stmt("experienced", l.activity+"/slide/rocks", false, nil),
		l.stmt("answered", l.activity+"/test/t1/question/q1", false, nil),
		l.stmt("experienced", l.activity+"/slide/2", false, inContext(l.activity)),
		l.stmt("completed", "https://example.com/vid/id1924", false, func(st map[string]any) {
			st["context"].(map[string]any)["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": "https://w3id.org/xapi/video"}}
		}),
	} {
		if r := a.put(l, st); r.status != 204 {
			t.Fatalf("%v %v: %d %q", st["verb"], st["object"], r.status, r.body)
		}
	}
}

// A refusal names its route and rule only: a marker in an unknown resource, a query key or a statement's property,
// on a live delivery or a closed one, reaches neither the log, the audit nor the answer.
func TestARefusalHoldsNothingOfTheRequest(t *testing.T) {
	t.Parallel()
	const marker = "zq7marker"
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.started(trainee, 0)
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized: %d", r.status)
	}
	q := l.stateQuery("bookmark")
	q.Set(marker+"key", "x")
	var bodies []string
	for _, r := range []dresp{
		a.xapi(l, "GET", marker+"-resource/"+marker, nil, ""),
		a.xapi(l, "GET", "activities/state", q, ""),
		a.put(l, l.stmt("experienced", l.activity+"/slide/1", false, func(st map[string]any) { st[marker+"prop"] = true })),
	} {
		if r.status != 403 {
			t.Fatalf("a live refusal: %d", r.status)
		}
		bodies = append(bodies, r.body)
	}
	if r := a.put(l, l.ended(nil)); r.status != 204 {
		t.Fatalf("terminated: %d", r.status)
	}
	for _, r := range []dresp{
		a.xapi(l, "GET", marker+"-closed/"+marker, nil, ""),
		a.deliver("GET", l.base+"/content/"+marker, l.lease),
	} {
		if r.status != 403 && r.status != 404 {
			t.Fatalf("a closed refusal: %d", r.status)
		}
		bodies = append(bodies, r.body)
	}
	audit, _ := json.Marshal(a.auditEvents(admin, nil))
	if !strings.Contains(string(audit), "course.delivery_refused") || !strings.Contains(a.logs.String(), "publisher xAPI refused") {
		t.Fatal("the refusals were not recorded")
	}
	for where, s := range map[string]string{"log": a.logs.String(), "audit": string(audit), "answers": strings.Join(bodies, "\n")} {
		if strings.Contains(s, marker) {
			t.Fatalf("the %s holds what the request sent", where)
		}
	}
}
