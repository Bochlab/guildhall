package server_test

import (
	"fmt"
	"strings"
	"testing"
)

const (
	kaliFlag = "      - {key: f, kind: seeded_flag, description: The flag, points: 5, vm: \"{{ range_id }}-attack\", path: /root/flag.txt}\n"
	dcFlag   = "      - {key: f, kind: seeded_flag, description: The flag, points: 5, vm: \"{{ range_id }}-dc\", path: 'C:\\flag.txt'}\n"
	dcState  = "      - {key: dc, kind: state, description: The DC answers, points: 5, vm: \"{{ range_id }}-dc\", command: hostname}\n"
)

// adUnitCourse is a Course of style with one Range Unit on the AD Blueprint and these Checks.
func adUnitCourse(style, checks string) map[string]string {
	return map[string]string{
		"course.yml": "title: AD\nstyle: " + style + "\nunits:\n  - key: one\n    title: One\n    blueprint: ad-basic\n    instructions: one.md\n    checks:\n" + checks,
		"one.md":     "Look around.\n",
	}
}

// An Exam's Submit is judged against the version the sitting grades, not only what the Range was launched with: a
// flag moved from Kali to the DC, or a Check added on the DC, makes a Range launched for the Exam's version before unfit,
// though it had no Check on Windows, as one kept from an earlier sitting may be. It uses no Submit, and the Trainee keeps the Range and asks staff.
func TestAnExamSubmitIsJudgedByTheChecksTheSittingGrades(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, exam string }{
		{"a flag moved onto the DC", dcFlag},
		{"a Check added on the DC", kaliFlag + dcState},
	} {
		a := newApp(t)
		admin := a.adminCookie()
		trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
		tid := a.personID(admin, "trainee@example.com")
		a.approvedAD(admin)
		a.privateCourse(admin, "exam", adUnitCourse("exam", kaliFlag))
		r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
		if r.status != 201 {
			t.Fatalf("%s: assign: %d %v", c.name, r.status, r.body)
		}
		asg := r.body["id"]
		id := a.launchWin(trainee, "exam").body["id"].(float64)
		a.waitState(trainee, id, "deploying")
		a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
		a.waitState(trainee, id, "deployed")

		a.sql("DELETE FROM exam_takes") // the sitting from now on is another one
		a.moved(admin, a.newVersion(admin, "exam", adUnitCourse("exam", c.exam)), asg, false)
		r = a.submitUnit(trainee, "exam", "one", map[string]string{"f": "anything"})
		if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ask staff") || strings.Contains(msg, "destroy the Range") {
			t.Fatalf("%s: the Submit: %d %v", c.name, r.status, r.body)
		}
		if u := a.examUnit(trainee, "one"); u["attempts"] != nil && len(u["attempts"].([]any)) != 0 || u["range"] == nil {
			t.Fatalf("%s: the refused Submit made an Attempt or lost the Range: %v", c.name, u)
		}
	}
}

// Showing a key and launching an Exam never both win: a key shown while the launch's look-up waits on Ludus fails
// the launch before anything is made in Ludus, and a key asked for while an Exam's Range is being made is refused,
// with no reset.
func TestAShownKeyAndAnExamLaunchNeverBothWin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	admin := a.adminCookie()
	staff := a.addPerson("staff@example.com", false, true) // guildhallp2
	other := a.addPerson("other@example.com", false, true) // guildhallp3
	sid, oid := a.personID(admin, "staff@example.com"), a.personID(admin, "other@example.com")
	a.approvedAD(admin)
	a.privateCourse(admin, "exam", winStateCourse("exam"))
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{sid, oid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	// guildhallp2 is made by a first Range, then the Exam launch's look-up waits while the key is shown.
	a.approvedKali(admin)
	_, bs := a.blueprints(admin)
	k := a.launch(staff, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(staff, k, "deploying")
	reached, release := a.ludus.HoldRequest("GET", "/api/v2/")
	t.Cleanup(release)
	done := make(chan resp)
	go func() { done <- a.launchWin(staff, "exam") }()
	<-reached
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", staff); r.status != 200 {
		t.Fatalf("show the key while a launch looks: %d %v", r.status, r.body)
	}
	from := len(a.ludus.Calls())
	release()
	r := <-done
	if r.status == 202 {
		if got := a.waitState(staff, r.body["id"].(float64), "failed"); !strings.Contains(got["error"].(string), "key") {
			t.Fatalf("the launch after the key was shown: %v", got)
		}
	} else if r.status != 409 || !strings.Contains(r.body["error"].(string), "key") {
		t.Fatalf("the launch after the key was shown: %d %v", r.status, r.body)
	}
	for _, c := range a.ludus.Calls()[from:] {
		if c.Path == "/api/v2/ranges/create" && c.Query.Get("userID") == "guildhallp2" {
			t.Fatal("an Exam Range was made after its account's key was shown")
		}
	}

	// The Exam's Range is being made for guildhallp3: no key is shown, and none is reset.
	reached, release = a.ludus.HoldRequest("POST", "/api/v2/ranges/create")
	t.Cleanup(release)
	r = a.launchWin(other, "exam")
	if r.status != 202 {
		t.Fatalf("the Exam launch: %d %v", r.status, r.body)
	}
	<-reached
	// The launch holds the claim on the person's Ludus user, so the key request waits for it.
	key := make(chan resp, 1)
	go func() { key <- a.do("POST", "/api/me/ludus-key", nil, "Cookie", other) }()
	a.waitForClaimWaiter(fmt.Sprintf("ludus user of person %v", oid))
	release()
	if r := <-key; r.status != 409 {
		t.Fatalf("a key while an Exam's Range is made: %d %v", r.status, r.body)
	}
	a.waitState(other, r.body["id"].(float64), "deploying")
	creates := 0
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/user/apikey" && c.Query.Get("userID") == "guildhallp3" {
			t.Fatal("the key of an account sitting an Exam was reset")
		}
		if c.Path == "/api/v2/ranges/create" && c.Query.Get("userID") == "guildhallp3" {
			creates++
		}
	}
	if creates != 1 {
		t.Fatalf("the Exam's Range was created %d times", creates)
	}
}

// Deleting a person's Ludus user ends what Guildhall knew of it: when a new Ludus user gets the same ID, it starts
// with no receipt and no shown key, so a verified Windows Exam goes on it.
func TestANewLudusUserWithTheSameIDStartsClean(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	admin := a.adminCookie()
	staff := a.addPerson("staff@example.com", false, true) // guildhallp2
	sid := a.personID(admin, "staff@example.com")
	a.approvedAD(admin)
	a.privateCourse(admin, "exam", winStateCourse("exam"))
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.8.0")
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", staff); r.status != 200 {
		t.Fatalf("show the key: %d %v", r.status, r.body)
	}
	if rc := a.receipt(admin, sid); rc["state"] != "changed" {
		t.Fatalf("the old Ludus user's receipt: %v", rc)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", sid), map[string]any{"isAdmin": false, "isInstructor": false, "disabled": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("demote and disable: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", sid), nil, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("delete the Ludus user: %d %v", r.status, r.body)
	}
	eventually(t, "the Ludus user ID cleared", func() bool { return a.person(admin, sid)["ludusUserID"] == "" })
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", sid), map[string]any{"isAdmin": false, "isInstructor": false, "disabled": false}, "Cookie", admin); r.status != 200 {
		t.Fatalf("enable: %d %v", r.status, r.body)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{sid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	login := a.do("POST", "/api/login", map[string]string{"email": "staff@example.com", "password": adminPass})
	if login.status != 200 {
		t.Fatalf("sign in again: %d %v", login.status, login.body)
	}
	staff = "__Host-Http-guildhall_session=" + sessionCookie(t, login).Value
	// The new guildhallp2: its first look-up fails, so it has no receipt, not the old one.
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.7.0")
	a.approvedKali(admin)
	_, bs := a.blueprints(admin)
	a.ludus.FailOnce("GET", "/api/v2/ansible", "guildhallp2")
	k := a.launch(staff, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(staff, k, "deploying")
	if got := a.person(admin, sid)["ludusUserID"]; got != "guildhallp2" {
		t.Fatalf("the new Ludus user: %v", got)
	}
	if rc := a.receipt(admin, sid); rc != nil {
		t.Fatalf("the new Ludus user has the old receipt: %v", rc)
	}
	r := a.launchWin(staff, "exam")
	if r.status != 202 {
		t.Fatalf("a stock Windows Exam on the new Ludus user: %d %v", r.status, r.body)
	}
	a.waitState(staff, r.body["id"].(float64), "deploying")
}

// A Candidate Exam that was never approved does not turn a queued ordinary launch on a linked account into an Exam's.
func TestAQueuedLaunchIsNoExamsWhileTheExamIsACandidate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	linked := a.addPerson("linked@example.com", false, false)
	lid := a.personID(admin, "linked@example.com")
	a.ludus.AddUser("jdoe", false)
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/ludus-user", lid), map[string]string{"ludusUserID": "jdoe"}, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("link jdoe: %d %v", r.status, r.body)
	}
	a.approvedAD(admin)
	a.publicCourse(admin, "win", winStateCourse("course"))
	a.writeCourse("win", winStateCourse("exam"))
	a.submitCourse(admin, "win") // a Candidate Exam, blocked from Approval while the Course is Public
	if r := a.setSettings(admin, limitsOn(10, 1000, 1)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	a.approvedKali(admin)
	_, bs := a.blueprints(admin)
	kali := a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, kali, "deploying")
	first := a.deployingRange()
	r := a.launchWin(linked, "win")
	if r.status != 202 || r.body["state"] != "queued" {
		t.Fatalf("a queued ordinary launch: %d %v", r.status, r.body)
	}
	a.ludus.FinishDeploy(first, "SUCCESS")
	a.waitState(linked, r.body["id"].(float64), "deploying")
}
