package server_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// unitCourse is a Course of style with one Range Unit on Blueprint bp and these Checks.
func unitCourse(style, bp, checks string) map[string]string {
	return map[string]string{
		"course.yml": "title: Unit\nstyle: " + style + "\nunits:\n  - key: one\n    title: One\n    blueprint: " + bp + "\n    instructions: one.md\n    checks:\n" + checks,
		"one.md":     "Look around.\n",
	}
}

// The Exam's version may move a Range Unit to another Blueprint: a Range of the old one, kept from an earlier
// sitting, is never taken, though its own Blueprint has no Windows VM at all.
func TestAnExamSubmitRefusesARangeOfAnotherBlueprint(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.approvedKali(admin)
	kali := "      - {key: f, kind: seeded_flag, description: The flag, points: 5, vm: \"{{ range_id }}-desktop\", path: /root/flag.txt}\n"
	a.privateCourse(admin, "exam", unitCourse("exam", "kali-desktop", kali))
	r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	asg := r.body["id"]
	id := a.launchWin(trainee, "exam").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")

	a.sql("DELETE FROM exam_takes") // the sitting from now on is another one
	a.moved(admin, a.newVersion(admin, "exam", unitCourse("exam", "ad-basic", dcFlag)), asg, false)
	r = a.submitUnit(trainee, "exam", "one", map[string]string{"f": "anything"})
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ask staff") || strings.Contains(msg, "destroy the Range") {
		t.Fatalf("an Exam Submit on a Range of another Range design: %d %v", r.status, r.body)
	}
	if u := a.examUnit(trainee, "one"); u["attempts"] != nil && len(u["attempts"].([]any)) != 0 || u["range"] == nil {
		t.Fatalf("the refused Submit made an Attempt or lost the Range: %v", u)
	}
}

// A key reset under way holds the person: deleting their Ludus user waits for it, so the reset never reaches a new
// Ludus user that gets the same ID.
func TestAKeyResetFinishesBeforeItsLudusUserIsDeleted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	admin := a.adminCookie()
	staff := a.addPerson("staff@example.com", false, true) // guildhallp2
	sid := a.personID(admin, "staff@example.com")
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", staff); r.status != 200 {
		t.Fatalf("show the key: %d %v", r.status, r.body)
	}
	reached, release := a.ludus.HoldRequest("GET", "/api/v2/user/apikey")
	t.Cleanup(release)
	done := make(chan resp, 1)
	go func() { done <- a.do("POST", "/api/me/ludus-key", nil, "Cookie", staff) }()
	<-reached
	tries := a.triesFor(fmt.Sprintf("ludus user of person %v", sid))
	go func() {
		a.do("POST", fmt.Sprintf("/api/people/%v", sid), map[string]any{"isAdmin": false, "isInstructor": true, "disabled": true}, "Cookie", admin)
		a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", sid), nil, "Cookie", admin)
	}()
	eventually(t, "the removal finds the user held, twice", func() bool { return tries() >= 2 })
	if got := a.person(admin, sid)["ludusUserID"]; got != "guildhallp2" {
		t.Fatalf("the Ludus user was let go while its key was being reset: %v", got)
	}
	release()
	<-done
	eventually(t, "the Ludus user ID cleared", func() bool { return a.person(admin, sid)["ludusUserID"] == "" })
	reset, deleted := -1, -1
	for i, c := range a.ludus.Calls() {
		switch {
		case c.Path == "/api/v2/user/apikey" && c.Query.Get("userID") == "guildhallp2":
			reset = i
		case c.Method == "DELETE" && c.Path == "/api/v2/user/guildhallp2":
			deleted = i
		}
	}
	if deleted < 0 || reset > deleted {
		t.Fatalf("the last key reset (call %d) came after the user was deleted (call %d)", reset, deleted)
	}
}

// A key is shown only to staff who still are: demoted or disabled while their Ludus user was being made, they get
// no key and nothing is reset.
func TestNoKeyIsShownToSomeoneNoLongerStaff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	admin := a.adminCookie()
	staff := a.addPerson("staff@example.com", false, true) // guildhallp2, made by the Show key below
	sid := a.personID(admin, "staff@example.com")
	reached, release := a.ludus.HoldRequest("GET", "/api/v2/ansible")
	t.Cleanup(release)
	done := make(chan resp, 1)
	go func() { done <- a.do("POST", "/api/me/ludus-key", nil, "Cookie", staff) }()
	<-reached
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", sid), map[string]any{"isAdmin": false, "isInstructor": false, "disabled": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("demote and disable: %d %v", r.status, r.body)
	}
	release()
	if r := <-done; r.status == 200 {
		t.Fatalf("a key was shown after its holder was demoted and disabled: %v", r.body)
	}
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/user/apikey" {
			t.Fatal("a key was reset for someone no longer staff")
		}
	}
}

// A receipt read while the person's Ludus binding is being cleared waits for it, and is not kept: a Ludus user given
// the same ID later shows no receipt of the old one.
func TestAReceiptReadDuringCleanUpIsNotKept(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	admin := a.adminCookie()
	staff := a.addPerson("staff@example.com", false, true) // guildhallp2, made by the Show key below
	sid := a.personID(admin, "staff@example.com")
	pid := int64(sid.(float64))
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.8.0")
	// The provisioning read has its answer and waits on the Ludus version.
	reached, release := a.ludus.HoldRequest("GET", "/api/v2/")
	t.Cleanup(release)
	done := make(chan resp, 1)
	go func() { done <- a.do("POST", "/api/me/ludus-key", nil, "Cookie", staff) }()
	<-reached
	// Meanwhile the binding is cleared, as the delete job does. The receipt write waits for it to commit.
	ctx := context.Background()
	if err := a.pool.Write(ctx, func(q *db.Queries) error {
		if err := q.ClearLudusUser(ctx, pid, db.At(time.Now())); err != nil {
			return err
		}
		release()
		a.waitForWriter()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.status == 200 {
		t.Fatalf("a key was shown for a Ludus user let go meanwhile: %v", r.body)
	}
	// The same Ludus user ID comes back to the person, as a new user of that ID would after its old pool went: the
	// old read is not theirs.
	if _, err := db.New(a.pool).SetLudusUserID(ctx, db.SetLudusUserIDParams{ID: pid, LudusUserID: sql.NullString{String: "guildhallp2", Valid: true}}); err != nil {
		t.Fatal(err)
	}
	if rc := a.receipt(admin, sid); rc != nil {
		t.Fatalf("a receipt read while the binding was cleared was kept: %v", rc)
	}
}
