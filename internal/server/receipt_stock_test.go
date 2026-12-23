package server_test

import (
	"strings"
	"testing"
)

// keptAskStaff fails unless r is an Exam Submit refused with the one message a Trainee gets for a Range Guildhall
// cannot take: keep it and ask staff, never destroy it.
func keptAskStaff(t *testing.T, r resp, what string) {
	t.Helper()
	msg, _ := r.body["error"].(string)
	if r.status != 409 || !strings.Contains(msg, "your Range is kept") || !strings.Contains(msg, "ask staff") ||
		strings.Contains(msg, "destroy the Range") || strings.Contains(msg, "launch the Range Unit again") {
		t.Fatalf("%s: %d %v", what, r.status, r.body)
	}
}

// A stock receipt says what Ludus last reported, not the copy now: the Submit never sends the Trainee to destroy the
// Range on its strength. It keeps the Range and asks staff, who check the copy directly first.
func TestAnExamSubmitNeverSaysDestroyOnAnOldStockReceipt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedAD(admin)
	a.publicCourse(admin, "before", winStateCourse("course"))
	id := a.launchWin(trainee, "before").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "2.8.0") // People still says stock
	if rc := a.receipt(admin, tid); rc["state"] != "stock" {
		t.Fatalf("the receipt: %v", rc)
	}
	a.examAfter(admin, "trainee@example.com", "before", winStateCourse("exam"))
	keptAskStaff(t, a.submitUnit(trainee, "exam", "one", nil), "the Submit")
	a.noSubmitUsed(trainee, "old stock receipt")
}
