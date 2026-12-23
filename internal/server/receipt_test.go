package server_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// winStateCourse is a Course whose one Range Unit has a state Check on the AD Blueprint's domain controller, so the
// grader role's Windows tasks run there.
func winStateCourse(style string) map[string]string {
	return map[string]string{
		"course.yml": "title: Windows state\nstyle: " + style + `
units:
  - key: one
    title: One
    blueprint: ad-basic
    instructions: one.md
    checks:
      - {key: dc, kind: state, description: The DC answers, points: 5, vm: "{{ range_id }}-dc", command: hostname}
`,
		"one.md": "Look around.\n",
	}
}

// approvedAD submits every Blueprint and approves ad-basic after a test deploy.
func (a *app) approvedAD(admin string) {
	a.t.Helper()
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		a.t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
}

// receipt is what the People page says of the person's own ansible.windows; nil when Guildhall has not looked yet.
func (a *app) receipt(admin string, id any) map[string]any {
	a.t.Helper()
	r, _ := a.person(admin, id)["windowsGrader"].(map[string]any)
	return r
}

// ansibleWrites are the calls that would change a collection, or the roles or collections of the Ludus user.
func (a *app) ansibleWrites(user string) []string {
	var out []string
	for _, c := range a.ludus.Calls() {
		if strings.HasPrefix(c.Path, "/api/v2/ansible") && c.Method != "GET" && (strings.Contains(c.Path, "collection") || c.Query.Get("userID") == user) {
			out = append(out, c.Method+" "+c.Path)
		}
	}
	return out
}

// On Ludus 2.3.11 every Ludus user holds its own ansible.windows 2.7.0, which the grader's Windows tasks run
// before the global copy. Guildhall keeps what Ludus reports of it for each person, and refuses a Windows grader launch
// while that copy is at another version. It never installs over it.
func TestAWindowsGraderLaunchKeepsTheStockReceiptAndRefusesAChangedCopy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.publicCourse(admin, "win", winStateCourse("course"))
	if r := a.receipt(admin, tid); r != nil {
		t.Fatalf("a receipt before any Ludus user: %v", r)
	}

	// A new account: its receipt is kept when it is made, and the launch goes on.
	id := a.launchUnit(trainee, "win", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	if r := a.receipt(admin, tid); r["state"] != "stock" || r["version"] != "2.7.0" || r["checkedAt"] == nil {
		t.Fatalf("the new account's receipt: %v", r)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", trainee)
	a.waitGone(trainee, id)

	// Someone changes the person's own copy: the next Windows grader launch is refused, naming it.
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.8.0")
	r := a.launchUnit(trainee, "win", "one")
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ansible.windows 2.8.0") || !strings.Contains(msg, "2.7.0") {
		t.Fatalf("a launch with a changed ansible.windows: %d %v", r.status, r.body)
	}
	if r := a.receipt(admin, tid); r["state"] != "changed" || r["version"] != "2.8.0" {
		t.Fatalf("the changed receipt: %v", r)
	}
	if w := a.ansibleWrites("guildhallp2"); len(w) != 0 {
		t.Fatalf("Guildhall changed a Ludus user's collections: %v", w)
	}
}

// launchWin launches unit one of slug and returns the response.
func (a *app) launchWin(cookie, slug string) resp {
	a.t.Helper()
	return a.launchUnit(cookie, slug, "one")
}

// destroyed destroys the Range id and waits until it is gone.
func (a *app) destroyed(cookie string, id float64) {
	a.t.Helper()
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", cookie)
	a.waitGone(cookie, id)
}

// Missing, empty and null versions, and a Ludus whose stock Guildhall does not know, are unverified: an ordinary
// Course's Windows grader launch goes on, and staff see why on the People page.
func TestUnverifiedReceiptsLetAnOrdinaryWindowsLaunchGoAndShowStaff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.publicCourse(admin, "win", winStateCourse("course"))
	for _, c := range []struct {
		name, version, ludus, state, reported string
	}{
		{"empty version, on a new account", "", "2.3.11+0eae8f02", "unknown", ""},
		{"missing, on the account it made", fakeludus.Absent, "2.3.11+0eae8f02", "missing", ""},
		{"null version", fakeludus.JSONNull, "2.3.11+0eae8f02", "unknown", ""},
		{"a Ludus whose stock Guildhall does not know", "2.7.0", "2.4.0+abc", "unknown", "2.7.0"},
	} {
		a.ludus.SetUserCollection("guildhallp2", "ansible.windows", c.version)
		a.ludus.SetVersion(c.ludus)
		r := a.launchWin(trainee, "win")
		if r.status != 202 {
			t.Fatalf("%s: launch %d %v", c.name, r.status, r.body)
		}
		id := r.body["id"].(float64)
		a.waitState(trainee, id, "deploying")
		if rc := a.receipt(admin, tid); rc["state"] != c.state || rc["version"] != c.reported {
			t.Fatalf("%s: receipt %v", c.name, rc)
		}
		a.destroyed(trainee, id)
	}
	if w := a.ansibleWrites("guildhallp2"); len(w) != 0 {
		t.Fatalf("Guildhall changed a Ludus user's collections: %v", w)
	}
}

// A launch is checked again when it leaves the Launch Queue: a copy changed while it waited fails it there, before
// anything is made in Ludus, for a new account as for one it had.
func TestAQueuedWindowsLaunchIsCheckedAgainWhenItLeavesTheQueue(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2, made when its launch leaves the queue
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.publicCourse(admin, "win", winStateCourse("course"))
	if r := a.setSettings(admin, limitsOn(10, 1000, 1)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	kali := a.launch(admin, map[string]any{"blueprintId": a.submitted(admin)["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, kali, "deploying")
	first := a.deployingRange()
	r := a.launchWin(trainee, "win")
	if r.status != 202 || r.body["state"] != "queued" {
		t.Fatalf("a launch past the limit: %d %v", r.status, r.body)
	}
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.6.1")
	ranges := len(a.ludus.Ranges())
	a.ludus.FinishDeploy(first, "SUCCESS")
	got := a.waitState(trainee, r.body["id"].(float64), "failed")
	if msg, _ := got["error"].(string); !strings.Contains(msg, "ansible.windows 2.6.1") {
		t.Fatalf("the queued launch: %v", got)
	}
	if n := len(a.ludus.Ranges()); n != ranges {
		t.Fatalf("a refused launch made a Range in Ludus: %d, was %d", n, ranges)
	}
	if rc := a.receipt(admin, tid); rc["state"] != "changed" || rc["version"] != "2.6.1" {
		t.Fatalf("the receipt: %v", rc)
	}
}

// A look-up Ludus does not answer is never a refusal and never replaces the last receipt: at provisioning the
// account is made without one, and when a launch leaves the queue it is tried again until it is answered.
func TestAFailedReceiptLookUpIsRetriedAndKeepsTheLastReceipt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.publicCourse(admin, "win", winStateCourse("course"))
	a.approvedKali(admin)
	_, bs := a.blueprints(admin)

	// Provisioning: the one look-up fails; the account is made and the launch's own check reads it.
	a.ludus.FailOnce("GET", "/api/v2/ansible", "guildhallp2")
	id := a.launch(trainee, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64) // no grader
	a.waitState(trainee, id, "deploying")
	if rc := a.receipt(admin, tid); rc != nil {
		t.Fatalf("a receipt from a failed look-up: %v", rc)
	}
	a.destroyed(trainee, id)

	id = a.launchWin(trainee, "win").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	before := a.receipt(admin, tid)
	if before["state"] != "stock" {
		t.Fatalf("the receipt: %v", before)
	}
	a.destroyed(trainee, id)

	// At launch a failed look-up refuses nothing and keeps the receipt; leaving the queue it is retried.
	if r := a.setSettings(admin, limitsOn(10, 1000, 1)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	kali := a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, kali, "deploying")
	first := a.deployingRange()
	a.ludus.FailTimes("GET", "/api/v2/ansible", "guildhallp2", 2) // the own-roles check's and the receipt's
	r := a.launchWin(trainee, "win")
	if r.status != 202 || r.body["state"] != "queued" {
		t.Fatalf("a launch whose look-up failed: %d %v", r.status, r.body)
	}
	if rc := a.receipt(admin, tid); rc["checkedAt"] != before["checkedAt"] || rc["state"] != "stock" {
		t.Fatalf("a failed look-up replaced the receipt: %v, was %v", rc, before)
	}
	a.ludus.FailOnce("GET", "/api/v2/ansible", "guildhallp2") // the receipt's, before anything is made in Ludus
	from := len(a.ludus.Calls())
	a.ludus.FinishDeploy(first, "SUCCESS")
	a.waitState(trainee, r.body["id"].(float64), "deploying")
	if rc := a.receipt(admin, tid); rc["state"] != "stock" || rc["checkedAt"] == before["checkedAt"] {
		t.Fatalf("the receipt after the retry: %v", rc)
	}
	// Nothing was made in Ludus until a look-up was answered: the failed one and a later one come before the create.
	reads := 0
	for _, c := range a.ludus.Calls()[from:] {
		if c.Method == "GET" && c.Path == "/api/v2/ansible" && c.Query.Get("userID") == "guildhallp2" {
			reads++
		}
		if c.Method == "POST" && c.Path == "/api/v2/ranges/create" && c.Query.Get("userID") == "guildhallp2" {
			if reads < 2 {
				t.Fatalf("the Range was created after %d look-ups, the failed one included", reads)
			}
			break
		}
	}
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.destroyed(trainee, r.body["id"].(float64))

	// A failed version read keeps the receipt too.
	before = a.receipt(admin, tid)
	kali = a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, kali, "deploying")
	first = a.deployingRange()
	a.ludus.FailTimes("GET", "/api/v2/", "", 2) // whether Ludus answers at all, and the receipt's
	r = a.launchWin(trainee, "win")
	if r.status != 202 || r.body["state"] != "queued" {
		t.Fatalf("a launch whose version read failed: %d %v", r.status, r.body)
	}
	if rc := a.receipt(admin, tid); rc["checkedAt"] != before["checkedAt"] {
		t.Fatalf("a failed version read replaced the receipt: %v, was %v", rc, before)
	}
	a.ludus.FinishDeploy(first, "SUCCESS")
	a.waitState(trainee, r.body["id"].(float64), "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.destroyed(trainee, r.body["id"].(float64))

	// A retry that is answered with another version refuses the launch, with nothing made in Ludus.
	kali = a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, kali, "deploying")
	first = a.deployingRange()
	r = a.launchWin(trainee, "win")
	if r.status != 202 || r.body["state"] != "queued" {
		t.Fatalf("the third launch: %d %v", r.status, r.body)
	}
	a.ludus.FailOnce("GET", "/api/v2/ansible", "guildhallp2")
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.8.0")
	from = len(a.ludus.Calls())
	a.ludus.FinishDeploy(first, "SUCCESS")
	if got := a.waitState(trainee, r.body["id"].(float64), "failed"); !strings.Contains(got["error"].(string), "ansible.windows 2.8.0") {
		t.Fatalf("a retry answered with 2.8.0: %v", got)
	}
	for _, c := range a.ludus.Calls()[from:] {
		if c.Path == "/api/v2/ranges/create" && c.Query.Get("userID") == "guildhallp2" {
			t.Fatalf("a refused launch was created in Ludus")
		}
	}
}

// A graded Windows Exam runs only on an account Guildhall made, with a verified receipt.
func TestAWindowsExamNeedsAVerifiedReceiptOnAnAccountGuildhallMade(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	linked := a.addPerson("linked@example.com", false, false)
	tid, lid := a.personID(admin, "trainee@example.com"), a.personID(admin, "linked@example.com")
	a.ludus.AddUser("jdoe", false)
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/ludus-user", lid), map[string]string{"ludusUserID": "jdoe"}, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("link jdoe: %d %v", r.status, r.body)
	}
	a.approvedAD(admin)
	a.privateCourse(admin, "exam", winStateCourse("exam"))
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid, lid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}

	// A new account whose copy Ludus does not list: refused when its launch leaves the queue.
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", fakeludus.Absent)
	id := a.launchWin(trainee, "exam").body["id"].(float64)
	if got := a.waitState(trainee, id, "failed"); !strings.Contains(got["error"].(string), "could not verify") {
		t.Fatalf("an unverified Exam launch: %v", got)
	}
	a.destroyed(trainee, id)
	// Now an existing account: refused at once.
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "")
	if r := a.launchWin(trainee, "exam"); r.status != 409 || !strings.Contains(r.body["error"].(string), "could not verify") {
		t.Fatalf("an Exam launch with an unknown receipt: %d %v", r.status, r.body)
	}
	// Verified: it goes.
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.7.0")
	if r := a.launchWin(trainee, "exam"); r.status != 202 {
		t.Fatalf("a verified Exam launch: %d %v", r.status, r.body)
	} else {
		a.waitState(trainee, r.body["id"].(float64), "deploying")
	}

	// A linked Ludus user holds its own key: never verified for an Exam, though Ludus reports stock.
	if r := a.launchWin(linked, "exam"); r.status != 409 || !strings.Contains(r.body["error"].(string), "linked") {
		t.Fatalf("a linked account's Exam launch: %d %v", r.status, r.body)
	}
	if rc := a.receipt(admin, lid); rc["state"] != "stock" {
		t.Fatalf("the linked account's receipt: %v", rc)
	}
}
