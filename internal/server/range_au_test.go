package server_test

import (
	"crypto/rand"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/Bochlab/guildhall/internal/db"
)

// flagsReady approves kali-desktop and the Public Course "flags" (flagCourse), launches the Trainee's Range of its
// unit "one" and finishes its deploy, returning the seeded flag in /root.
func (a *app) flagsReady(admin, trainee string) string {
	a.t.Helper()
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	var user string
	for _, r := range a.ludus.Ranges() {
		if strings.Contains(r.Config, "guildhall_grader") {
			user = r.Owner
		}
	}
	_, flags := seededFlags(a.t, rangeOf(a.t, a.ludus, user).Config)
	a.ludus.FinishDeploy(rangeOf(a.t, a.ludus, user).RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	return flags["/root/flag.txt"]
}

// rangeLaunch launches the Range Unit key's AU of the Course slug in mode ("" for Normal) and starts it, returning
// the launch's ID.
func (a *app) rangeLaunch(cookie, slug, key, mode string) any {
	a.t.Helper()
	r := a.learn(cookie, slug)
	idx := -1
	for _, u := range r.body["units"].([]any) {
		if u := u.(map[string]any); u["key"] == key && u["rangeAU"] != nil {
			idx = int(u["rangeAU"].(float64))
		}
	}
	if idx < 0 {
		a.t.Fatalf("no rangeAU for %s/%s: %v", slug, key, r.body)
	}
	id, start := a.playAU(cookie, slug, idx, mode)
	if start.status != 200 {
		a.t.Fatalf("start %s/%s: %d %v", slug, key, start.status, start.body)
	}
	boundUnits.Store(fmt.Sprintf("%p/%v", a, id), [3]any{key, r.body["id"], sittingOf(r.body)})
	return id
}

// sittingOf is the Exam sitting a Course read shows, 0 for none.
func sittingOf(course map[string]any) any {
	if e, ok := course["exam"].(map[string]any); ok {
		return e["assignmentId"]
	}
	return 0
}

// boundUnits are the unit key, Course version and sitting each launch rangeLaunch made was of, as its page sends them.
var boundUnits sync.Map

// newAction is a fresh action ID, a UUID as a browser's crypto.randomUUID makes.
func newAction() string {
	var b [16]byte
	rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// submitOn submits answers as action on a launch, for the unit and version the launch was made of, as its page does.
func (a *app) submitOn(cookie string, launch any, action string, answers map[string]string) resp {
	a.t.Helper()
	b, _ := boundUnits.Load(fmt.Sprintf("%p/%v", a, launch))
	u, _ := b.([3]any)
	return a.do("POST", fmt.Sprintf("/api/learn/launches/%v/submit", launch),
		map[string]any{"action": action, "unit": u[0], "version": u[1], "assignmentId": u[2], "answers": answers}, "Cookie", cookie)
}

// launchRead is the person's launch as its status route shows it.
func (a *app) launchRead(cookie string, launch any) resp {
	a.t.Helper()
	return a.do("GET", fmt.Sprintf("/api/learn/launches/%v", launch), nil, "Cookie", cookie)
}

// A Submit that does not get its turn to write is answered busy, takes nothing and counts for nothing; sent again it is
// one Attempt.
func TestASubmitThatFindsTheDatabaseBusyIsNotTaken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	root := a.flagsReady(admin, trainee)
	right := map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}
	l, action := a.rangeLaunch(trainee, "flags", "one", ""), newAction()
	attempts := func() int { return len(sliceOf(a.unit(trainee, "flags")["attempts"])) }

	a.queries.mu.Lock()
	a.queries.fails["turn"] = &queryFail{err: fmt.Errorf("the write: %w", db.ErrBusy)}
	a.queries.mu.Unlock()
	r := a.submitOn(trainee, l, action, right)
	a.queries.mu.Lock()
	delete(a.queries.fails, "turn")
	a.queries.mu.Unlock()
	if r.status != 503 || r.body["code"] != "busy" || r.header.Get("Retry-After") == "" || strings.Contains(fmt.Sprint(r.body), "database") {
		t.Fatalf("a Submit that got no turn: %d %v %v", r.status, r.body, r.header)
	}
	if n := attempts(); n != 0 {
		t.Fatalf("it made %d Attempts", n)
	}
	if r := a.submitOn(trainee, l, action, right); r.status >= 300 {
		t.Fatalf("the same Submit again: %d %v", r.status, r.body)
	}
	if n := attempts(); n != 1 {
		t.Fatalf("%d Attempts after it was sent again", n)
	}
}

// A Submit is an action on the person's started launch of the Range Unit's AU. There is no Submit by the unit's key. One
// ordinary launch holds one outcome: the same action again is the same Attempt, another is refused until a relaunch.
// The launch shows its Attempt's grading.
func TestASubmitIsOneActionOnTheUnitsLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	root := a.flagsReady(admin, trainee)
	right := map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}

	if r := a.do("POST", "/api/learn/courses/flags/units/one/submit", map[string]any{"answers": right}, "Cookie", trainee); r.status != 404 {
		t.Fatalf("a Submit by the unit's key: %d %v", r.status, r.body)
	}
	if as := a.unit(trainee, "flags")["attempts"]; as != nil && len(as.([]any)) != 0 {
		t.Fatalf("an Attempt from it: %v", as)
	}

	l := a.rangeLaunch(trainee, "flags", "one", "")
	act := newAction()
	first := a.submitOn(trainee, l, act, right)
	if first.status != 202 || first.body["id"] == nil {
		t.Fatalf("submit: %d %v", first.status, first.body)
	}
	if again := a.submitOn(trainee, l, act, right); again.status != 202 || again.body["id"] != first.body["id"] {
		t.Fatalf("the same action again: %d %v", again.status, again.body)
	}
	if other := a.submitOn(trainee, l, newAction(), right); other.status != 409 {
		t.Fatalf("another action on the launch: %d %v", other.status, other.body)
	}
	var at map[string]any
	eventually(t, "the launch shows its Attempt graded", func() bool {
		r := a.launchRead(trainee, l)
		at, _ = r.body["attempt"].(map[string]any)
		return at != nil && at["gradedAt"] != nil
	})
	if at["id"] != first.body["id"] || at["passed"] != true || at["points"] != 35.0 {
		t.Fatalf("the graded Attempt: %v", at)
	}
	if other := a.submitOn(trainee, l, newAction(), right); other.status != 409 {
		t.Fatalf("another action once graded: %d %v", other.status, other.body)
	}
	if as := a.unit(trainee, "flags")["attempts"].([]any); len(as) != 1 || a.xp(trainee) != 10 {
		t.Fatalf("Attempts %v, XP %v", as, a.xp(trainee))
	}
	// A new launch takes a new action. It is made once the Attempt is graded: a pass graded after a relaunch ends the
	// AU's open session, the new one's too.
	a.delivered(trainee, l)
	l2 := a.rangeLaunch(trainee, "flags", "one", "")
	if r := a.submitOn(trainee, l2, newAction(), map[string]string{}); r.status != 202 || r.body["id"] == first.body["id"] {
		t.Fatalf("submit after a relaunch: %d %v", r.status, r.body)
	}
}

// A Submit is taken only on the person's own live Normal launch of the Range Unit, as a fresh action with only
// answers: anyone else, a forged field, a superseded or Review launch, and the AU's quiz routes are refused with no
// Attempt. The same action again after a restart is the same Attempt, graded once with XP once.
func TestASubmitIsRefusedOffItsLiveLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	root := a.flagsReady(admin, trainee)
	right := map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}
	none := func(what string) {
		t.Helper()
		if as, _ := a.unit(trainee, "flags")["attempts"].([]any); len(as) != 0 {
			t.Fatalf("%s made an Attempt: %v", what, as)
		}
	}

	old := a.rangeLaunch(trainee, "flags", "one", "")
	l := a.rangeLaunch(trainee, "flags", "one", "")
	for what, r := range map[string]resp{
		"signed out":          a.do("POST", fmt.Sprintf("/api/learn/launches/%v/submit", l), map[string]any{"action": newAction(), "answers": right}),
		"another person":      a.submitOn(other, l, newAction(), right),
		"a superseded launch": a.submitOn(trainee, old, newAction(), right),
		"a forged grade":      a.do("POST", fmt.Sprintf("/api/learn/launches/%v/submit", l), map[string]any{"action": newAction(), "answers": right, "passed": true, "points": 35}, "Cookie", trainee),
		"a chosen unit":       a.do("POST", fmt.Sprintf("/api/learn/launches/%v/submit", l), map[string]any{"action": newAction(), "answers": right, "unit": "two"}, "Cookie", trainee),
		"no action":           a.do("POST", fmt.Sprintf("/api/learn/launches/%v/submit", l), map[string]any{"answers": right}, "Cookie", trainee),
		"a quiz's responses":  a.auDo(trainee, l, "responses", map[string]any{"responses": map[string]any{}}),
		"a quiz's complete":   a.auDo(trainee, l, "complete", nil),
	} {
		want := map[string]int{"signed out": 401, "another person": 404, "a superseded launch": 409, "a forged grade": 400, "a chosen unit": 400, "no action": 400, "a quiz's responses": 409, "a quiz's complete": 409}[what]
		if r.status != want {
			t.Fatalf("%s: %d %v, want %d", what, r.status, r.body, want)
		}
		none(what)
	}

	act := newAction()
	first := a.submitOn(trainee, l, act, right)
	if first.status != 202 {
		t.Fatalf("submit: %d %v", first.status, first.body)
	}
	a.start() // a restart, as after a lost reply
	if again := a.submitOn(trainee, l, act, right); again.status != 202 || again.body["id"] != first.body["id"] {
		t.Fatalf("the same action after a restart: %d %v", again.status, again.body)
	}
	a.delivered(trainee, l)
	if as := a.unit(trainee, "flags")["attempts"].([]any); len(as) != 1 || a.xp(trainee) != 10 {
		t.Fatalf("Attempts %v, XP %v", as, a.xp(trainee))
	}
	if n := strings.Count(strings.Join(a.verbs(), " "), "passed"); n != 1 {
		t.Fatalf("%d passes recorded: %v", n, a.verbs())
	}
	rv := a.rangeLaunch(trainee, "flags", "one", "Review")
	if r := a.submitOn(trainee, rv, newAction(), right); r.status != 409 {
		t.Fatalf("a Review launch: %d %v", r.status, r.body)
	}
	if as := a.unit(trainee, "flags")["attempts"].([]any); len(as) != 1 {
		t.Fatalf("a Review Submit made an Attempt: %v", as)
	}
}
