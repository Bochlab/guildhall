package server_test

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// Found in a class run on the test Ludus: the geology quiz sends completed and passed, and the learner closes
// its window without terminated, as people do. The completion counts at once all the same.
func TestAPublishersCompletionCountsWithoutTerminated(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	satisfied := func() any {
		return a.learn(trainee, "geo").body["units"].([]any)[0].(map[string]any)["satisfied"]
	}

	// A first session ends as cmi5 asks, the AU not done.
	l := a.started(trainee, 0)
	for _, st := range []map[string]any{l.stmt("initialized", l.activity, true, nil), l.ended(nil)} {
		if r := a.put(l, st); r.status != 204 {
			t.Fatalf("first session: %d %s", r.status, r.body)
		}
	}
	if satisfied() == true {
		t.Fatal("satisfied after a session that completed nothing")
	}

	// The second session completes the AU and its window closes: no terminated, no Close.
	l = a.started(trainee, 0)
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized: %d %s", r.status, r.body)
	}
	if r := a.put(l, l.stmt("completed", l.activity, true, func(st map[string]any) {
		st["result"] = map[string]any{"completion": true, "duration": "PT1M"}
		st["context"].(map[string]any)["contextActivities"].(map[string]any)["category"] = []any{map[string]any{"id": cmi5Cat}, map[string]any{"id": moveOnCat}}
	})); r.status != 204 {
		t.Fatalf("completed: %d %s", r.status, r.body)
	}
	if satisfied() != true {
		t.Fatal("not satisfied right after completed, with no terminated")
	}
}

// Also from the class run: the geology AUs flush an empty statement list (POST [] to statements) after each queue of
// interactions. xAPI stores nothing for it: an empty list is answered as stored.
func TestAnEmptyStatementListStoresNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.started(trainee, 0)
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized: %d %s", r.status, r.body)
	}
	before := a.kept()
	r := a.xapi(l, "POST", "statements", url.Values{}, "[ ]")
	if r.status != 200 || r.body != "[]" || r.header.Get("X-Experience-API-Version") != "1.0.3" || r.header.Get("Content-Type") != "application/json" {
		t.Fatalf("an empty list: %d %q %v", r.status, r.body, r.header)
	}
	// Refused under the rules of any other statement write (review 164-11): a query, another media type.
	if r := a.xapi(l, "POST", "statements", url.Values{"statementId": {"x"}}, "[]"); r.status != 403 {
		t.Fatalf("an empty list with a query: %d", r.status)
	}
	if r := a.xapiAs(l.base, l.lease, l.token, "POST", "statements", url.Values{}, "[]", "Content-Type", "text/plain"); r.status != 403 {
		t.Fatalf("an empty list that is not JSON: %d", r.status)
	}
	if a.kept() != before {
		t.Fatal("an empty list changed something")
	}
	// Still only for the launch: another token is refused, and a list of statements still goes through as before.
	if r := a.xapiAs(l.base, l.lease, "bm90LXRoZS10b2tlbg==", "POST", "statements", url.Values{}, "[]"); r.status != 403 {
		t.Fatalf("an empty list with another token: %d", r.status)
	}
}

// A preferences request with no agent is malformed, and the AU is told so with 400, as the LMS Test Suite's
// 11.0.0.0-1 asks; a write of the preferences with the agent stays 403.
func TestAPreferencesRequestWithNoAgentIsBad(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.started(trainee, 0)
	before := a.kept()
	for _, m := range []string{"GET", "PUT"} {
		if r := a.xapi(l, m, "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}}, "{}"); r.status != 400 {
			t.Fatalf("%s with no agent: %d %q", m, r.status, r.body)
		}
	}
	if r := a.xapi(l, "PUT", "agents/profile", url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {l.actor}}, "{}"); r.status != 403 {
		t.Fatalf("a write of the preferences: %d", r.status)
	}
	if a.kept() != before {
		t.Fatal("a refused request changed something")
	}
}

// A publisher's AU launch names the address Guildhall serves the AU at in its launched statement: its launch path's /content/
// entry without the launch parameters (cmi5 9.6.3.4-1).
func TestAPublisherLaunchNamesTheAddressItIsServedAt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.started(trainee, 0)
	d := a.launchURL()
	if !strings.HasPrefix(d, l.base+"/content/") {
		t.Fatalf("launchurl %q is not on the launch address %s", d, l.base)
	}
	for _, p := range []string{"endpoint=", "fetch=", "actor=", "registration=", "activityId="} {
		if strings.Contains(d, p) {
			t.Fatalf("launchurl %q carries a launch parameter %s", d, p)
		}
	}
}

// withoutLaunchParams is an AU's entry without the five parameters added to every launch (cmi5 8.1).
func withoutLaunchParams(entry string) string {
	base, query, _ := strings.Cut(entry, "?")
	var keep []string
	for _, p := range strings.Split(query, "&") {
		if k, _, _ := strings.Cut(p, "="); !slices.Contains([]string{"endpoint", "fetch", "actor", "activityId", "registration"}, k) {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		return base
	}
	return base + "?" + strings.Join(keep, "&")
}

// launchURL is the launchurl of the newest launched statement.
func (a *app) launchURL() string {
	a.t.Helper()
	l := a.statementsOf("launched")
	if len(l) == 0 {
		a.t.Fatal("no launched statement")
	}
	u, _ := get(l[len(l)-1].body, "context", "extensions", "https://w3id.org/xapi/cmi5/context/extensions/launchurl").(string)
	return u
}

// queryCourse is a one-AU publisher Course whose AU url is index.html with query, approved and assigned to email.
func (a *app) queryCourse(admin, slug, query, email string) resp {
	a.t.Helper()
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(query)
	xml := strings.Replace(strings.ReplaceAll(publisherXML, "publisher.example/c", "publisher.example/"+slug), "<url>index.html</url>", "<url>index.html?"+esc+"</url>", 1)
	a.writeCourse(slug, map[string]string{"cmi5.zip": zipOf(a.t, map[string]string{"cmi5.xml": xml, "index.html": "<p>hi</p>"})})
	r := a.submitCourse(admin, slug)
	if r.status != 200 {
		return r
	}
	if s := a.approveCourse(admin, r.body["courseId"]); s.status != 200 {
		a.t.Fatalf("approve %s: %d %v", slug, s.status, s.body)
	}
	if s := a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{a.personID(admin, email)}}); s.status != 201 {
		a.t.Fatalf("assign %s: %d %v", slug, s.status, s.body)
	}
	return r
}

// A publisher's own query survives the launch, long or not ASCII: the browser's entry carries the query, and the address
// the launched statement names is that entry without the five launch parameters (review 164-01).
func TestAPublishersQuerySurvivesTheLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	long := strings.Repeat("abcdefghij", 160)
	for slug, c := range map[string]struct{ query, key, want string }{
		"long":  {"v=" + long, "v", long},
		"rocks": {"topic=岩石&x=a|b c&p=100%", "topic", "岩石"},
	} {
		if r := a.queryCourse(admin, slug, c.query, "trainee@example.com"); r.status != 200 {
			t.Fatalf("%s: submit %d %v", slug, r.status, r.body)
		}
		r := a.launchAU(trainee, slug, 0, nil)
		if r.status != 201 {
			t.Fatalf("%s: launch %d %v", slug, r.status, r.body)
		}
		_, entry := a.openHandoff(r.body["url"].(string))
		u, err := url.Parse(entry)
		if err != nil || u.Query().Get(c.key) != c.want {
			t.Fatalf("%s: the entry %q does not carry %s=%s (%v)", slug, entry, c.key, c.want, err)
		}
		if d := a.launchURL(); d != withoutLaunchParams(entry) {
			t.Fatalf("%s: launchurl %q is not the entry %q without its launch parameters", slug, d, entry)
		}
	}
	// An AU whose address could not fit is refused at Submit, never after approval.
	if r := a.queryCourse(admin, "longer", "v="+strings.Repeat("abcdefghij", 180), "trainee@example.com"); r.status == 200 ||
		!strings.Contains(fmt.Sprint(r.body), "characters once escaped for the web") {
		t.Fatalf("an address too long: %d %v", r.status, r.body)
	}
}
