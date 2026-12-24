package server_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/server"
)

func (a *app) asked(query string) int {
	a.queries.mu.Lock()
	defer a.queries.mu.Unlock()
	return a.queries.n[query]
}

// quiet fails when ch says anything within d.
func quiet(t *testing.T, ch <-chan string, d time.Duration) {
	t.Helper()
	select {
	case m, ok := <-ch:
		t.Fatalf("the stream said %q (open: %v)", m, ok)
	case <-time.After(d):
	}
}

// A stream tells only that an answer changed, to whoever may read it, and reads nothing while nothing is written.
func TestAStreamTellsOfAChangeToWhoMayReadIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.sweep = time.Hour // which writes
	a.start()
	admin := a.adminCookie()
	a.approvedKali(admin)
	alice, bob := a.addPerson("alice@example.com", false, false), a.addPerson("bob@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	mine, his := a.events("/api/events?on=/api/ranges&on=/api/home", alice), a.events("/api/events?on=/api/ranges", bob)
	for range 2 {
		if m := <-mine; !strings.Contains(m, `"tag":`) {
			t.Fatalf("the first tags: %s", m)
		}
	}
	<-his
	time.Sleep(1500 * time.Millisecond) // the last look after the writes above
	before := a.asked("ListRanges")
	time.Sleep(3 * time.Second) // that nothing is read, only time shows
	if n := a.asked("ListRanges") - before; n != 0 {
		t.Fatalf("%d reads with nothing written", n)
	}

	_, bs := a.blueprints(admin)
	a.launch(alice, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})
	if m := <-mine; !strings.Contains(m, `"path":"/api/ranges"`) || strings.Contains(m, "Kali") {
		t.Fatalf("a launch: %s", m)
	}
	quiet(t, his, 5000*time.Millisecond)

	// The deploy goes on, and what Guildhall writes to follow it shows on no page.
	before, was := a.asked("ListRanges"), a.asked("PutOffJob")
	a.adminLogin()
	time.Sleep(3 * time.Second)
	if n := a.asked("ListRanges") - before; n != 0 || a.asked("PutOffJob") == was {
		t.Fatalf("%d reads while a Range deploys, in %d rounds of its job", n, a.asked("PutOffJob")-was)
	}

	// Only what is on the list can be followed, and what a person may not read is refused once, and kept once.
	for _, q := range []string{"", "?on=/api/settings", "?on=/api/status", "?on=/api/events", "?on=/api/ranges/1/log", "?on=//evil.example/api/ranges", "?on=/api/ranges?x=1", "?on=/api/people?search=a", "?on=" + strings.Repeat("/api/ranges&on=", 3)} {
		if r := a.do("GET", "/api/events"+q, nil, "Cookie", bob); r.status != 400 {
			t.Fatalf("following %q: %d", q, r.status)
		}
	}
	denied := func() int {
		return len(slices.DeleteFunc(a.auditActions(), func(x string) bool { return x != "access.denied" }))
	}
	refused := denied()
	no := a.events("/api/events?on=/api/waiting", bob)
	if m := <-no; !strings.Contains(m, `"tag":"403"`) {
		t.Fatalf("a Trainee follows what waits for staff: %s", m)
	}
	a.newClass(admin, "Night shift") // a write, after which it would look again
	quiet(t, no, 5000*time.Millisecond)
	if n := denied() - refused; n != 1 {
		t.Fatalf("%d refusals kept", n)
	}
	// A right that ends while the page is open.
	yes := a.events("/api/events?on=/api/waiting", instructor)
	if m := <-yes; strings.Contains(m, "403") {
		t.Fatalf("an Instructor: %s", m)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "instructor@example.com")), map[string]any{}, "Cookie", admin); r.status != 200 {
		t.Fatalf("take the role away: %d %v", r.status, r.body)
	}
	if m, ok := <-yes; ok && !strings.Contains(m, `"tag":"403"`) {
		t.Fatalf("an Instructor no more: %s", m)
	}
}

// A project's page is told of what someone else saved or released, and the look reads none of its files.
func TestAProjectsPageIsToldOfWhatOthersDo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	a.writeCourse("quiz", quizCourse("One"))
	id := a.must(200, a.upload(admin, "courses/quiz"))["projectId"]
	at := fmt.Sprintf("/api/forge/projects/%v/progress", id)
	told := a.events("/api/events?on="+at, ann)
	first := <-told
	a.must(200, a.save(admin, id, map[string]string{"courses/quiz/more.md": "text"}))
	if m := <-told; m == first || strings.Contains(m, "text") {
		t.Fatalf("a save: %s", m)
	}
	a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": 2}, "Cookie", admin))
	<-told
	a.queries.take()
	p := a.must(200, a.do("GET", at, nil, "Cookie", ann))["project"].(map[string]any)
	if n := a.queries.take()["RevisionContent"]; n != 0 {
		t.Fatalf("%d reads of the files", n)
	}
	if p["revision"] != 2.0 || p["state"] != "testing" {
		t.Fatalf("its answer: %v", p)
	}
	if r := a.do("GET", "/api/forge/projects/0/progress", nil, "Cookie", ann); r.status != 404 {
		t.Fatalf("no project: %d", r.status)
	}
}

// Someone whom another LMS launched follows their own Range Unit, and nothing else.
func TestALaunchedLearnerFollowsTheirOwnUnitOnly(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	a.publicCourse(admin, "other", flagCourse())
	kim := a.opened(l.launch("kim", 0))
	for path, refused := range map[string]bool{"/api/learn/courses/flags": false, "/api/launched": false, "/api/learn/courses/other": true, "/api/ranges": true, "/api/home": true} {
		if m := <-a.events("/api/events?on="+path, kim); strings.Contains(m, `"tag":"403"`) != refused {
			t.Errorf("%s: %s", path, m)
		}
	}
}

// stalled is a browser that takes nothing.
type stalled struct {
	http.ResponseWriter
	at, free chan struct{}
}

func (s *stalled) Flush() { close(s.at); <-s.free }

func TestAStalledPageHoldsUpNoOther(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	w := &stalled{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); close(w.free) })
	req := httptest.NewRequestWithContext(ctx, "GET", a.url+"/api/events?on=/api/ranges", nil)
	req.Header.Set("Cookie", cookie)
	go a.handler.ServeHTTP(w, req)
	<-w.at
	told := make(chan struct{})
	go func() { <-a.events("/api/events?on=/api/ranges", cookie); close(told) }()
	select {
	case <-told:
	case <-time.After(5 * time.Second):
		t.Fatal("another page waits for the one that stalls")
	}
}

// Over HTTP/2, as behind a proxy with TLS, a deadline that passes ends the stream even while nothing is being written.
func TestAQuietStreamStaysOpenOverHTTP2(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.sweep, a.streamIdle = time.Hour, 500*time.Millisecond
	a.start()
	cookie := a.adminCookie()
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = server.HTTPServer("", a.handler, time.Second)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events?on=/api/people/page", nil)
	req.Header.Set("Cookie", cookie)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ProtoMajor != 2 {
		t.Fatalf("the stream: %d over %s", res.StatusCode, res.Proto)
	}
	lines := bufio.NewScanner(res.Body)
	next := func(want string) {
		t.Helper()
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), want) {
				return
			}
		}
		t.Fatalf("the stream ended before %q: %v", want, lines.Err())
	}
	next("data: ")
	for range 5 { // longer than a client may take to accept what is written
		next(": still here")
	}
	a.addPerson("new@example.com", false, false)
	next("data: ")
}

func TestAPersonHasTenStreamsAtMost(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	other := a.addPerson("other@example.com", false, false)
	open := func(cookie string) (int, func()) {
		ctx, cancel := context.WithCancel(t.Context())
		req, _ := http.NewRequestWithContext(ctx, "GET", a.url+"/api/events?on=/api/ranges", nil)
		req.Header.Set("Cookie", cookie)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, func() { cancel(); res.Body.Close() }
	}
	var last func()
	for i := range 10 {
		status, end := open(cookie)
		if status != 200 {
			t.Fatalf("stream %d: %d", i+1, status)
		}
		last = end
	}
	if status, _ := open(cookie); status != 429 {
		t.Fatalf("one more: %d", status)
	}
	if status, _ := open(other); status != 200 {
		t.Fatalf("someone else: %d", status)
	}
	last()
	eventually(t, "a closed one frees its place", func() bool { status, end := open(cookie); defer end(); return status == 200 })
}
