package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// Provisioning reads the receipt itself: a first launch with no grader, which makes the Ludus user, leaves one, a
// stock one and an unknown one on new accounts.
func TestProvisioningKeepsTheNewAccountsReceipt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	other := a.addPerson("other@example.com", false, false)     // guildhallp3
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
	a.approvedKali(admin)
	_, bs := a.blueprints(admin)
	a.ludus.SetUserCollection("guildhallp3", "ansible.windows", "")
	for _, c := range []struct {
		cookie string
		id     any
		state  string
	}{{trainee, tid, "stock"}, {other, oid, "unknown"}} {
		id := a.launch(c.cookie, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
		a.waitState(c.cookie, id, "deploying")
		if rc := a.receipt(admin, c.id); rc["state"] != c.state {
			t.Fatalf("the receipt kept at provisioning: %v, want %s", rc, c.state)
		}
	}
}

// A launch that stopped after its Range was made in Ludus (a failed config send, a restart) is checked again before
// its config is sent: a copy changed meanwhile, or an Exam's copy gone, sends nothing and deploys nothing, and a
// failed read there is tried again.
func TestAResumedWindowsLaunchIsCheckedAgainBeforeItsConfigIsSent(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.publicCourse(admin, "win", winStateCourse("course"))
	a.privateCourse(admin, "exam", winStateCourse("exam"))
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	deploys := func() int {
		n := 0
		for _, c := range a.ludus.Calls() {
			if c.Method == "POST" && c.Path == "/api/v2/range/deploy" && c.Query.Get("userID") == "guildhallp2" {
				n++
			}
		}
		return n
	}
	for _, c := range []struct{ name, slug, version, want string }{
		{"changed", "win", "2.8.0", "ansible.windows 2.8.0"},
		{"an Exam's copy gone", "exam", fakeludus.Absent, "could not verify"},
	} {
		a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.7.0")
		reached, release := a.ludus.HoldRequest("PUT", "/api/v2/range/config")
		a.ludus.FailOnce("PUT", "/api/v2/range/config", "guildhallp2")
		r := a.launchWin(trainee, c.slug)
		if r.status != 202 {
			t.Fatalf("%s: launch %d %v", c.name, r.status, r.body)
		}
		<-reached // made in Ludus, its config on the way, which fails
		a.ludus.SetUserCollection("guildhallp2", "ansible.windows", c.version)
		before := deploys()
		release()
		got := a.waitState(trainee, r.body["id"].(float64), "failed")
		if msg, _ := got["error"].(string); !strings.Contains(msg, c.want) {
			t.Fatalf("%s: the resumed launch: %v", c.name, got)
		}
		if deploys() != before {
			t.Fatalf("%s: a refused launch was deployed", c.name)
		}
		a.destroyed(trainee, r.body["id"].(float64))
	}

	// A failed receipt read on the resumed path (its Ludus version read; the own-roles check reads /ansible first) is
	// tried again before the config is sent, and the launch then goes on.
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.7.0")
	reached, release := a.ludus.HoldRequest("PUT", "/api/v2/range/config")
	a.ludus.FailOnce("PUT", "/api/v2/range/config", "guildhallp2")
	r := a.launchWin(trainee, "win")
	<-reached
	a.ludus.FailOnce("GET", "/api/v2/", "")
	from := len(a.ludus.Calls())
	release()
	// Two failures in a row: the third try is about 16 s later.
	for deadline := time.Now().Add(40 * time.Second); a.ranges(trainee)[r.body["id"].(float64)]["state"] != "deploying"; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the resumed launch after a failed read: %v", a.ranges(trainee)[r.body["id"].(float64)])
		}
	}
	// The held send is recorded as it is let go, failing; the next one is the config sent after the reads.
	versions, config, held := 0, false, true
	for _, c := range a.ludus.Calls()[from:] {
		if c.Method == "PUT" && c.Path == "/api/v2/range/config" && c.Query.Get("userID") == "guildhallp2" {
			if held {
				held = false
				continue
			}
			config = true
			break
		}
		if c.Method == "GET" && c.Path == "/api/v2/" {
			versions++
		}
	}
	if !config || versions < 2 {
		t.Fatalf("the config was sent after %d version reads, the failed one included (sent: %v)", versions, config)
	}
}

// An Exam's Submit takes a Range graded on Windows only if it was launched under the Exam's checks: a Range launched
// for an ordinary Course (one kept from before the upgrade) is refused, using no Submit: the Trainee keeps the Range and
// asks staff, who decide on a relaunch.
func TestAnExamSubmitTakesAWindowsRangeOnlyIfItWasLaunchedUnderTheExamsChecks(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	a.approvedAD(admin)
	a.publicCourse(admin, "before", winStateCourse("course"))
	id := a.launchWin(trainee, "before").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")

	a.examAfter(admin, "trainee@example.com", "before", winStateCourse("exam"))
	keptAskStaff(t, a.submitUnit(trainee, "exam", "one", nil), "an Exam Submit on a Range launched for the ordinary Course")
	if u := a.examUnit(trainee, "one"); u["attempts"] != nil && len(u["attempts"].([]any)) != 0 || u["range"] == nil {
		t.Fatalf("the refused Submit made an Attempt or lost the Range: %v", u)
	}
	// Staff checked and said to launch again: under the Exam's checks, it is taken.
	a.destroyed(trainee, id)
	id = a.launchWin(trainee, "exam").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	if r := a.submitUnit(trainee, "exam", "one", nil); r.status != 202 {
		t.Fatalf("an Exam Submit on a Range launched for it: %d %v", r.status, r.body)
	}
}

// A Range of an Exam waiting in the Launch Queue is checked as an Exam's when it leaves.
func TestAQueuedExamLaunchGetsTheExamsChecksWhenItLeaves(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.privateCourse(admin, "exam", winStateCourse("exam"))
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	if r := a.setSettings(admin, limitsOn(10, 1000, 1)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	a.approvedKali(admin)
	_, bs := a.blueprints(admin)
	kali := a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, kali, "deploying")
	first := a.deployingRange()
	r := a.launchWin(trainee, "exam")
	if r.status != 202 || r.body["state"] != "queued" {
		t.Fatalf("a queued Exam launch: %d %v", r.status, r.body)
	}
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", fakeludus.Absent)
	a.ludus.FinishDeploy(first, "SUCCESS")
	if got := a.waitState(trainee, r.body["id"].(float64), "failed"); !strings.Contains(got["error"].(string), "could not verify") {
		t.Fatalf("the queued Exam launch: %v", got)
	}
}

// A shown Ludus key can change the account's own collections, so that account is not controlled: a graded Windows
// Exam is refused on it, even after its holder stops being staff, and no key is shown while an Exam's Range is held.
func TestAShownLudusKeyKeepsTheAccountOutOfExams(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	admin := a.adminCookie()
	staff := a.addPerson("staff@example.com", false, true) // guildhallp2, an Instructor
	trainee := a.addPerson("trainee@example.com", false, false)
	sid, tid := a.personID(admin, "staff@example.com"), a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.privateCourse(admin, "exam", winStateCourse("exam"))
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", staff); r.status != 200 {
		t.Fatalf("show the key: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", sid), map[string]any{"isAdmin": false, "isInstructor": false}, "Cookie", admin); r.status != 200 {
		t.Fatalf("demote: %d %v", r.status, r.body)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{sid, tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	if r := a.launchWin(staff, "exam"); r.status != 409 || !strings.Contains(r.body["error"].(string), "key") {
		t.Fatalf("an Exam launch on an account whose key was shown: %d %v", r.status, r.body)
	}

	// Whatever the VMs run: the key reads a Range's seeded flags.
	a.approvedKali(admin)
	a.privateCourse(admin, "linux", unitCourse("exam", "kali-desktop", "      - {key: flag, kind: seeded_flag, description: The flag, points: 5, vm: \"{{ range_id }}-desktop\", path: /root/flag.txt}\n"))
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "linux", "personIds": []any{sid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	if r := a.launchWin(staff, "linux"); r.status != 409 || !strings.Contains(r.body["error"].(string), "key") {
		t.Fatalf("a Linux Exam's launch on an account whose key was shown: %d %v", r.status, r.body)
	}

	// Made an Instructor while she holds an Exam's Range, she cannot have its key shown.
	id := a.launchWin(trainee, "exam").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", tid), map[string]any{"isAdmin": false, "isInstructor": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("promote: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", trainee); r.status != 409 || !strings.Contains(r.body["error"].(string), "Exam") {
		t.Fatalf("show the key while holding an Exam's Range: %d %v", r.status, r.body)
	}
}

// Two first launches overlap: the one that loses the binding keeps no receipt for the Ludus user it made, and
// People keeps the receipt of the Ludus user the person holds.
func TestAReceiptIsKeptOnlyForTheLudusUserThePersonHolds(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.cfg.Timeout = 2 * time.Second // linking waits until Guildhall gives up on the user it is making
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.publicCourse(admin, "win", winStateCourse("course"))
	a.ludus.AddUser("jdoe", false)
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.8.0")
	reached, release := a.ludus.HoldRequest("POST", "/api/v2/user")
	r := a.launchWin(trainee, "win")
	if r.status != 202 {
		t.Fatalf("launch: %d %v", r.status, r.body)
	}
	<-reached // Guildhall is making guildhallp2; meanwhile the person is bound to jdoe
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/ludus-user", tid), map[string]string{"ludusUserID": "jdoe"}, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("link jdoe: %d %v", r.status, r.body)
	}
	release()
	a.waitState(trainee, r.body["id"].(float64), "deploying")
	if rc := a.receipt(admin, tid); rc["state"] != "stock" {
		t.Fatalf("People's receipt: %v", rc)
	}
	for _, l := range a.logLines("audit") {
		if l["action"] == "ludus.collection_receipt" && l["user_id"] == "guildhallp2" {
			t.Fatalf("a receipt was kept for the Ludus user that lost the binding: %v", l)
		}
	}
}
