package server_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"log/slog"
	"maps"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/certs"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/hosting"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
	"github.com/Bochlab/guildhall/internal/tunnel"
)

// Liveness answers from the process alone; readiness asks the app's database, within a bound, and says nothing
// else.
func TestLivenessAndReadinessSayOnlyWhetherGuildhallServes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, path := range []string{"/api/live", "/api/ready"} {
		r := a.do("GET", path, nil)
		want := map[string]string{"/api/live": "live", "/api/ready": "ready"}[path]
		if r.status != 200 || len(r.body) != 1 || r.body["status"] != want {
			t.Fatalf("%s: %d %v", path, r.status, r.body)
		}
	}

	// The database stops answering: readiness says so within its bound, liveness still answers.
	reached, release := a.holdQuery("Ready")
	start := time.Now()
	done := make(chan resp, 1)
	go func() { done <- a.do("GET", "/api/ready", nil) }()
	<-reached
	r := <-done
	if r.status != 503 || len(r.body) != 1 || r.body["status"] != "not ready" {
		t.Fatalf("ready with the database hung: %d %v", r.status, r.body)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Fatalf("ready took %s with the database hung", took)
	}
	if r := a.do("GET", "/api/live", nil); r.status != 200 {
		t.Fatalf("live with the database hung: %d", r.status)
	}
	release()
	if r := a.do("GET", "/api/ready", nil); r.status != 200 || r.body["status"] != "ready" {
		t.Fatalf("ready once the database answers again: %d %v", r.status, r.body)
	}
}

// health reads the Admin page Health as cookie and returns each service's state and each work row by name.
func (a *app) health(cookie string) (services map[string]map[string]any, work map[string]map[string]any) {
	a.t.Helper()
	r := a.do("GET", "/api/health", nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("health: %d %v", r.status, r.body)
	}
	services, work = map[string]map[string]any{}, map[string]map[string]any{}
	for _, s := range r.body["services"].([]any) {
		s := s.(map[string]any)
		services[s["name"].(string)] = s
	}
	rows, _ := r.body["work"].([]any)
	for _, w := range rows {
		w := w.(map[string]any)
		work[w["name"].(string)] = w
	}
	return services, work
}

// states is each service's state by name.
func states(services map[string]map[string]any) map[string]string {
	out := map[string]string{}
	for n, s := range services {
		out[n] = s["state"].(string)
	}
	return out
}

var serviceNames = []string{"Database", "Ludus", "Tunnel into Ranges", "Publisher hosting", "Forge storage"}

// healthRead reads Service health as an Admin and checks that it names every service once; raw is its JSON.
func (a *app) healthRead(cookie string) (services map[string]map[string]any, raw string) {
	a.t.Helper()
	r := a.do("GET", "/api/health", nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("health: %d %v", r.status, r.body)
	}
	b, _ := json.Marshal(r.body)
	services = map[string]map[string]any{}
	for _, s := range r.body["services"].([]any) {
		s := s.(map[string]any)
		services[s["name"].(string)] = s
	}
	if got := slices.Sorted(maps.Keys(services)); !slices.Equal(got, slices.Sorted(slices.Values(serviceNames))) {
		a.t.Fatalf("services: %v", got)
	}
	return services, string(b)
}

// Only Admins read Service health or run its actions. A refused read or action calls no dependency, and a refused
// action leaves the work it names as it was, with no action audited.
func TestOnlyAdminsReadServiceHealth(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	trainee := a.addPerson("trainee@example.com", false, false)
	a.flagsReady(admin, trainee)
	l := a.rangeLaunch(trainee, "flags", "one", "")
	a.rg.Stop(context.Background()) // no worker takes the grade
	if r := a.submitOn(trainee, l, newAction(), nil); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	a.sql("DELETE FROM jobs WHERE kind = 'grade'") // setup only: its retries ran out
	calls := len(a.ludus.Calls())
	for who, c := range map[string]string{"signed out": "", "Trainee": trainee, "Instructor": instructor} {
		want := map[string]int{"signed out": 401, "Trainee": 403, "Instructor": 403}[who]
		if r := a.do("GET", "/api/health", nil, "Cookie", c); r.status != want || r.body["services"] != nil || r.body["work"] != nil {
			t.Fatalf("%s: want %d, got %d %v", who, want, r.status, r.body)
		}
		if r := a.do("POST", "/api/health/grades", nil, "Cookie", c); r.status != want {
			t.Fatalf("%s grades: want %d, got %d %v", who, want, r.status, r.body)
		}
	}
	if len(a.ludus.Calls()) != calls {
		t.Fatalf("a refused read or action called Ludus: %v", a.ludus.Calls()[calls:])
	}
	if n := len(a.auditOf("access.denied")); n < 4 { // the signed-in ones
		t.Fatalf("denials audited: %d", n)
	}
	if n := len(a.auditOf("health.action")); n != 0 {
		t.Fatalf("%d refused actions audited as run", n)
	}
	services, work := a.health(admin)
	if workCount(work["Grading"], "failed") != 1 {
		t.Fatalf("a refused Grade again queued the grade: %v", work["Grading"])
	}
	for n, s := range states(services) {
		if s != "ok" {
			t.Fatalf("%s: %v", n, services[n])
		}
	}
}

// Each dependency or scope removed alone shows in its own row with its own state, refusals apart from outages, and
// comes back without a restart. Every other row
// stays ok. No answer of a dependency reaches the page: only the step that failed and its status.
func TestEachRemovedDependencyShowsAloneAndRecovers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	services, _ := a.health(admin)
	if engine := map[bool]string{false: "SQLite", true: "Postgres"}[a.pool.Postgres()]; services["Database"]["value"] != engine {
		t.Fatalf("the database in use is not named: %v", services["Database"])
	}
	noTunnel := func(s tunnel.Status) func() { return func() { a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = &s }) } }
	working := func() { a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = nil }) }
	for _, tc := range []struct {
		name, service, state string
		remove, restore      func()
	}{
		{"Ludus key not admin", "Ludus", "degraded", func() { a.ludus.SetAdmin(false) }, func() { a.ludus.SetAdmin(true) }},
		{"Ludus fails its version check", "Ludus", "down",
			func() { a.ludus.FailTimes("GET", "/api/v2/", "", 1) }, func() {}},
		{"Ludus refuses the key at its version check", "Ludus", "degraded",
			func() { a.ludus.RefuseOnce("GET", "/api/v2/", "") }, func() {}},
		{"Ludus fails its key check", "Ludus", "down",
			func() { a.ludus.FailTimes("GET", "/api/v2/user", "", 1) }, func() {}},
		{"Ludus refuses the key", "Ludus", "degraded",
			func() { a.ludus.RefuseOnce("GET", "/api/v2/user", "") }, func() {}},
		{"the tunnel is not set up", "Tunnel into Ranges", "down", noTunnel(tunnel.Status{Err: errors.New("Ludus is away")}), working},
		{"the tunnel never connected", "Tunnel into Ranges", "down", noTunnel(tunnel.Status{Endpoint: "192.0.2.10:51820"}), working},
		{"the tunnel went down", "Tunnel into Ranges", "down",
			noTunnel(tunnel.Status{Endpoint: "192.0.2.10:51820", Handshake: time.Now().Add(-4 * time.Minute)}), working},
		{"the tunnel just went silent", "Tunnel into Ranges", "down",
			noTunnel(tunnel.Status{Endpoint: "192.0.2.10:51820", Handshake: time.Now()}), working},
	} {
		tc.remove()
		services, raw := a.healthRead(admin)
		for n, s := range states(services) {
			switch {
			case n == tc.service && s != tc.state:
				t.Fatalf("%s: %s is %s, want %s: %v", tc.name, n, s, tc.state, services[n])
			case n != tc.service && s != "ok":
				t.Fatalf("%s: %s is %s: %v", tc.name, n, s, services[n])
			}
		}
		if r, _ := services[tc.service]["recovery"].(string); r == "" {
			t.Fatalf("%s: no recovery line: %v", tc.name, services[tc.service])
		}
		for _, secret := range []string{fakeludus.Key, "fake: failed"} {
			if strings.Contains(raw, secret) {
				t.Fatalf("%s: the page shows what a dependency answered (%q): %s", tc.name, secret, raw)
			}
		}
		tc.restore()
		services, _ = a.healthRead(admin)
		for n, s := range states(services) {
			if s != "ok" {
				t.Fatalf("%s restored: %s is %s: %v", tc.name, n, s, services[n])
			}
		}
	}
}

// The publisher site's listener shows on its own row when it fails, and is well again after a restart.
func TestALostDeliveryListenerShows(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	// The publisher site's listener cannot serve, as on a port already taken.
	// It is let go and taken again below: no other test's server is on this address, so none gets the port between.
	taken, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	if err := a.hosting.Serve(&http.Server{Addr: taken.Addr().String()}); err == nil {
		t.Fatal("served on a taken port")
	}
	services, _ := a.healthRead(admin)
	if s := services["Publisher hosting"]; s["state"] != "down" || !strings.Contains(s["detail"].(string), "listener") {
		t.Fatalf("a listener that stopped: %v", s)
	}
	for n, s := range states(services) {
		if n != "Publisher hosting" && s != "ok" {
			t.Fatalf("%s: %v", n, services[n])
		}
	}

	// The port is free again and Guildhall restarts, which makes publisher hosting anew from its settings, as
	// cmd/guildhall does: the listener serves on that port and the row is ok on the same installation.
	addr := taken.Addr().String()
	taken.Close()
	a.hosting = hosting.New(appURL, "")
	a.start()
	srv := &http.Server{Addr: addr, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})}
	go a.hosting.Serve(srv)
	t.Cleanup(func() { srv.Close() })
	eventually(t, "the publisher site answers", func() bool {
		res, err := http.Get("http://" + addr + "/")
		if err == nil {
			res.Body.Close()
		}
		return err == nil
	})
	if services, _ := a.healthRead(admin); services["Publisher hosting"]["state"] != "ok" {
		t.Fatalf("after the restart: %v", services["Publisher hosting"])
	}
}

// A service that cannot work is down on its own row, and the others stay ok.
func TestABlockedServiceIsDownAlone(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.hosting = hosting.New(appURL, appURL)
	a.start()
	services, _ := a.health(a.adminCookie())
	if s := services["Publisher hosting"]; s["state"] != "down" || !strings.Contains(s["detail"].(string), "own address") {
		t.Fatalf("a publisher site on Guildhall's own origin: %v", s)
	}
	for _, n := range []string{"Database", "Ludus", "Tunnel into Ranges"} {
		if services[n]["state"] != "ok" {
			t.Fatalf("%s: %v", n, services[n])
		}
	}

	c := newApp(t, func(cfg *ludus.Config) { cfg.URL = "https://127.0.0.1:1" })
	if services, _ := c.health(c.adminCookie()); services["Ludus"]["state"] != "down" {
		t.Fatalf("unreachable Ludus: %v", services["Ludus"])
	}
}

// A dependency that hangs cannot hold the page: each check has its own deadline.
func TestAHungDependencyDoesNotHoldServiceHealth(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.rg.Stop(context.Background()) // no worker asks Ludus meanwhile
	_, release := a.ludus.HoldRequest("GET", "/api/v2/")
	defer release()
	start := time.Now()
	services, _ := a.health(admin)
	if took := time.Since(start); took > 6*time.Second {
		t.Fatalf("health took %s", took)
	}
	if services["Ludus"]["state"] != "down" {
		t.Fatalf("hung Ludus: %v", services["Ludus"])
	}
	if services["Database"]["state"] != "ok" {
		t.Fatalf("others: %v", states(services))
	}
}

// A database that stalls the sign-in check cannot hold the page either: the whole read, the check included, has a
// deadline, after which it answers a generic 503 and probes nothing.
func TestAStalledSignInCheckCannotHoldServiceHealth(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	calls := len(a.ludus.Calls())
	reached, release := a.holdQuery("GetSessionPerson")
	start := time.Now()
	done := make(chan resp, 1)
	go func() { done <- a.do("GET", "/api/health", nil, "Cookie", admin) }()
	<-reached
	r := <-done
	if took := time.Since(start); r.status != 503 || r.body["code"] != "health_timeout" || r.body["services"] != nil || took > 7*time.Second {
		t.Fatalf("health with the sign-in check stalled: %d %v after %s", r.status, r.body, took)
	}
	release()
	time.Sleep(300 * time.Millisecond) // the stalled read has its answer now, and must not go on to probe: only time shows
	if len(a.ludus.Calls()) != calls {
		t.Fatal("a read that ran out of time probed the services")
	}
	if services, _ := a.healthRead(admin); services["Database"]["state"] != "ok" {
		t.Fatalf("a fresh read: %v", services["Database"])
	}
}

// workCount is one work row's total by name.
func workCount(row map[string]any, name string) float64 {
	for _, c := range row["counts"].([]any) {
		if c := c.(map[string]any); c["name"] == name {
			return c["value"].(float64)
		}
	}
	panic("no count " + name)
}

var workNames = []string{"Job queue", "Grading"}

// The Work rows are read quiet on a quiet install, and name nobody and no Course.
func TestWorkIsTotalsOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.flagsReady(admin, trainee)
	a.graded(trainee, "flags", nil)
	_, work := a.health(admin)
	if got := slices.Sorted(maps.Keys(work)); !slices.Equal(got, slices.Sorted(slices.Values(workNames))) {
		t.Fatalf("work rows: %v", got)
	}
	for n, w := range work {
		if w["state"] != "ok" {
			t.Fatalf("%s on a quiet install: %v", n, w)
		}
	}
	_, raw := a.healthRead(admin)
	for _, s := range []string{"trainee@example.com", adminEmail, "flags"} {
		if strings.Contains(raw, s) {
			t.Fatalf("health names %q: %s", s, raw)
		}
	}
}

// A grade that failed for good shows as failed, with the Job queue's wait before it; the Admin's Grade again puts it
// back, it is graded once, and a second Grade again finds nothing.
func TestAFailedGradeIsShownAndGradedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	root := a.flagsReady(admin, trainee)
	right := map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}
	l := a.rangeLaunch(trainee, "flags", "one", "")
	a.rg.Stop(context.Background()) // no worker takes the grade
	if r := a.submitOn(trainee, l, newAction(), right); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	var work map[string]map[string]any
	eventually(t, "a job that waits for a second", func() bool {
		_, work = a.health(admin)
		q := work["Job queue"]
		return workCount(q, "waiting") >= 1 && q["oldestSeconds"].(float64) >= 1
	})
	if g := work["Grading"]; workCount(g, "waiting") != 1 || workCount(g, "failed") != 0 {
		t.Fatalf("grading: %v", g)
	}
	mend := a.failQuery("GradeAttempt", "no grade for you")
	a.sql("UPDATE jobs SET attempts = $1 WHERE kind = 'grade'", jobs.Tries-1) // setup only: all its tries but one failed
	a.start()
	eventually(t, "the last try failed", func() bool { return len(a.jobs("grade")) == 0 })
	mend()
	if at, _ := a.launchRead(trainee, l).body["attempt"].(map[string]any); at == nil || at["gradedAt"] != nil {
		t.Fatalf("the Attempt after it: %v", at)
	}
	_, work = a.health(admin)
	g := work["Grading"]
	if workCount(g, "failed") != 1 || workCount(g, "waiting") != 0 || g["state"] != "degraded" || g["action"] != "grades" {
		t.Fatalf("grading after the failure: %v", g)
	}
	trainee2 := a.addPerson("other@example.com", false, false)
	if r := a.do("POST", "/api/health/grades", nil, "Cookie", trainee2); r.status != 403 {
		t.Fatalf("Trainee: %d", r.status)
	}
	if r := a.do("POST", "/api/health/nothing", nil, "Cookie", admin); r.status != 404 {
		t.Fatalf("unknown action: %d", r.status)
	}
	if r := a.do("POST", "/api/health/grades", nil, "Cookie", admin); r.status != 200 || r.body["queued"] != 1.0 {
		t.Fatalf("grade again: %d %v", r.status, r.body)
	}
	eventually(t, "graded", func() bool {
		at, _ := a.launchRead(trainee, l).body["attempt"].(map[string]any)
		return at != nil && at["gradedAt"] != nil && at["passed"] == true
	})
	if r := a.do("POST", "/api/health/grades", nil, "Cookie", admin); r.status != 200 || r.body["queued"] != 0.0 {
		t.Fatalf("grade again with nothing failed: %d %v", r.status, r.body)
	}
	if _, work := a.health(admin); workCount(work["Grading"], "failed") != 0 || a.xp(trainee) != 10 {
		t.Fatalf("after: %v, XP %v", work["Grading"], a.xp(trainee))
	}
	if n := len(a.auditOf("health.action")); n != 2 {
		t.Fatalf("%d health.action events", n)
	}
}

// actionsAudited counts the audited health.action events of action.
func (a *app) actionsAudited(action string) int {
	n := 0
	for _, l := range a.auditOf("health.action") {
		if l["recovery"] == action {
			n++
		}
	}
	return n
}

// run runs a recovery action as cookie and returns how many jobs it queued.
func (a *app) run(cookie, action string) float64 {
	a.t.Helper()
	r := a.do("POST", "/api/health/"+action, nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("%s: %d %v", action, r.status, r.body)
	}
	return r.body["queued"].(float64)
}

// Two Grade agains at once queue one grade of a failed Attempt between them, and one while that grade is live queues
// none: the Attempt's state Checks run on its Range VM once, and it is graded once.
func TestGradeAgainAtOnceRunsTheChecksOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "states", stateCourse())
	a.deployedUnit(trainee, "guildhallp2", "states")
	a.rg.Stop(context.Background()) // no worker takes the grade
	if r := a.submitUnit(trainee, "states", "one", nil); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	a.sql("DELETE FROM jobs WHERE kind = 'grade'") // setup only: its retries ran out
	var ran int
	a.vm.Set(func(vm *fakevm.VM) { ran = len(vm.Ran) })
	queued := make(chan float64, 2)
	for range 2 {
		go func() { queued <- a.run(admin, "grades") }()
	}
	if n := <-queued + <-queued; n != 1 {
		t.Fatalf("two Grade agains at once queued %v", n)
	}
	if q := a.run(admin, "grades"); q != 0 {
		t.Fatalf("Grade again while the grade is live queued %v", q)
	}
	a.start() // the workers run again
	eventually(t, "graded", func() bool {
		for _, x := range a.unit(trainee, "states")["attempts"].([]any) {
			if x.(map[string]any)["gradedAt"] != nil {
				return true
			}
		}
		return false
	})
	a.worked() // a second grade has run by now
	var runs int
	a.vm.Set(func(vm *fakevm.VM) {
		for _, c := range vm.Ran[ran:] {
			if strings.Contains(c, "systemctl is-active ssh") {
				runs++
			}
		}
	})
	if runs != 1 {
		t.Fatalf("the Check ran %d times", runs)
	}
	if _, work := a.health(admin); workCount(work["Grading"], "failed") != 0 || workCount(work["Grading"], "waiting") != 0 {
		t.Fatalf("grading after: %v", work["Grading"])
	}
	if n := a.actionsAudited("grades"); n != 3 {
		t.Fatalf("%d Grade agains audited", n)
	}
}

// A job whose time has come waits, and its age drives the five-minute warning; one scheduled for later does not wait yet.
func TestAnOverdueScheduledJobWaits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.rg.Stop(context.Background()) // no worker or scheduler runs
	waiting := func() (float64, float64, any) {
		_, work := a.health(admin)
		q := work["Job queue"]
		return workCount(q, "waiting"), q["oldestSeconds"].(float64), q["state"]
	}
	// Setup only: a job due later, and one due six minutes ago, each of a Range that is gone.
	insert := func(target int, in time.Duration) {
		a.sql("INSERT INTO jobs (kind, target, run_at) VALUES ('range', $1, $2)", target, db.At(time.Now().Add(in)))
	}
	n0, _, _ := waiting() // with no worker, nothing changes this but the inserts
	insert(998, time.Hour)
	if n, oldest, state := waiting(); n != n0 || oldest >= 300 || state != "ok" {
		t.Fatalf("a job scheduled for later: %v waiting (was %v), oldest %vs, %v", n, n0, oldest, state)
	}
	insert(999, -6*time.Minute)
	n, oldest, state := waiting()
	if n != n0+1 || oldest < 360 || state != "degraded" {
		t.Fatalf("an overdue scheduled job: %v waiting (was %v), oldest %vs, %v", n, n0, oldest, state)
	}
	a.start() // work resumes
	eventually(t, "the overdue job taken", func() bool {
		_, oldest, state := waiting()
		return oldest < 300 && state == "ok"
	})
}

// A renewed certificate Guildhall refuses shows on a row of its own, which says when the one in use ends, and is well again
// once a good pair is there. Without HTTPS of its own Guildhall has no such row (healthRead).
func TestARefusedCertificateShowsAndRecovers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	cert, key := certificate(t, until)
	put := func(cert, key []byte) {
		for path, b := range map[string][]byte{certFile: cert, keyFile: key} {
			if err := os.WriteFile(path, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	put(cert, key)
	pair, err := certs.Open(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	a := newUnstartedApp(t)
	a.cert = pair
	a.start()
	go pair.Watch(t.Context(), 20*time.Millisecond, slog.New(slog.DiscardHandler))
	admin := a.adminCookie()
	shows := func(state, says string) (row map[string]any) {
		t.Helper()
		eventually(t, "the certificate's row is "+state, func() bool {
			services, _ := a.health(admin)
			row = services["HTTPS certificate"]
			return row["state"] == state && strings.Contains(row["detail"].(string), says)
		})
		return row
	}
	if row := shows("ok", until.Format(time.RFC3339)); row["value"] != "until "+until.Format(time.RFC3339) {
		t.Fatalf("expiry must include the time zone: %v", row)
	}
	other, otherKey := certificate(t, until.Add(time.Hour))
	put(other, key)
	// A look between the two writes, or within one, is refused for another reason first.
	row := shows("degraded", "does not match")
	if detail := row["detail"].(string); !strings.Contains(detail, until.Format(time.RFC3339)) || row["recovery"] == nil || row["recovery"] == "" {
		t.Fatalf("a key of another certificate: %v", row)
	}
	put(other, otherKey)
	shows("ok", until.Add(time.Hour).Format(time.RFC3339))
}

// Browsers refuse both ports when the certificate loaded at startup is outside its validity dates.
func TestAnExpiredCertificateIsDown(t *testing.T) {
	t.Parallel()
	checkCertificateDown(t, time.Now().Add(-time.Minute), "expired")
}

func TestAFutureCertificateIsDown(t *testing.T) {
	t.Parallel()
	checkCertificateDown(t, time.Now().Add(25*time.Hour), "not valid yet")
}

func checkCertificateDown(t *testing.T, until time.Time, reason string) {
	t.Helper()
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	cert, key := certificate(t, until)
	for path, b := range map[string][]byte{certFile: cert, keyFile: key} {
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pair, err := certs.Open(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	a := newUnstartedApp(t)
	a.cert = pair
	a.start()
	services, _ := a.health(a.adminCookie())
	if row := services["HTTPS certificate"]; row["state"] != "down" || row["value"] != reason {
		t.Fatalf("want certificate down (%s), got %v", reason, row)
	}
}

// certificate is a new certificate and its key, as PEM, valid until then.
func certificate(t *testing.T, until time.Time) (cert, key []byte) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: until.Add(-24 * time.Hour), NotAfter: until}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b})
}
