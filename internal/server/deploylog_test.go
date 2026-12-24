package server_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// logCalls counts the deploy log reads Guildhall has made of Ludus.
func (a *app) logCalls() int {
	n := 0
	for _, c := range a.ludus.Calls() {
		if strings.HasSuffix(c.Path, "/range/logs") {
			n++
		}
	}
	return n
}

// streamEnds reads ch until the server ends the stream, and returns what came.
func streamEnds(t *testing.T, ch <-chan string) []string {
	t.Helper()
	var got []string
	timeout := time.After(5 * time.Second)
	for {
		select {
		case d, ok := <-ch:
			if !ok {
				return got
			}
			if d != "" { // the end event's empty data
				got = append(got, d)
			}
		case <-timeout:
			t.Fatalf("the stream did not end; it sent %v", got)
		}
	}
}

func TestADeployLogStopsAskingLudusOnceTheDeployEnded(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	id := a.launch(cookie, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(cookie, id, "deploying")
	lr := rangeOf(t, a.ludus, "guildhallp1")
	path := fmt.Sprintf("/api/ranges/%d/log", int(id))

	// While it deploys the log streams; once the deploy ends the last lines come, then the end, and the stream closes.
	log := a.events(path, cookie)
	waitEvent(t, log, "PLAY [Set up a router VM]")
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	got := strings.Join(streamEnds(t, log), "\n")
	if !strings.Contains(got, "PLAY RECAP SUCCESS") || !strings.HasSuffix(got, "event: end") {
		t.Fatalf("the end of a deploy's log: %q", got)
	}
	before := a.logCalls()
	time.Sleep(300 * time.Millisecond) // that nothing reads on, only time shows
	if n := a.logCalls(); n != before {
		t.Fatalf("%d log reads after the stream ended", n-before)
	}

	// The log of a deployed Range is read once, whole, and ends.
	a.waitState(cookie, id, "deployed")
	whole := streamEnds(t, a.events(path, cookie))
	if n := a.logCalls() - before; n != 1 || len(whole) != 2 || !strings.Contains(whole[0], "PLAY [Set up a router VM]") ||
		!strings.Contains(whole[0], "PLAY RECAP SUCCESS") || whole[1] != "event: end" {
		t.Fatalf("a deployed Range's log, read %d times: %q", n, whole)
	}
}

func TestARangeUnitLogStopsForSomeoneNoLongerStaff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	id := a.launchUnit(instructor, "flags", "one").body["id"].(float64)
	a.waitState(instructor, id, "deploying")

	log := a.events(fmt.Sprintf("/api/ranges/%d/log", int(id)), instructor)
	waitEvent(t, log, "PLAY [Set up a router VM]")
	// Its log prints the grading secrets: the stream stops when they stop being staff, though their session goes on.
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "instructor@example.com")), map[string]any{"isInstructor": false}, "Cookie", admin); r.status != 200 {
		t.Fatalf("make them a Trainee: %d %v", r.status, r.body)
	}
	a.ludus.AppendLog(rangeOf(t, a.ludus, "guildhallp2").RangeID, "TASK [guildhall_grader : secret]\n")
	if got := streamEnds(t, log); strings.Contains(strings.Join(got, ""), "secret") {
		t.Fatalf("a Trainee got more of a Range Unit's log: %v", got)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", instructor); r.status != 200 {
		t.Fatalf("their session: %d", r.status)
	}
}

// A design's deploy log prints its flags and logins, which a CTF or an Exam may use too, so whoever only learns reads none,
// not even of a Range launched outside a Course. An Author can, as they read the design itself in the Forge.
func TestALearnerReadsNoDeployLog(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	kali := a.submitted(admin)["kali-desktop"]["id"]
	for _, tc := range []struct {
		who, cookie string
		status      int
	}{
		{"a learner", a.addPerson("lee@example.com", false, false), 403},
		{"an Author", a.author("ann@example.com"), 200},
		{"an Instructor", a.addPerson("ivy@example.com", false, true), 200},
	} {
		id := a.launch(tc.cookie, map[string]any{"blueprintId": kali})["id"].(float64)
		a.waitState(tc.cookie, id, "deploying")
		ctx, cancel := context.WithCancel(t.Context())
		req, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/ranges/%d/log", a.url, int(id)), nil)
		req.Header.Set("Cookie", tc.cookie)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != tc.status {
			t.Errorf("the deploy log of %s: %d, want %d", tc.who, res.StatusCode, tc.status)
		}
		cancel()
		res.Body.Close()
	}
}
