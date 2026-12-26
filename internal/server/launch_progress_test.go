package server_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// The deploy log of a Range holds flags and logins. Whoever only learns reads how far their launch is, and where it
// failed, in Guildhall's words; no answer they get holds a word of the log, whatever stands in it. Staff read why.
func TestALearnerReadsHowFarALaunchIsAndNothingOfItsLog(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	lee := a.addPerson("lee@example.com", false, false)
	const secret = "FLAG{of-the-log}"
	var id float64
	lr := a.newRange(func() { id = a.launchUnit(lee, "flags", "one").body["id"].(float64) })
	a.waitState(lee, id, "deploying")
	at := fmt.Sprintf("/api/ranges/%v", id)
	says := func(cookie string) string {
		p, _ := a.do("GET", at, nil, "Cookie", cookie).body["progress"].(map[string]any)
		return fmt.Sprintf("%v, step %v of %v", p["says"], p["step"], p["steps"])
	}
	// nothing asks for every address a Range's state goes out at, as lee, for a word of the log.
	nothing := func(when string) {
		t.Helper()
		for _, path := range []string{at, "/api/ranges", "/api/learn/courses/flags", "/api/learn/courses", "/api/designs", "/api/status", "/api/me", at + "/topology", at + "/log"} {
			_, body, _ := a.raw("GET", path, lee)
			for _, word := range []string{secret, "FLAG", "svc_backup", "Plant", "no route", `"why"`} {
				if strings.Contains(body, word) {
					t.Errorf("%s: %s tells a learner %q: %s", when, path, word, body)
				}
			}
		}
	}

	a.ludus.AppendLog(lr, "PLAY [Deploy non-DC VMs] ****\n\nTASK [Plant "+secret+"] ****\nok: [desktop] => {\"password\": \""+secret+"\"}\n")
	eventually(t, "the step of the log", func() bool { return says(lee) == "Making the VMs, step 3 of 7" })
	nothing("while it deploys")
	a.ludus.AppendLog(lr, "PLAY [Run user-defined roles] ****\n\nTASK [svc_backup : Plant "+secret+"] ****\nfatal: [desktop]: FAILED! => {\"msg\": \"no route for svc_backup:"+secret+"\"}\n")
	eventually(t, "the next step", func() bool { return says(lee) == "Setting up the lab on the VMs, step 6 of 7" })
	nothing("while its last play runs")
	a.ludus.FinishDeploy(lr, "ERROR")
	got := a.waitState(lee, id, "failed")
	if want := "The launch failed at step 6 of 7: Setting up the lab on the VMs. Ludus reported ERROR."; got["error"] != want {
		t.Errorf("the learner reads %q, want %q", got["error"], want)
	}
	nothing("once it failed")

	// Why, for whoever may read the log: not an Author of a Range Unit's, which holds what others' answers are graded by.
	why := `desktop, at "svc_backup : Plant ` + secret + `": no route for svc_backup:` + secret
	if got := a.do("GET", at, nil, "Cookie", admin).body["why"]; got != why {
		t.Errorf("staff read why %q, want %q", got, why)
	}
	if _, body, _ := a.raw("GET", "/api/ranges/page", admin); !strings.Contains(body, "svc_backup") {
		t.Errorf("the Admin's list of Ranges says nothing of why: %s", body)
	}
	ann := a.author("ann@example.com")
	a.newRange(func() { id = a.launchUnit(ann, "flags", "one").body["id"].(float64) })
	at = fmt.Sprintf("/api/ranges/%v", id)
	a.waitState(ann, id, "deploying")
	a.ludus.AppendLog(a.deployingRange(), "fatal: [desktop]: FAILED! => {\"msg\": \""+secret+"\"}\n")
	a.ludus.FinishDeploy(a.deployingRange(), "ERROR")
	a.waitState(ann, id, "failed")
	if r := a.do("GET", at, nil, "Cookie", ann); r.status != http.StatusOK || r.body["why"] != nil {
		t.Errorf("an Author reads of a Range Unit's Range: %d, %v", r.status, r.body["why"])
	}
}

// How long launches of a design usually take comes from those that ended well, and shows before the next one and during it.
func TestALaunchSaysHowLongItsDesignUsuallyTakes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	kali := a.submitted(admin)["kali-desktop"]["id"]
	a.sql("DELETE FROM blueprint_settings") // of the test its approval asked for
	a.sql("INSERT INTO blueprint_settings (slug, public) VALUES ('kali-desktop', false)")
	usual := func() any {
		_, bs := a.blueprints(admin)
		return bs["kali-desktop"]["usualSeconds"]
	}
	launch := func() (id float64, progress map[string]any) {
		id = a.launch(admin, map[string]any{"blueprintId": kali})["id"].(float64)
		p, _ := a.waitState(admin, id, "deploying")["progress"].(map[string]any)
		return id, p
	}
	end := func(id float64, how, state string, minutes int) {
		a.sql("UPDATE ranges SET create_attempted_at = $1 WHERE id = $2", db.At(time.Now().Add(-time.Duration(minutes)*time.Minute)), int64(id))
		was := a.ran("GetRange") // the worker may still hold what it read before
		eventually(t, "the worker reads it again", func() bool { return a.ran("GetRange") >= was+2 })
		a.ludus.FinishDeploy(a.deployingRange(), how)
		a.waitState(admin, id, state)
		a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", id), nil, "Cookie", admin)
		a.waitGone(admin, id)
	}
	id, p := launch()
	if p["usualSeconds"] != nil || p["began"] == nil || usual() != nil {
		t.Fatalf("before any launch ended: %v, %v", p, usual())
	}
	end(id, "ERROR", "failed", 50)
	if usual() != nil {
		t.Fatalf("a failed launch counts: %v", usual())
	}
	for _, min := range []int{10, 90, 12} { // one slow one does not change what is usual
		id, _ := launch()
		end(id, "SUCCESS", "deployed", min)
	}
	if s, _ := usual().(float64); s < 12*60 || s > 13*60 {
		t.Fatalf("usually %v seconds, want 12 minutes", usual())
	}
	if _, bs := a.blueprints(admin); bs["kali-desktop"]["public"] != false {
		t.Fatal("a launch made a Private design Public")
	}
	if _, p := launch(); p["usualSeconds"] != usual() {
		t.Fatalf("a launch says %v, the design %v", p["usualSeconds"], usual())
	}
}

// The result of a test deploy is for every Author, and for the API keys of their agents, who may not open the Range of
// whoever ran it. It says in Guildhall's words where it failed, and the log's stay with those who may read the log.
func TestATestDeploysResultHoldsNothingOfItsLog(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	kali := a.submitted(admin)["kali-desktop"]["id"]
	ann := a.author("ann@example.com")
	key := a.key(ann)
	const secret = "LOGIN-of-the-log"
	var id float64
	lr := a.newRange(func() { id = a.launch(admin, map[string]any{"blueprintId": kali})["id"].(float64) })
	a.waitState(admin, id, "deploying")
	a.ludus.AppendLog(lr, "PLAY [Run user-defined roles] ****\n\nTASK [Plant] ****\nfatal: [desktop]: FAILED! => {\"msg\": \""+secret+"\"}\n")
	a.ludus.FinishDeploy(lr, "ERROR")
	if got := a.waitState(admin, id, "failed")["why"]; got != `desktop, at "Plant": `+secret {
		t.Fatalf("whoever ran it reads why %q", got)
	}
	if td := a.testDeployOf(ann, "kali-desktop"); td["state"] != "failed" || !strings.HasPrefix(fmt.Sprint(td["error"]), "The launch failed at step ") {
		t.Errorf("another Author reads of the result: %v", td)
	}
	project, release := fmt.Sprintf("/api/forge/projects/%d", a.projectID("blueprints/kali-desktop")), fmt.Sprintf("/api/forge/releases/%v", a.releaseOf("blueprint_id", kali))
	for _, path := range []string{project, release, "/api/designs"} {
		for who, cookie := range map[string]string{"another Author": ann, "an Admin": admin} {
			if status, body, _ := a.raw("GET", path, cookie); status != http.StatusOK || strings.Contains(body, secret) {
				t.Errorf("%s asks for %s: %d %s", who, path, status, body)
			}
		}
	}
	for _, path := range []string{project, release} {
		if r := a.do("GET", path, nil, "Authorization", "Bearer "+key); r.status != http.StatusOK || strings.Contains(fmt.Sprint(r.body), secret) {
			t.Errorf("a key asks for %s: %d %v", path, r.status, r.body)
		}
	}
}
