package cmi5

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The raw checks: what the ADL suite does not look at, read off the stored statements.

func pt(f float64) *float64 { return &f }

// play is a new registration of a Course of three AUs in two blocks and one outside, played as an AU's page would.
type play struct {
	*Registration
	t   *testing.T
	mem *Memory
}

func newPlay(t *testing.T, aus ...AU) *play {
	t.Helper()
	if aus == nil {
		aus = []AU{{Publisher: "https://p.example/one", MoveOn: CompletedAndPassed, Mastery: pt(0.8), Blocks: []string{"https://p.example/b"}},
			{Publisher: "https://p.example/two", MoveOn: Completed, Blocks: []string{"https://p.example/b", "https://p.example/b/in"}},
			{Publisher: "https://p.example/three", MoveOn: Passed, Parameters: "a=1", Entitlement: "key"}}
	}
	m := &Memory{}
	return &play{&Registration{Code: UUID(), Actor: Agent("https://guildhall.invalid/people", UUID()), Course: New("k", "https://p.example/course", aus), Records: m}, t, m}
}

func (p *play) launch(au int, mode string) *Session {
	p.t.Helper()
	s, err := p.Launch(context.Background(), au, mode, "https://h.example/content/index.html", "https://guildhall.example/courses/c")
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

// open launches au and reads what an AU must before its first statement.
func (p *play) open(au int, mode string) *Session {
	p.t.Helper()
	s := p.launch(au, mode)
	if a, err := p.get(s, "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {p.agent()}}); err != nil || a.Status != 404 || len(a.Body) != 0 {
		p.t.Fatalf("preferences: %v %v", a, err)
	}
	p.report(s, VerbInitialized, nil)
	return s
}

func (p *play) agent() string { b, _ := json.Marshal(p.Actor); return string(b) }

func (p *play) get(s *Session, resource string, q url.Values) (Answer, error) {
	return p.do(s, "GET", resource, q, nil, nil)
}

func (p *play) do(s *Session, method, resource string, q url.Values, body []byte, h map[string]string) (Answer, error) {
	req := Request{Method: method, Resource: resource, RawQuery: q.Encode(), Body: body,
		Header: http.Header{"X-Experience-Api-Version": {"1.0.3"}, "Content-Type": {"application/json"}}}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	return p.Serve(context.Background(), s, req)
}

func (p *play) report(s *Session, verb string, result map[string]any) {
	p.t.Helper()
	if err := p.Report(context.Background(), s, verb, result); err != nil {
		p.t.Fatalf("%s: %v", verb, err)
	}
}

func (p *play) refused(rule string, err error) {
	p.t.Helper()
	if r := (*Refusal)(nil); !errors.As(err, &r) || !strings.HasPrefix(r.Rule, rule+" ") {
		p.t.Errorf("got %v, want a refusal by %s", err, rule)
	}
}

// said is every stored statement of verb, decoded; all of them for "".
func (p *play) said(verb string) []map[string]any {
	var out []map[string]any
	for _, s := range p.mem.Statements {
		if verb == "" || s.Verb == verb {
			var m map[string]any
			json.Unmarshal(s.Body, &m)
			out = append(out, m)
		}
	}
	return out
}

func (p *play) verbs() string {
	var out []string
	for _, s := range p.mem.Statements {
		out = append(out, verbName(s.Verb))
	}
	return strings.Join(out, " ")
}

func at(v any, path ...string) any {
	for _, k := range path {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	return v
}

func ids(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, x := range l {
		out = append(out, at(x, "id").(string))
	}
	return out
}

func (p *play) statement(s *Session, verb string, change func(st map[string]any)) map[string]any {
	c := p.Template(s)
	c["registration"] = p.Code
	c["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": Category}}
	st := map[string]any{"id": UUID(), "timestamp": stamp(now()), "actor": p.Actor, "verb": map[string]any{"id": verb},
		"object": map[string]any{"id": p.Course.AUs[s.AU].ID}, "context": c, "result": map[string]any{"duration": "PT1S"}}
	if verb == VerbInitialized {
		delete(st, "result")
	}
	if verb == VerbCompleted || verb == VerbPassed || verb == VerbFailed {
		c["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": Category}, map[string]any{"id": MoveOnCategory}}
		if verb == VerbCompleted {
			st["result"].(map[string]any)["completion"] = true
		} else {
			st["result"].(map[string]any)["success"] = verb == VerbPassed
		}
	}
	if change != nil {
		change(st)
	}
	return st
}

// Every statement the LMS writes about an AU names the LMS's activity as its object and the publisher's ID in
// grouping, with this actor, registration and authority and a session of UUID form; satisfied is on blocks and the
// course, innermost first, with the launching session's ID.
func TestLMSStatements(t *testing.T) {
	p, ctx := newPlay(t), context.Background()
	first := p.open(0, "")
	second := p.open(1, "")
	p.report(second, VerbCompleted, map[string]any{"completion": true})
	if err := p.Waive(ctx, 0, "seen in class"); err != nil {
		t.Fatal(err)
	}
	third := p.open(2, "")
	p.report(third, VerbPassed, map[string]any{"success": true})
	if got, want := p.verbs(), "launched initialized abandoned launched initialized completed satisfied waived satisfied abandoned launched initialized passed satisfied"; got != want {
		t.Fatalf("the statements are\n%s\nwant\n%s", got, want)
	}
	for i, s := range p.mem.Statements {
		st := p.said("")[i]
		if at(st, "context", "registration") != p.Code || !reflect.DeepEqual(st["actor"], any(plain(p.Actor))) || at(st, "authority", "account", "name") != map[bool]string{true: "lms", false: "au"}[s.LMS] {
			t.Errorf("%s: another registration, actor or authority: %s", s.Verb, s.Body)
		}
		if sid, _ := at(st, "context", "extensions", SessionID).(string); !uuidRE.MatchString(sid) || sid != s.Session {
			t.Errorf("%s: session %q", s.Verb, sid)
		}
		if s.LMS && s.AU >= 0 {
			a := p.Course.AUs[s.AU]
			if at(st, "object", "id") != a.ID || !slices.Equal(ids(at(st, "context", "contextActivities", "grouping")), []string{a.Publisher}) {
				t.Errorf("%s of AU %d: object or grouping: %s", s.Verb, s.AU, s.Body)
			}
		}
		if s.LMS && !slices.Contains(ids(at(st, "context", "contextActivities", "category")), Category) {
			t.Errorf("%s: no cmi5 category", s.Verb)
		}
	}
	sat := p.said(VerbSatisfied)
	for i, want := range []struct{ object, kind, publisher, session string }{
		{p.Course.ID + "/block/1", "block", "https://p.example/b/in", second.ID},
		{p.Course.ID + "/block/0", "block", "https://p.example/b", ""},
		{p.Course.ID, "course", "https://p.example/course", third.ID},
	} {
		if at(sat[i], "object", "id") != want.object || at(sat[i], "object", "definition", "type") != cmi5is+"activitytype/"+want.kind ||
			!slices.Equal(ids(at(sat[i], "context", "contextActivities", "grouping")), []string{want.publisher}) ||
			want.session != "" && at(sat[i], "context", "extensions", SessionID) != want.session {
			t.Errorf("satisfied %d: %v", i, sat[i])
		}
	}
	w := p.said(VerbWaived)[0]
	sid := at(w, "context", "extensions", SessionID)
	if sid == first.ID || sid == second.ID || at(w, "result", "extensions", Reason) != "seen in class" || at(w, "result", "success") != true ||
		at(w, "result", "completion") != true || !slices.Contains(ids(at(w, "context", "contextActivities", "category")), MoveOnCategory) {
		t.Errorf("the waiver: %v", w)
	}
	if a := p.said(VerbAbandoned)[0]; at(a, "context", "extensions", SessionID) != first.ID || at(a, "result", "duration") == nil {
		t.Errorf("the abandoned: %v", a)
	}
	if !p.Satisfied {
		t.Error("the Course is not satisfied")
	}
}

// One waiver and one abandoned, however often they are asked for, and a waiver never without a reason.
func TestOneWaiverOneAbandoned(t *testing.T) {
	p, ctx := newPlay(t), context.Background()
	if err := p.Waive(ctx, 0, ""); err == nil {
		t.Error("a waiver without a reason was made")
	}
	p.open(0, "")
	for range 3 {
		if err := p.Waive(ctx, 0, "why"); err != nil {
			t.Fatal(err)
		}
		if err := p.Abandon(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.said(VerbWaived)) != 1 || len(p.said(VerbAbandoned)) != 1 {
		t.Errorf("the statements are %s", p.verbs())
	}
}

// A launch of any AU ends the registration's open session, whose late statement and reads are 403.
func TestOneLiveSession(t *testing.T) {
	p := newPlay(t)
	first := p.open(0, "")
	second := p.open(2, "")
	p.refused("8.1.2.0-2", p.Report(context.Background(), first, VerbCompleted, map[string]any{"completion": true}))
	_, err := p.get(first, "activities/state", nil)
	p.refused("8.1.2.0-2", err)
	if p.Live != second {
		t.Error("the later launch is not the live session")
	}
	p.report(second, VerbTerminated, nil)
	if p.Live != nil {
		t.Error("a terminated session is still live")
	}
	p.refused("8.1.2.0-2", p.Record(context.Background(), second, p.statement(second, VerbPassed, nil)))
}

// The fetch gives one token once.
func TestFetchOnce(t *testing.T) {
	p := newPlay(t)
	s := p.launch(0, "")
	if s.Holds("") || s.Holds("x") {
		t.Error("a session whose token was not fetched holds one")
	}
	tok, ok := p.Fetch(s)
	if !ok || !s.Holds(tok) || s.Holds(tok+"x") {
		t.Fatal("the fetch gave no token of the session")
	}
	if again, ok := p.Fetch(s); ok || again != "" {
		t.Error("a second fetch gave a token")
	}
	p.launch(0, "")
	if _, ok := p.Fetch(s); ok {
		t.Error("an abandoned session's fetch gave a token")
	}
}

// Nothing is stored before the preferences were read: 404 with no body counts as read, a refused read does not.
func TestPreferencesFirst(t *testing.T) {
	p, ctx := newPlay(t), context.Background()
	s := p.launch(0, "")
	p.refused("11.0.0.0-3", p.Record(ctx, s, p.statement(s, VerbInitialized, nil)))
	_, err := p.get(s, "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}})
	if p.refused("11.0.0.0-1", err); err.(*Refusal).Status != 400 {
		t.Errorf("preferences with no agent: %v, want 400", err)
	}
	_, err = p.get(s, "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {`{"account":{"homePage":"x","name":"y"}}`}})
	p.refused("8.1.3.0-3", err)
	p.refused("11.0.0.0-3", p.Record(ctx, s, p.statement(s, VerbInitialized, nil)))
	q := url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {p.agent()}}
	for _, m := range []string{"PUT", "POST", "DELETE"} {
		_, err := p.do(s, m, "agents/profile", q, []byte(`{"languagePreference":"de","audioPreference":"on"}`), nil)
		p.refused("11.0.0.0-5", err)
	}
	p.Preferences = []byte(`{"languagePreference":"de","audioPreference":"off"}`)
	if a, err := p.get(s, "agents/profile", q); err != nil || a.Status != 200 || string(a.Body) != string(p.Preferences) {
		t.Errorf("the preferences: %v %v", a, err)
	}
	if err := p.Record(ctx, s, p.statement(s, VerbInitialized, nil)); err != nil {
		t.Error(err)
	}
}

// LaunchData is read only and holds the session's template, mode and rules, a masteryScore of 0 included.
func TestLaunchData(t *testing.T) {
	p := newPlay(t, AU{Publisher: "https://p.example/zero", MoveOn: Passed, Mastery: pt(0), Parameters: "p", Entitlement: "e"})
	s := p.open(0, Normal)
	q := url.Values{"stateId": {"LMS.LaunchData"}, "activityId": {p.Course.AUs[0].ID}, "agent": {p.agent()}, "registration": {p.Code}}
	a, err := p.get(s, "activities/state", q)
	var d map[string]any
	if err != nil || a.Status != 200 || json.Unmarshal(a.Body, &d) != nil {
		t.Fatal(a, err)
	}
	if d["launchMode"] != Normal || d["moveOn"] != Passed || d["masteryScore"] != 0.0 || d["launchParameters"] != "p" || at(d, "entitlementKey", "courseStructure") != "e" ||
		d["returnURL"] != "https://guildhall.example/courses/c" || at(d, "contextTemplate", "extensions", SessionID) != s.ID {
		t.Errorf("LaunchData is %s", a.Body)
	}
	for _, m := range []string{"PUT", "POST", "DELETE"} {
		_, err := p.do(s, m, "activities/state", q, []byte("{}"), nil)
		p.refused("10.2.1.0-5", err)
	}
	if at(p.said(VerbLaunched)[0], "context", "extensions", MasteryScore) != 0.0 {
		t.Error("the launched statement leaves out a masteryScore of 0")
	}
	p.refused("9.3.6.0-1", p.Report(context.Background(), s, VerbFailed, map[string]any{"success": false, "score": map[string]any{"scaled": 0}}))
}

// An AU reads and writes its own documents only, with ETags; a Review writes none.
func TestState(t *testing.T) {
	p := newPlay(t)
	s := p.open(0, "")
	q := func(k, v string) url.Values {
		x := url.Values{"stateId": {"bookmark"}, "activityId": {p.Course.AUs[0].ID}, "agent": {p.agent()}, "registration": {p.Code}}
		if k != "" {
			x.Set(k, v)
		}
		return x
	}
	status := func(want int, method string, body string, h map[string]string) Answer {
		t.Helper()
		a, err := p.do(s, method, "activities/state", q("", ""), []byte(body), h)
		if err != nil || a.Status != want {
			t.Fatalf("%s: %d %v, want %d", method, a.Status, err, want)
		}
		return a
	}
	status(404, "GET", "", nil)
	status(204, "PUT", `{"a":1}`, map[string]string{"If-None-Match": "*"})
	status(412, "PUT", `{"a":2}`, map[string]string{"If-None-Match": "*"})
	status(412, "PUT", `{"a":2}`, map[string]string{"If-Match": `"other"`})
	tag := status(200, "GET", "", nil).Header.Get("ETag")
	status(204, "POST", `{"b":2}`, map[string]string{"If-Match": tag})
	if a := status(200, "GET", "", nil); string(a.Body) != `{"a":1,"b":2}` || a.Header.Get("ETag") == tag {
		t.Errorf("a posted document reads %s", a.Body)
	}
	for k, v := range map[string]string{"activityId": p.Course.AUs[1].ID, "agent": `{"account":{"homePage":"x","name":"y"}}`, "registration": UUID()} {
		if _, err := p.do(s, "GET", "activities/state", q(k, v), nil, nil); err == nil {
			t.Errorf("state under another %s was read", k)
		}
	}
	list := q("", "")
	list.Del("stateId")
	if a, err := p.get(s, "activities/state", list); err != nil || string(a.Body) != `["LMS.LaunchData","bookmark"]` {
		t.Errorf("the documents: %s %v", a.Body, err)
	}
	s = p.open(0, Review)
	status(200, "GET", "", nil)
	if _, err := p.do(s, "PUT", "activities/state", q("", ""), []byte("{}"), nil); err == nil {
		t.Error("a Review wrote state")
	}
	s = p.open(0, "")
	status(204, "DELETE", "", nil)
	status(404, "GET", "", nil)
}

// What cmi5 forbids an AU to say, each refused with nothing stored.
func TestRefusedStatements(t *testing.T) {
	p, ctx := newPlay(t), context.Background()
	s := p.launch(0, "")
	s.Preferences = true
	score := func(v float64) func(map[string]any) {
		return func(st map[string]any) {
			st["result"].(map[string]any)["score"] = map[string]any{"scaled": v}
			at(st, "context", "extensions").(map[string]any)[MasteryScore] = 0.8
		}
	}
	p.refused("9.3.0.0-4", p.Record(ctx, s, p.statement(s, VerbCompleted, nil)))
	p.report(s, VerbInitialized, nil)
	n := len(p.mem.Statements)
	for _, c := range []struct {
		rule, verb string
		change     func(map[string]any)
	}{
		{"9.3.0.0-2", VerbInitialized, nil},
		{"9.6.3.2-2", VerbPassed, func(st map[string]any) { st["result"].(map[string]any)["score"] = map[string]any{"scaled": 0.9} }},
		{"9.6.3.2-2", VerbFailed, func(st map[string]any) { st["result"].(map[string]any)["score"] = map[string]any{"scaled": 0.1} }},
		{"9.3.4.0-2", VerbPassed, score(0.7)},
		{"9.3.6.0-1", VerbFailed, score(0.8)},
		{"9.5.1.0-2", VerbCompleted, score(1)},
		{"9.5.4.1-1", VerbTerminated, func(st map[string]any) { delete(st, "result") }},
		{"9.5.4.1-1", VerbCompleted, func(st map[string]any) { st["result"] = map[string]any{"completion": true} }},
		{"9.5.3.0-1", VerbCompleted, func(st map[string]any) { delete(st["result"].(map[string]any), "completion") }},
		{"9.5.2.0-1", VerbPassed, func(st map[string]any) { st["result"].(map[string]any)["success"] = false }},
		{"9.6.2.2-1", VerbPassed, func(st map[string]any) {
			at(st, "context", "contextActivities").(map[string]any)["category"] = []any{map[string]any{"id": Category}}
		}},
		{"10.2.1.0-6", VerbCompleted, func(st map[string]any) { delete(at(st, "context", "contextActivities").(map[string]any), "grouping") }},
		{"9.6.3.1-4", VerbCompleted, func(st map[string]any) { at(st, "context", "extensions").(map[string]any)[SessionID] = UUID() }},
		{"9.6.1.0-1", VerbCompleted, func(st map[string]any) { st["context"].(map[string]any)["registration"] = UUID() }},
		{"9.7.0.0-2", VerbCompleted, func(st map[string]any) { st["timestamp"] = "2026-01-01T10:00:00+02:00" }},
		{"9.1.0.0-1", VerbCompleted, func(st map[string]any) { delete(st, "id") }},
		{"8.1.3.0-3", VerbCompleted, func(st map[string]any) { st["actor"] = Agent("x", "y") }},
		{"8.1.5.0-6", VerbCompleted, func(st map[string]any) { st["object"] = map[string]any{"id": p.Course.AUs[1].ID} }},
		{"9.3.0.0-1", "http://adlnet.gov/expapi/verbs/experienced", nil},
	} {
		p.refused(c.rule, p.Record(ctx, s, p.statement(s, c.verb, c.change)))
	}
	for _, v := range []string{VerbLaunched, VerbAbandoned, VerbWaived, VerbSatisfied, adl + "voided"} {
		if p.Record(ctx, s, p.statement(s, v, nil)) == nil {
			t.Errorf("an AU said %s", v)
		}
	}
	// A list is all or nothing.
	p.refused("9.3.0.0-2", p.Record(ctx, s, p.statement(s, VerbCompleted, nil), p.statement(s, VerbCompleted, nil)))
	if len(p.mem.Statements) != n || p.AUs[0].Completed || s.Completed {
		t.Fatal("a refused statement left something behind")
	}
	p.report(s, VerbCompleted, map[string]any{"completion": true})
	p.refused("9.3.0.0-2", p.Record(ctx, s, p.statement(s, VerbCompleted, nil)))
	p.report(s, VerbPassed, map[string]any{"success": true, "score": map[string]any{"scaled": 0.9}})
	p.refused("9.3.0.0-3", p.Record(ctx, s, p.statement(s, VerbFailed, nil)))
	s = p.open(0, Normal)
	p.refused("9.3.0.0-6", p.Record(ctx, s, p.statement(s, VerbCompleted, nil)))
	p.refused("9.3.0.0-7", p.Record(ctx, s, p.statement(s, VerbPassed, nil)))
	p.refused("9.3.0.0-8", p.Record(ctx, s, p.statement(s, VerbFailed, nil)))
	for _, mode := range []string{Review, Browse} {
		s = p.open(1, mode)
		p.refused("10.2.2.0-3", p.Record(ctx, s, p.statement(s, VerbCompleted, nil)))
		p.report(s, VerbTerminated, nil)
	}
}

// The same statement again changes nothing and is answered as stored; another one under its ID is 409; a PUT is 204 and
// an empty list 200.
func TestStatementTwice(t *testing.T) {
	p := newPlay(t)
	s := p.open(1, "")
	st := p.statement(s, VerbCompleted, nil)
	b, _ := json.Marshal(st)
	for range 2 {
		if a, err := p.do(s, "PUT", "statements", url.Values{"statementId": {st["id"].(string)}}, b, nil); err != nil || a.Status != 204 {
			t.Fatal(a, err)
		}
		if a, err := p.do(s, "POST", "statements", nil, b, nil); err != nil || a.Status != 200 || string(a.Body) != `["`+st["id"].(string)+`"]` {
			t.Fatal(a, err)
		}
	}
	if n := len(p.said(VerbCompleted)); n != 1 {
		t.Errorf("%d completed statements", n)
	}
	st["result"].(map[string]any)["duration"] = "PT2S"
	if err, ok := p.Record(context.Background(), s, st).(*Refusal); !ok || err.Status != 409 {
		t.Errorf("another statement under a stored ID: %v", err)
	}
	if a, err := p.do(s, "POST", "statements", nil, []byte("[]"), nil); err != nil || a.Status != 200 || string(a.Body) != "[]" {
		t.Error(a, err)
	}
}

// moveOn: each rule by what the AU said, and Review once the learner is done.
func TestMoveOn(t *testing.T) {
	for rule, want := range map[string]string{Completed: "TFT", Passed: "FTT", CompletedAndPassed: "FFT", CompletedOrPassed: "TTT", NotApplicable: "TTT"} {
		for i, verbs := range [][]string{{VerbCompleted}, {VerbPassed}, {VerbCompleted, VerbPassed}} {
			p := newPlay(t, AU{Publisher: "https://p.example/x", MoveOn: rule})
			s := p.open(0, "")
			for _, v := range verbs {
				p.report(s, v, map[bool]map[string]any{true: {"completion": true}, false: {"success": true}}[v == VerbCompleted])
			}
			if p.Satisfied != (want[i] == 'T') || len(p.said(VerbSatisfied)) != map[bool]int{true: 1}[p.Satisfied] {
				t.Errorf("%s after %v: satisfied %v, %s", rule, verbs, p.Satisfied, p.verbs())
			}
			if rule == NotApplicable && !strings.HasPrefix(p.verbs(), "satisfied launched") {
				t.Errorf("NotApplicable: %s", p.verbs())
			}
			if m := p.launch(0, "").Mode; (m == Review) != (p.Satisfied && rule != NotApplicable) {
				t.Errorf("%s: the next launch is %s", rule, m)
			}
		}
	}
	// A waiver before any launch still satisfies what asks nothing.
	p := newPlay(t, AU{Publisher: "https://p.example/x", MoveOn: Passed}, AU{Publisher: "https://p.example/y", MoveOn: NotApplicable})
	if err := p.Waive(context.Background(), 0, "why"); err != nil || !p.Satisfied {
		t.Error(err, p.Satisfied)
	}
}

// An AU may say what it likes of its own slides, and nothing of another unit of the Course.
func TestAllowedStatements(t *testing.T) {
	p, ctx := newPlay(t), context.Background()
	p.Course.Foreign = map[string]bool{"https://old.example/au": true}
	s := p.open(0, "")
	about := func(id string) error {
		return p.Record(ctx, s, p.statement(s, adl+"experienced", func(st map[string]any) {
			st["object"] = map[string]any{"id": id}
			delete(at(st, "context", "contextActivities").(map[string]any), "category")
		}))
	}
	for _, id := range []string{"https://p.example/one/slide/1", "https://elsewhere.example/video", p.Course.AUs[0].ID + "/q1"} {
		if err := about(id); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
	for _, id := range []string{"https://p.example/two", "https://p.example/two/slide", "https://p.example/course", "https://p.example/b",
		p.Course.ID, p.Course.AUs[1].ID, Space + "another/au/0", "https://old.example/au"} {
		if about(id) == nil {
			t.Errorf("a statement about %s was stored", id)
		}
	}
}

// An AU may name nothing of Guildhall's but itself and its learner, however the address is written and wherever it stands:
// no look-alike of a graded result, a signature or a person is ever stored. Guildhall's own statements are marked, also for
// a record store that sets an authority of its own.
func TestAnAUClaimsNothingOfGuildhalls(t *testing.T) {
	p, ctx := newPlay(t), context.Background()
	s := p.open(0, "")
	p.mem.Statements = p.mem.Statements[:2]
	try := func(change func(st, c, ca map[string]any)) error {
		return p.Record(ctx, s, p.statement(s, VerbScored, func(st map[string]any) {
			c := st["context"].(map[string]any)
			ca := c["contextActivities"].(map[string]any)
			delete(ca, "category")
			st["object"] = map[string]any{"id": p.Course.AUs[0].ID + "/q1"}
			change(st, c, ca)
		}))
	}
	in := func(id string) any { return []any{map[string]any{"id": id}} }
	const unit = "https://guildhall.invalid/range-unit/course/one"
	person := func(name string) map[string]any { return Agent("https://guildhall.invalid/people", name) }
	for name, change := range map[string]func(st, c, ca map[string]any){
		"a graded unit": func(st, c, ca map[string]any) { st["object"] = map[string]any{"id": unit} },
		"a category":    func(st, c, ca map[string]any) { ca["category"] = in("https://guildhall.invalid/xapi/assessment") },
		"a parent":      func(st, c, ca map[string]any) { ca["parent"] = in(unit) },
		"evidence":      func(st, c, ca map[string]any) { ca["other"] = in("https://guildhall.invalid/evidence/1") },
		"a grouping":    func(st, c, ca map[string]any) { ca["grouping"] = append(ca["grouping"].([]any), in(unit).([]any)...) },
		"a verb":        func(st, c, ca map[string]any) { st["verb"] = map[string]any{"id": "https://guildhall.invalid/graded"} },
		"a type": func(st, c, ca map[string]any) {
			st["object"].(map[string]any)["definition"] = map[string]any{"type": unit}
		},
		"the mark":             func(st, c, ca map[string]any) { c["extensions"].(map[string]any)[By] = "lms" },
		"a result's extension": func(st, c, ca map[string]any) { st["result"] = map[string]any{"extensions": map[string]any{unit: 1}} },
		"a signer":             func(st, c, ca map[string]any) { c["instructor"] = person("else") },
		"a signer by mail":     func(st, c, ca map[string]any) { c["instructor"] = map[string]any{"mbox": "mailto:x@guildhall.invalid"} },
		"a team member": func(st, c, ca map[string]any) {
			c["team"] = map[string]any{"objectType": "Group", "member": []any{person("else")}}
		},
		"another AU by dots": func(st, c, ca map[string]any) { st["object"] = map[string]any{"id": p.Course.AUs[0].ID + "/../1"} },
		"another AU by code dots": func(st, c, ca map[string]any) {
			st["object"] = map[string]any{"id": p.Course.AUs[0].ID + "/x/%2e%2E/../1"}
		},
	} {
		if err := try(change); err == nil {
			t.Errorf("%s was stored", name)
		}
	}
	for _, id := range []string{"http://guildhall.invalid/evidence/1", "HTTPS://GUILDHALL.Invalid/evidence/1", "https://guildhall.invalid:443/evidence/1", "https://x:y@guildhall.invalid/evidence/1",
		"https://guildhall%2einvalid/evidence/1", "https://%67uildhall.invalid./evidence/1", "https:guildhall.invalid/evidence/1", "https:\\\\guildhall.invalid\\evidence", "https://guildhall.invalid?evidence=1", "https://guildhall.invalid"} {
		if err := try(func(st, c, ca map[string]any) { ca["other"] = in(id) }); err == nil {
			t.Errorf("%s was stored", id)
		}
	}
	if len(p.mem.Statements) != 2 {
		t.Fatalf("stored: %s", p.verbs())
	}
	for name, change := range map[string]func(st, c, ca map[string]any){
		"its own": func(st, c, ca map[string]any) { ca["parent"] = in(p.Course.AUs[0].ID) },
		"its learner, what they typed and another host": func(st, c, ca map[string]any) {
			c["team"] = map[string]any{"objectType": "Group", "member": []any{p.Actor}}
			st["result"] = map[string]any{"response": unit, "extensions": map[string]any{"https://p.example/from": map[string]any{"id": unit}}}
			ca["other"] = in("https://p.example/guildhall.invalid/?at=https://guildhall.invalid/")
		},
	} {
		if err := try(change); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	p.report(s, VerbPassed, map[string]any{"success": true})
	if err := p.Abandon(ctx); err != nil {
		t.Fatal(err)
	}
	made := map[string]any{"launched": "lms", "initialized": "au", "scored": nil, "passed": "au", "abandoned": "lms"}
	for _, st := range p.said("") {
		if v := verbName(at(st, "verb", "id").(string)); at(st, "context", "extensions", By) != made[v] {
			t.Errorf("%s is marked %v", v, at(st, "context", "extensions", By))
		}
	}
}

// A registration full of what its activities stored takes nothing more of them, by count or by bytes, alone or in one
// list, but for what makes room. What Guildhall says itself, a grade, a waiver, abandoned and satisfied, is stored still.
func TestAFullRegistrationTakesGuildhallsWordOnly(t *testing.T) {
	ctx := context.Background()
	p := newPlay(t)
	s := p.open(0, "")
	doc := func(method, id, body string) error {
		_, err := p.do(s, method, "activities/state", url.Values{"stateId": {id}, "activityId": {p.Course.AUs[0].ID}, "agent": {p.agent()}, "registration": {p.Code}}, []byte(body), nil)
		return err
	}
	slide := func() map[string]any {
		return p.statement(s, adl+"experienced", func(st map[string]any) {
			st["object"] = map[string]any{"id": p.Course.AUs[0].ID + "/1"}
			delete(at(st, "context", "contextActivities").(map[string]any), "category")
		})
	}
	full := func(what string, err error) {
		t.Helper()
		if r := (*Refusal)(nil); !errors.As(err, &r) || r.Status != 413 {
			t.Errorf("%s: %v, want 413", what, err)
		}
	}
	if err := cmp.Or(p.Record(ctx, s, slide()), doc("PUT", "a", "{}"), doc("PUT", "a", "{}"), doc("PUT", "b", "12345")); err != nil {
		t.Fatal(err)
	}
	u := p.Used
	if u.Statements != 1 || u.StatementBytes < 300 || u.Documents != 2 || u.DocumentBytes < 7 {
		t.Fatalf("used: %+v", u)
	}
	p.Used.Statements = MaxStatements - 1
	full("two statements where one has room", p.Record(ctx, s, slide(), slide()))
	if p.Used.Statements != MaxStatements-1 {
		t.Error("a refused list took room")
	}
	p.Used = Used{Statements: MaxStatements}
	full("a statement past the count", p.Record(ctx, s, slide()))
	p.Used = Used{StatementBytes: MaxStatementBytes - 100}
	full("a statement past the bytes", p.Record(ctx, s, slide()))
	p.Used = u
	p.Used.Documents = MaxDocuments
	full("a document past the count", doc("PUT", "c", "{}"))
	if err := doc("PUT", "b", "1234"); err != nil {
		t.Errorf("a document over its older self: %v", err)
	}
	p.Used.DocumentBytes = MaxDocumentBytes
	full("a document past the bytes", doc("PUT", "b", "123456"))
	full("a document grown by a post", doc("POST", "a", `{"more":1}`))
	if err := cmp.Or(doc("DELETE", "a", ""), doc("PUT", "a", "{}")); err != nil {
		t.Errorf("a document in the room another left: %v", err)
	}

	p.Used = Used{MaxStatements, MaxStatementBytes, MaxAttached, MaxDocuments, MaxDocumentBytes}
	p.report(s, VerbCompleted, map[string]any{"completion": true})
	p.report(s, VerbPassed, map[string]any{"success": true})
	p.launch(1, "") // abandons the first
	grade := func() error { _, err := p.Assess(ctx, 2, "https://guildhall.invalid/x", nil, nil); return err }
	if err := cmp.Or(p.Waive(ctx, 1, "why"), grade(), p.Waive(ctx, 2, "why")); err != nil {
		t.Fatal(err)
	}
	if got := p.verbs(); got != "launched initialized experienced completed passed abandoned launched waived satisfied satisfied scored waived satisfied" || !p.Satisfied {
		t.Errorf("Guildhall's own: %s", got)
	}
}
