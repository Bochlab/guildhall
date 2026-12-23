package server_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

const typedGone = "the old server is gone"

// movable is an app whose Ludus server an Admin connected on the page, so another can take its place.
func movable(t *testing.T) (a *app, admin string) {
	t.Helper()
	a = newApp(t)
	a.cfg = ludus.Config{}
	a.start()
	admin = a.adminCookie()
	if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	return a, admin
}

// A request that read a person's Ludus user before Guildhall moved to another server asks nothing of the new one with it:
// there the same ID is someone else's, whose WireGuard config it would hand out.
func TestARequestDoesNotFollowToAnotherServer(t *testing.T) {
	t.Parallel()
	a, admin := movable(t)
	a.approvedKali(admin)
	trainee := a.addPerson("trainee@example.com", false, false)
	id, _ := a.deployedKali(trainee, "guildhallp2", a.blueprintVersions(admin, "kali-desktop")[0]["id"])
	next := anotherLudus(t)
	next.AddUser("guildhallp2", false) // another's
	reached, release := a.ludus.HoldRequest("GET", "/api/v2/range")
	defer release()
	done := make(chan int, 1)
	go func() {
		status, _, _ := a.raw("GET", fmt.Sprintf("/api/ranges/%d/wireguard", int(id)), trainee)
		done <- status
	}()
	<-reached // it looks at the Range; its next call asks for the config of guildhallp2
	if r := a.giveUp(admin, next.URL, typedGone, true); r.status != 204 {
		t.Fatalf("give up: %d %v", r.status, r.body)
	}
	release()
	if got := <-done; got == http.StatusOK {
		t.Error("handed out a WireGuard config of the new server")
	}
	for _, c := range next.Calls() {
		if c.Query.Get("userID") == "guildhallp2" {
			t.Errorf("asked the new server as another's Ludus user: %+v", c)
		}
	}
}

// A Ludus user is linked only on the server it was looked up on.
func TestALinkIsNotCarriedToAnotherServer(t *testing.T) {
	t.Parallel()
	a, admin := movable(t)
	a.addPerson("trainee@example.com", false, false)
	pid := a.personID(admin, "trainee@example.com")
	a.ludus.AddUser("sam", false)
	next := anotherLudus(t)
	next.AddUser("sam", true) // an admin there
	reached, release := a.ludus.HoldRequest("GET", "/api/v2/user/all")
	defer release()
	linked, moved := make(chan resp, 1), make(chan resp, 1)
	go func() {
		linked <- a.do("POST", fmt.Sprintf("/api/people/%v/ludus-user", pid), map[string]string{"ludusUserID": "sam"}, "Cookie", admin)
	}()
	<-reached
	go func() { moved <- a.giveUp(admin, next.URL, typedGone, true) }()
	select {
	case r := <-moved:
		t.Errorf("moved while a link was being checked on the old server: %d %v", r.status, r.body)
		moved <- r
	case <-time.After(time.Second):
	}
	release()
	<-linked
	if r := <-moved; r.status != 204 {
		t.Fatalf("give up: %d %v", r.status, r.body)
	}
	if got := a.person(admin, pid)["ludusUserID"]; got != "" {
		t.Fatalf("still linked to %v, which is an admin on the new server", got)
	}
}

// What the page and the audit say of the old server is what Guildhall saw: one still answers there, the one being
// connected answers there itself, or none answered just now.
func TestWhatIsKnownOfTheOldServerIsSaid(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		here, answers bool
		reason        string
	}{
		"another answers at its address": {here: true, reason: "ludus_server_silent"},
		"it still answers":               {answers: true, reason: "ludus_server_answered"},
		"none answers":                   {reason: "ludus_server_silent"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, admin := movable(t)
			a.approvedKali(admin)
			ranges := len(a.ranges(admin))
			next := a.ludus
			switch {
			case c.here:
				a.ludus.SetWireGuard(anotherServer)
				a.ludus.RotateCertificate(t)
			case c.answers:
				next = anotherLudus(t)
			default:
				next = anotherLudus(t)
				a.ludus.Stop()
			}
			r := a.giveUp(admin, next.URL, "", false)
			if r.status != 409 || r.body["here"] != c.here || r.body["answers"] != c.answers {
				t.Fatalf("%d %v", r.status, r.body)
			}
			if r := a.giveUp(admin, next.URL, typedGone, c.answers); r.status != 204 {
				t.Fatalf("give up: %d %v", r.status, r.body)
			}
			gone := a.auditEvents(admin, url.Values{"action": {"ludus.old_server_gone"}})
			if len(gone) != 1 || gone[0]["reason"] != c.reason || gone[0]["target"] != fmt.Sprintf("ranges_given_up:%d", ranges) {
				t.Errorf("the audit of the server, want %s and %d Ranges: %v", c.reason, ranges, gone)
			}
			if ev := a.auditEvents(admin, url.Values{"action": {"range.server_gone"}}); len(ev) != ranges || ev[0]["reason"] != c.reason {
				t.Errorf("the audit of its Ranges: %v", ev)
			}
		})
	}
}

// While Guildhall does not call a server, no row of the page says that the server gave no answer.
func TestTheRowsOfAnotherServerAgree(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	other := anotherLudus(t)
	a.cfg = ludus.Config{URL: other.URL, APIKey: fakeludus.Key, Fingerprint: other.Fingerprint()}
	a.start()
	a.link(admin)
	page, _ := a.link(admin)
	if page["otherServer"] != true {
		t.Fatalf("not taken for another server: %v", page)
	}
	for _, c := range page["checks"].([]any) {
		row := c.(map[string]any)
		if row["name"] == "Admin key" || row["name"] == "Version" {
			if d := fmt.Sprint(row["detail"]); strings.Contains(d, "answer") || !strings.Contains(d, "does not call") {
				t.Errorf("%v: %s", row["name"], d)
			}
		}
	}
}

// Why Ludus refused a Range is for Admins, and for staff on the Blueprint's page. Its owner reads that it did.
func TestOnlyAdminsReadWhyLudusRefusedARange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	trainee := a.addPerson("trainee@example.com", false, false)
	for name, c := range map[string]struct{ cookie, user string }{"a Trainee": {trainee, "guildhallp2"}, "an Admin": {admin, "guildhallp1"}} {
		a.ludus.FailNext("PUT", "/api/v2/range/config", c.user, http.StatusBadRequest)
		id := a.launch(c.cookie, map[string]any{"blueprintId": a.blueprintVersions(admin, "kali-desktop")[0]["id"]})["id"].(float64)
		got := fmt.Sprint(a.waitState(c.cookie, id, "failed")["error"])
		if (c.cookie == admin) != strings.Contains(got, "400") {
			t.Errorf("%s reads %q", name, got)
		}
		if c.cookie == trainee && !strings.Contains(got, "An Admin finds the reason") {
			t.Errorf("%s is not told where the reason is: %q", name, got)
		}
	}
	if log := a.logs.String(); !strings.Contains(log, "Ludus refused a step of a Range") {
		t.Error("Guildhall's log does not hold the reason")
	}
}

// Ludus's delete may stop half way, with VMs and the pool left ("pool is not empty"). Guildhall sends it again by itself.
func TestADeleteThatStoppedHalfWayIsSentAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	id, lr := a.deployedKali(trainee, "guildhallp2", a.blueprintVersions(admin, "kali-desktop")[0]["id"])
	a.ludus.FailDeleteOnce(lr)
	a.destroyRange(trainee, id)
	a.waitTrail(admin, id, "range.destroy_retrying")
	if _, there := a.ludus.Ranges()[lr]; !there || a.ranges(trainee)[id]["state"] != "destroying" {
		t.Fatal("Guildhall took the Range for destroyed while Ludus still has it")
	}
	a.waitGone(trainee, id)
	a.noneLeft()
}
