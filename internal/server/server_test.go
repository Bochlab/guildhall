package server_test

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
	_ "unsafe" // for go:linkname

	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/certs"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/grader"
	"github.com/Bochlab/guildhall/internal/hosting"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/lms"
	"github.com/Bochlab/guildhall/internal/lrs"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
	"github.com/Bochlab/guildhall/internal/ranges"
	"github.com/Bochlab/guildhall/internal/server"
	"github.com/Bochlab/guildhall/internal/source"
)

// Tests drive the HTTP JSON API the way a browser does. The database is a SQLite file of each app's own, or with
// GUILDHALL_TEST_DATABASE_URL a database of its own on that Postgres (scripts/test.sh go-postgres).

// adminURL is the Postgres to make test databases on, and admin the connection that does; empty and nil on SQLite.
var (
	adminURL = os.Getenv("GUILDHALL_TEST_DATABASE_URL")
	admin    *sql.DB
)

// appSlots is how many root tests hold an app at once; their other parallel tests wait in newUnstartedApp. With the few
// connections an app has, a run stays well under a Postgres's 100.
const appSlots = 8

var slots = struct {
	sync.Mutex
	free chan struct{}
	held map[string]int // apps per root test, which holds one slot for all of them
}{free: make(chan struct{}, appSlots), held: map[string]int{}}

// takeSlot waits for one of the appSlots, once per root test, so its subtests and a second app share its slot
// instead of waiting for one that it holds itself; the returned func gives it back after the test's last app.
func takeSlot(t *testing.T) func() {
	root, _, _ := strings.Cut(t.Name(), "/")
	slots.Lock()
	if slots.held[root] == 0 {
		slots.Unlock()
		slots.free <- struct{}{}
		slots.Lock()
		if slots.held[root] > 0 { // another subtest took it meanwhile
			<-slots.free
		}
	}
	slots.held[root]++
	slots.Unlock()
	return func() {
		slots.Lock()
		defer slots.Unlock()
		if slots.held[root]--; slots.held[root] == 0 {
			delete(slots.held, root)
			<-slots.free
		}
	}
}

// The cost of a password hash. These tests sign in thousands of times, and at the real cost that was a third of their
// work. Linked by name, so that nothing in Guildhall offers to lower it. internal/identity tests the real cost.
var (
	//go:linkname argonMemory github.com/Bochlab/guildhall/internal/identity.argonMemory
	argonMemory uint32
	//go:linkname argonTime github.com/Bochlab/guildhall/internal/identity.argonTime
	argonTime uint32
)

func TestMain(m *testing.M) {
	if os.Getenv("GUILDHALL_TEST_SLOW_WRITE") == "" { // which looks for a hash inside a write
		argonMemory, argonTime = 64, 1
	}
	// Closing any httptest server also closes the idle connections of http.DefaultTransport, which the parallel tests share:
	// a POST that has just taken one up fails. Without the method in sight, httptest leaves them alone.
	http.DefaultTransport = struct{ http.RoundTripper }{http.DefaultTransport}
	drop, err := makeTemplate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "make the template database:", err)
		os.Exit(1)
	}
	code := m.Run()
	for _, err := range drop() {
		if err != nil { // a database left behind on the server is a failed run
			fmt.Fprintln(os.Stderr, "drop a test database:", err)
			code = max(code, 1)
		}
	}
	os.Exit(code)
}

// drops takes the name of each test database once its app has stopped and closed its pool. One connection drops
// them in turn, off the tests' path: each DROP DATABASE waits for a checkpoint. dropped returns what failed.
var (
	drops   = make(chan string, 1024)
	dropped = make(chan []error, 1)
)

func dropAll() {
	var errs []error
	for name := range drops {
		if _, err := admin.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	dropped <- errs
}

// template is a database migrated once per test binary, which each app copies: the SQLite file, or the name of a
// Postgres database unique to this process, so test runs sharing one Postgres do not collide.
var template string

func makeTemplate() (drop func() []error, err error) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "guildhall-template-")
	if err != nil {
		return nil, err
	}
	url := ""
	if adminURL != "" {
		if admin, err = sql.Open("pgx", adminURL); err != nil {
			return nil, err
		}
		admin.SetMaxOpenConns(2)
		template = "tmpl_" + strings.ToLower(rand.Text())
		if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+template); err != nil {
			return nil, err
		}
		url = databaseURL(template)
	}
	pool, err := db.Open(ctx, url, dir)
	if err != nil {
		return nil, err
	}
	err = pool.Migrate(ctx)
	pool.Close() // a copy needs no one connected to the template
	if err != nil {
		return nil, err
	}
	if adminURL == "" {
		template = filepath.Join(dir, db.FileName)
		return func() []error { return []error{os.RemoveAll(dir)} }, nil
	}
	go dropAll()
	return func() []error {
		defer admin.Close()
		close(drops)
		errs := append(<-dropped, os.RemoveAll(dir))
		_, err := admin.ExecContext(ctx, "DROP DATABASE "+template+" WITH (FORCE)")
		return append(errs, err)
	}, nil
}

// databaseURL is the URL of the database name beside adminURL.
func databaseURL(name string) string {
	u, err := url.Parse(adminURL)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + name
	return u.String()
}

// app is one Guildhall server on its own fresh database, talking to its own fake Ludus.
type app struct {
	second    bool           // someone else approves a release: secondPerson
	lrsRoots  *x509.CertPool // whom the copy to another LRS trusts; nil is the system's
	lrsDial   lrs.Dial       // and how it connects; nil is Guildhall's own
	stopCopy  func()
	stopLMS   func()
	handler   http.Handler                                                               // what url serves
	dialLMS   func(private bool) func(context.Context, string, string) (net.Conn, error) // nil is Guildhall's own
	letGrades func()                                                                     // ends holdGrades
	t         *testing.T
	url       string
	logs      *syncBuffer
	pool      *db.DB
	// launchers maps each publisher launch's handoff to the login that launched it (deliver).
	launchers sync.Map
	// proc is the running process's own connections, which kill cuts (newProcess); nil is pool.
	proc *db.DB
	kill func()
	// dbURL is DATABASE_URL: empty is the SQLite file in dataDir.
	dbURL string
	setup int // how many calls the fake Ludus had when a crash test's setup was done (unitReady)
	ludus *fakeludus.Server
	cfg   ludus.Config
	// dataDir is GUILDHALL_DATA_DIR: the first-Admin setup file is there.
	dataDir string
	// auditKeep is how many audit events are kept; 0 is the default.
	auditKeep int64
	oidc      *identity.OIDCConfig // OIDC_*; nil is off
	// reserved is GUILDHALL_RESERVED_NETWORKS.
	reserved string
	content  string                                                                    // a folder of content, as an Author keeps one
	git      func(context.Context, source.Remote) (source.Commit, source.Files, error) // answers for a linked repository
	cat      *catalog.Catalog
	rg       *ranges.Ranges // the running job worker; a restart stops it
	offset   atomic.Int64   // how far Guildhall's clock is ahead of real time, in nanoseconds
	// loginOffset is how far the clock logins and sign-in limits are measured on is ahead of real time. It is kept apart
	// from offset so tests that move Range time on by days keep their logins; later moves both.
	loginOffset  atomic.Int64
	ui           fs.FS                  // the built UI; nil is a stub page
	listen       string                 // the host:port browsers reach listener at, as http://; empty is appURL
	listener     net.Listener           // where to serve; nil is any free port
	vm           *fakevm.VM             // the one Range VM every grader connection reaches, and the tunnel to it
	queries      *queryCount            // the named queries Guildhall has sent the database
	graderFS     fs.FS                  // where Guildhall's grader role comes from; nil is this build's own (grader.Role)
	signInLimits *identity.SignInLimits // nil is the defaults
	proxies      string                 // GUILDHALL_TRUSTED_PROXIES
	// publishing runs in each sweep as it writes the Ranges made outside Guildhall, holding the setting; nil is nothing.
	publishing func()
	hosting    *hosting.Hosting // the publisher site; newUnstartedApp sets it as Guildhall does by default
	cert       *certs.Pair      // the certificate Guildhall serves HTTPS with; nil is none
	secret     string           // the key file's
	// fenced starts Guildhall as cmd/guildhall does with GUILDHALL_FENCED=true: no Ludus or OIDC call, no job.
	fenced bool // the settings newUnstartedApp made it from, as a restart makes it again
	// The publisher site, served when hosting is ready, on TLS when its origin is https: dclient reaches it whatever host
	// it asks, follows no redirect and keeps no cookie. deliveryListener, when set, is where it is served.
	delivery         *httptest.Server
	deliveryListener net.Listener
	handoffTTL       time.Duration // how long a publisher AU's handoff may be redeemed; 0 is the default
	dclient          *http.Client
	// sweep is how often the Lifetime sweep runs; 0 is every 50 ms.
	sweep time.Duration
	// poll is how long a Range's job waits before it asks Ludus again; 0 is 20 ms.
	poll time.Duration
	// streamIdle is how often a quiet event stream speaks; 0 is the default.
	streamIdle time.Duration
	// desktopCheck is how often an open remote desktop is looked at again; 0 is the default.
	desktopCheck time.Duration
	// desktopAnswer is how long its browser may take to answer; 0 is 20 seconds.
	desktopAnswer time.Duration
	// stall is how long a client may leave a connection standing; 0 is the default.
	stall time.Duration
	// callWait is how long a large request of an agent may take to arrive; 0 is the default.
	callWait time.Duration
	// timeout is how long one run of a Range's job may take; 0 is the default.
	timeout time.Duration
}

// queryCount counts the queries sent to the database by their sqlc name.
type queryCount struct {
	mu          sync.Mutex
	n           map[string]int
	holds       map[string]queryHold  // the next query of each name waits here once
	fails       map[string]*queryFail // and each one of these names fails
	writes      int                   // write transactions, and writes outside one
	waiting     int                   // writes waiting for the one under way
	waitingHTTP atomic.Int64          // of those, only HTTP requests, so a sweep cannot stand in for one
	after       string                // the hold or failure of the next commit
	takes       map[string]int        // tries for each claim, by its name
	stuck       bool                  // a test holds up a write on purpose: none is too slow
}

// queryHold is one held query: reached closes when it is about to run, and it runs once release closes.
type queryHold struct{ reached, release chan struct{} }

// queryFail fails the nth query of a name, or with nth 0 every one.
type queryFail struct {
	err    error
	nth, n int
}

// slowWrite is how long a write transaction of a test may last: one that hashes, reads a file or waits on Ludus shows.
// GUILDHALL_TEST_SLOW_WRITE asks for less than what a busy machine needs.
var slowWrite = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("GUILDHALL_TEST_SLOW_WRITE")); err == nil {
		return d
	}
	return 3 * time.Second
}()

// hook is DB.Hook for one process: it counts, holds and fails queries, and once dead is closed it fails them all.
func (a *app) hook(dead <-chan struct{}) func(context.Context, string) error {
	c := a.queries
	var began time.Time // of the write transaction under way, only ever one
	var names []string
	waited := false
	return func(ctx context.Context, query string) error {
		select {
		case <-dead:
			return errKilled
		default:
		}
		name, ok := strings.CutPrefix(query, "-- name: ")
		name, _, _ = strings.Cut(name, " ")
		c.mu.Lock()
		switch {
		case ok:
			c.n[name]++
			if !began.IsZero() {
				names = append(names, name)
			}
			after := "commit after " + name
			if _, ok := c.holds[after]; ok || c.fails[after] != nil {
				c.after = after
			}
		case query == "commit" && c.after != "":
			name, c.after = c.after, ""
		case query == "turn":
			name = query
		case query == "waits":
			c.waiting++
			if ctx.Value(http.ServerContextKey) != nil {
				c.waitingHTTP.Add(1)
			}
		case query == "waited":
			c.waiting--
			if ctx.Value(http.ServerContextKey) != nil {
				c.waitingHTTP.Add(-1)
			}
		case strings.HasPrefix(query, "claim "):
			c.takes[strings.TrimPrefix(query, "claim ")]++
			name = query
		default:
			name = ""
		}
		if query == "begin" || began.IsZero() && name != "" && !readsOnly(query) {
			c.writes++
		}
		switch took := time.Since(began); {
		case query == "begin":
			began, names, waited = time.Now(), nil, false
		case query == "commit" || query == "rollback":
			if !waited && !c.stuck && !began.IsZero() && took > slowWrite {
				a.t.Errorf("a write transaction took %v: %v", took, names)
			}
			began = time.Time{}
		}
		h, held := c.holds[name]
		if held {
			delete(c.holds, name)
			waited = true
		}
		var err error
		if f := c.fails[name]; f != nil {
			if f.n++; f.nth == 0 || f.nth == f.n {
				err = f.err
			}
		}
		c.mu.Unlock()
		if held {
			close(h.reached)
			select {
			case <-h.release:
			case <-dead:
				return errKilled
			}
		}
		return err
	}
}

// readsOnly reports whether a named query, or an event of the hook, changes nothing.
func readsOnly(query string) bool {
	_, sql, named := strings.Cut(query, "\n")
	return !named || strings.HasPrefix(sql, "SELECT") || strings.HasPrefix(sql, "WITH") || strings.HasPrefix(sql, "--") && readsOnly(sql)
}

var errKilled = errors.New("the process was killed")

// failQuery makes every query named name fail with an error that says why, until the returned func.
func (a *app) failQuery(name, why string) (stop func()) { return a.failNth(0, name, why) }

// failNth fails the nth query named name from now on, and no other.
func (a *app) failNth(nth int, name, why string) (stop func()) {
	a.known(name)
	a.queries.mu.Lock()
	defer a.queries.mu.Unlock()
	a.queries.fails[name] = &queryFail{err: errors.New(why), nth: nth}
	return func() {
		a.queries.mu.Lock()
		defer a.queries.mu.Unlock()
		delete(a.queries.fails, name)
	}
}

// holdQuery makes the next query named name wait before it runs ("commit after X": the commit of the transaction
// that ran X; "turn": the next write transaction, before it waits for the one under way; "claim X": the next try
// for that claim, which writes nothing). It returns a channel closed once that query is
// waiting, and release, which lets it run (also at the end of the test).
func (a *app) holdQuery(name string) (<-chan struct{}, func()) {
	a.known(name)
	h := queryHold{reached: make(chan struct{}), release: make(chan struct{})}
	a.queries.mu.Lock()
	a.queries.holds[name] = h
	a.queries.mu.Unlock()
	var once sync.Once
	release := func() { once.Do(func() { close(h.release) }) }
	a.t.Cleanup(release)
	return h.reached, release
}

// known fails the test when name names no query: it would wait for ever.
func (a *app) known(name string) {
	a.t.Helper()
	query := strings.TrimPrefix(name, "commit after ")
	if _, ok := reflect.TypeFor[*db.Queries]().MethodByName(query); !ok && name != "turn" && !strings.HasPrefix(name, "claim ") {
		a.t.Fatalf("no query is named %q", query)
	}
}

// take returns the counts so far and starts again from zero.
func (c *queryCount) take() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.n
	c.n = map[string]int{}
	return n
}

// waiting is how many writes wait for the one under way.
func (a *app) waiting() int {
	a.queries.mu.Lock()
	defer a.queries.mu.Unlock()
	return a.queries.waiting
}

// waitForWriter waits until a write transaction waits for the one under way.
func (a *app) waitForWriter() {
	a.t.Helper()
	eventually(a.t, "a write waits for the one under way", func() bool { return a.waiting() > 0 })
}

// waitForClaimWaiter waits, at most ten seconds, until someone tries for a claim that is held (db.Claim).
func (a *app) waitForClaimWaiter(name string) {
	a.t.Helper()
	tries := a.triesFor(name)
	eventually(a.t, "someone waits for the claim "+name, func() bool { return tries() > 0 })
}

// triesFor returns a func that counts the tries for a claim since this call.
func (a *app) triesFor(name string) func() int {
	tries := func() int {
		a.queries.mu.Lock()
		defer a.queries.mu.Unlock()
		return a.queries.takes[name]
	}
	was := tries()
	return func() int { return tries() - was }
}

// rounds waits until work that runs again and again, a sweep or a waiting job, has begun a round after this call and ended
// it. query is one that each round asks once or twice: the first two may be of the round under way, the next two are of
// a whole one, and the fifth says that it ended.
func (a *app) rounds(query string) {
	a.t.Helper()
	a.known(query)
	was := a.ran(query)
	eventually(a.t, "five more of "+query, func() bool { return a.ran(query) >= was+5 })
}

// The query that each round of a sweep asks, for rounds.
const (
	lifetimeSweep = "AnyLook"          // Range Lifetimes, and what is left of a test run
	lmsSweep      = "LMSSessionsToEnd" // launches from other LMSs
	recordsCopy   = "GetCopy"          // the copy to another LRS
)

// worked waits until every job asked for before this call has run. A job is there from the transaction that asks for it, and
// once it ran it is gone or put off to later.
func (a *app) worked() {
	a.t.Helper()
	eventually(a.t, "no job is due", func() bool {
		return a.count("SELECT count(*) FROM jobs WHERE run_at <= $1", db.At(time.Now())) == 0
	})
}

// openDB opens the app's database for one process, which kill ends as kill -9 would: nothing it does reaches the
// database any more, and what it was writing is undone.
func (a *app) openDB() (pool *db.DB, kill func()) {
	a.t.Helper()
	pool, err := db.Open(context.Background(), a.dbURL, a.dataDir)
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(pool.Close)
	dead := make(chan struct{})
	pool.Hook = a.hook(dead)
	return pool, sync.OnceFunc(func() { close(dead) })
}

// newProcess gives the process the next start makes a database connection of its own, which kill then ends.
func (a *app) newProcess() {
	a.t.Helper()
	pool, kill := a.openDB()
	a.proc = pool
	a.kill = func() {
		kill()
		a.rg = nil // the next start has no old process to stop
	}
}

// restart starts Guildhall again after kill.
func (a *app) restart() {
	a.t.Helper()
	a.newProcess()
	a.start()
}

func checkFixture(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("prepare fixture: %v", err)
	}
}

// newApp starts Guildhall; opts change its Ludus settings, as the LUDUS_* variables would.
func newApp(t *testing.T, opts ...func(*ludus.Config)) *app {
	t.Helper()
	a := newUnstartedApp(t)
	for _, o := range opts {
		o(&a.cfg)
	}
	a.start()
	return a
}

// newUnstartedApp is newApp before its first start, so a test can prepare the fake Ludus.
func newUnstartedApp(t *testing.T) *app {
	t.Helper()
	ctx := context.Background()
	t.Cleanup(takeSlot(t)) // registered first, so it runs last: after the workers stop, the pool closes, and the database is dropped
	fake := fakeludus.New(t)
	a := &app{t: t, logs: &syncBuffer{}, ludus: fake, secret: "a key file of thirty-two characters.", cfg: ludus.Config{URL: fake.URL, APIKey: fakeludus.Key}, content: t.TempDir(), dataDir: t.TempDir(), vm: fakevm.New(t),
		queries: &queryCount{n: map[string]int{}, takes: map[string]int{}, holds: map[string]queryHold{}, fails: map[string]*queryFail{}}}
	if admin != nil {
		name := "t_" + strings.ToLower(rand.Text())
		if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name+" TEMPLATE "+template); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { drops <- name }) // runs after the app's workers stop and its pool closes
		a.dbURL = databaseURL(name)
	} else {
		b, err := os.ReadFile(template)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a.dataDir, db.FileName), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.pool, _ = a.openDB()
	a.hosting = hosting.New(appURL, "")
	a.confirmLudus()
	copyStarter(t, a.content)
	a.secondPerson(false)
	return a
}

// confirmLudus records that an Admin confirmed the fake's certificate, and that Guildhall's Ranges are on that server.
func (a *app) confirmLudus() {
	a.t.Helper()
	a.sql("UPDATE ludus_connection SET trusted = $1, seen = $1, server = $2, server_url = $3", a.ludus.Fingerprint(), fakeludus.WireGuardServer, a.ludus.URL)
}

// start runs a fresh Guildhall process on the app's database; calling it again is a restart.
func (a *app) start() {
	a.t.Helper()
	ctx := context.Background()
	pool := cmp.Or(a.proc, a.pool)
	log := slog.New(slog.NewJSONHandler(a.logs, nil))
	id, err := identity.New(ctx, pool, bytes.Repeat([]byte("k"), 32))
	if err != nil {
		a.t.Fatal(err)
	}
	if _, err := id.UseSetupFile(ctx, a.setupFile(), log); err != nil { // as cmd/guildhall does
		a.t.Fatal(err)
	}
	id.UseClock(func() time.Time { return time.Now().Add(time.Duration(a.loginOffset.Load())) })
	if a.signInLimits != nil {
		id.LimitSignIn(*a.signInLimits)
	}
	ui, publicURL := a.ui, appURL
	if a.listen != "" {
		publicURL = "http://" + a.listen
	}
	if a.oidc != nil && !a.fenced {
		cfg := *a.oidc
		cfg.RedirectURL = publicURL + "/api/oidc/callback"
		if err := id.UseOIDC(cfg); err != nil {
			a.t.Fatal(err)
		}
	}
	lcfg := a.cfg
	lcfg.Fenced = a.fenced
	lcfg.Secret = []byte(a.secret)
	lc, err := ludus.New(ctx, lcfg, pool, log)
	if err != nil {
		a.t.Fatal(err)
	}
	reserved, err := ludus.ParseNetworks(a.reserved)
	if err != nil {
		a.t.Fatal(err)
	}
	cat := catalog.New(pool, lc, []byte(a.secret))
	cat.GalaxyGet = galaxyFixture
	cat.Now = func() time.Time { return time.Now().Add(time.Duration(a.offset.Load())) }
	if a.git != nil {
		cat.Git = a.git
	}
	a.cat = cat
	if a.rg != nil {
		a.rg.Stop(ctx) // the old process stops, as on a restart
	}
	graderFS := a.graderFS
	if graderFS == nil {
		graderFS = grader.Role
	}
	grader, err := catalog.Grader(graderFS)
	if err != nil {
		a.t.Fatal(err)
	}
	sweep := a.sweep
	if sweep == 0 {
		sweep = 50 * time.Millisecond
	}
	launches := lms.New(pool, cat, lms.Config{Secret: []byte(a.secret), Dial: a.dialLMS, Sweep: sweep, Fenced: a.fenced,
		Now: func() time.Time { return time.Now().Add(time.Duration(a.offset.Load())) }}, log)
	a.rg, err = ranges.New(pool, lc, ranges.Config{Reserved: reserved, Secret: []byte(a.secret), Poll: cmp.Or(a.poll, 20*time.Millisecond), Sweep: sweep, Timeout: a.timeout,
		Now: func() time.Time { return time.Now().Add(time.Duration(a.offset.Load())) }, Grader: grader, Tunnel: a.vm, OutsidePublishing: a.publishing, Results: launches,
		Audit: audit.New(pool, a.auditKeep), Sweeps: append(id.Sweeps(), cat.Sweeps()...)}, log)
	if err != nil {
		a.t.Fatal(err)
	}
	rg := a.rg
	a.t.Cleanup(func() { rg.Stop(ctx) })
	if a.stopLMS != nil {
		a.stopLMS()
	}
	a.stopLMS = func() { launches.Stop(ctx) }
	a.t.Cleanup(a.stopLMS)
	if ui == nil {
		ui = fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Guildhall")}}
	}
	playback := server.Playback{Hosting: a.hosting, HandoffTTL: a.handoffTTL}
	records := lrs.New(a.pool, bytes.Repeat([]byte("k"), 32), a.lrsRoots, a.lrsDial, log)
	if a.stopCopy != nil {
		a.stopCopy() // the old process's
	}
	if !a.fenced {
		cctx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { records.Run(cctx, max(50*time.Millisecond, a.poll/2)); close(done) }()
		a.stopCopy = sync.OnceFunc(func() { stop(); <-done })
		a.t.Cleanup(a.stopCopy)
	}
	var delivery http.Handler
	opts := []server.Option{server.WithPlayback(playback), server.WithAudit(audit.New(pool, a.auditKeep)), server.WithDelivery(&delivery), server.WithLRS(records), server.WithLMS(launches), server.WithCertificate(a.cert)}
	if a.callWait != 0 {
		opts = append(opts, server.WithCallWait(a.callWait))
	}
	if a.streamIdle != 0 {
		opts = append(opts, server.WithStreamIdle(a.streamIdle))
	}
	if a.desktopCheck != 0 {
		opts = append(opts, server.WithDesktopCheck(a.desktopCheck, cmp.Or(a.desktopAnswer, 20*time.Second)))
	}
	h, err := server.New(id, lc, cat, a.rg, log, publicURL, ui, opts...)
	if err != nil {
		a.t.Fatal(err)
	}
	if !a.fenced { // as cmd/guildhall does: a fenced Guildhall runs no Range job
		a.rg.Start(ctx)
		launches.Start(ctx)
	}
	if playback.Hosting.Ready() {
		a.serveDelivery(delivery, playback.Hosting)
	}
	proxies, err := server.TrustedProxies(a.proxies)
	if err != nil {
		a.t.Fatal(err)
	}
	a.handler = h
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = server.HTTPServer("", server.Forwarded(h, proxies), cmp.Or(a.stall, server.Stall)) // as cmd/guildhall serves it
	if a.listener != nil {
		srv.Listener.Close()
		srv.Listener = a.listener
	}
	srv.Start()
	a.t.Cleanup(srv.Close)
	a.url = srv.URL
}

type resp struct {
	status int
	body   map[string]any
	header http.Header
}

func (a *app) do(method, path string, body any, headers ...string) resp {
	a.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, a.url+path, r)
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	out := resp{status: res.StatusCode, header: res.Header}
	json.NewDecoder(res.Body).Decode(&out.body)
	return out
}

// logLines returns the decoded JSON log lines whose msg is msg.
func (a *app) logLines(msg string) []map[string]any {
	var lines []map[string]any
	sc := bufio.NewScanner(strings.NewReader(a.logs.String()))
	for sc.Scan() {
		var l map[string]any
		if json.Unmarshal(sc.Bytes(), &l) == nil && l["msg"] == msg {
			lines = append(lines, l)
		}
	}
	return lines
}

// setupFile is the app's one-use first-Admin setup file, in its data dir.
func (a *app) setupFile() string { return filepath.Join(a.dataDir, "setup-token") }

// setupToken reads the setup token as an operator does, from the setup file.
func (a *app) setupToken() string {
	a.t.Helper()
	b, err := os.ReadFile(a.setupFile())
	if err != nil {
		a.t.Fatal("no setup file: ", err)
	}
	return strings.TrimSpace(string(b))
}

func (a *app) auditActions() []string {
	var acts []string
	for _, l := range a.logLines("audit") {
		acts = append(acts, l["action"].(string))
	}
	return acts
}

const (
	adminEmail = "admin@example.com"
	adminPass  = "correct horse battery"
)

// createAdmin makes the first Admin and leaves the rule of the second person as the test has it.
func (a *app) createAdmin() {
	a.t.Helper()
	if r := a.do("POST", "/api/setup", map[string]string{"token": a.setupToken(), "email": adminEmail, "password": adminPass}); r.status != 201 {
		a.t.Fatalf("setup: %d %v", r.status, r.body)
	}
	a.secondPerson(a.second)
}

func sessionCookie(t *testing.T, r resp) *http.Cookie {
	t.Helper()
	for _, c := range (&http.Response{Header: r.header}).Cookies() {
		if c.Name == "__Host-Http-guildhall_session" {
			return c
		}
	}
	t.Fatal("no session cookie set")
	return nil
}

func TestSetupCreatesTheFirstAdminOnlyOnceAndOnlyWithTheToken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	if r := a.do("GET", "/api/setup", nil); r.status != 200 || r.body["needed"] != true {
		t.Fatalf("setup status: %d %v", r.status, r.body)
	}
	token := a.setupToken()

	if r := a.do("POST", "/api/setup", map[string]string{"token": "wrong", "email": adminEmail, "password": adminPass}); r.status != 403 {
		t.Fatalf("wrong token: want 403, got %d", r.status)
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": token, "email": adminEmail, "password": "short"}); r.status != 400 {
		t.Fatalf("short password: want 400, got %d", r.status)
	}
	r := a.do("POST", "/api/setup", map[string]string{"token": token, "email": " Admin@Example.com ", "password": adminPass})
	if r.status != 201 || r.body["email"] != adminEmail || r.body["isAdmin"] != true {
		t.Fatalf("setup: %d %v", r.status, r.body)
	}

	if r := a.do("GET", "/api/setup", nil); r.body["needed"] != false {
		t.Fatalf("setup still needed after the first Admin: %v", r.body)
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": token, "email": "second@example.com", "password": adminPass}); r.status != 410 {
		t.Fatalf("second setup: want 410, got %d", r.status)
	}
	if got := a.auditActions(); !slices.Equal(got, []string{"setup.refused", "setup.first_admin"}) {
		t.Fatalf("audit lines: %v", got)
	}
}

func TestLoginAndLogout(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.createAdmin()

	if r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": "wrong password!"}); r.status != 401 {
		t.Fatalf("wrong password: want 401, got %d", r.status)
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "nobody@example.com", "password": adminPass}); r.status != 401 {
		t.Fatalf("unknown email: want 401, got %d", r.status)
	}
	r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	if r.status != 200 {
		t.Fatalf("login: %d %v", r.status, r.body)
	}
	c := sessionCookie(t, r)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie flags: HttpOnly=%v Secure=%v SameSite=%v", c.HttpOnly, c.Secure, c.SameSite)
	}
	cookie := "__Host-Http-guildhall_session=" + c.Value

	if r := a.do("GET", "/api/me", nil, "Cookie", cookie); r.status != 200 || r.body["email"] != adminEmail || r.body["isAdmin"] != true {
		t.Fatalf("me: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/logout", nil, "Cookie", cookie); r.status != 204 || sessionCookie(t, r).MaxAge >= 0 {
		t.Fatalf("logout: %d", r.status)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", cookie); r.status != 401 {
		t.Fatalf("me after logout: want 401, got %d", r.status)
	}
	if r := a.do("GET", "/api/me", nil); r.status != 401 {
		t.Fatalf("me without a cookie: want 401, got %d", r.status)
	}
	// Reads (GET /api/me, GET /api/setup) write no audit line; refused logins write login.refused.
	if got := a.auditActions(); !slices.Equal(got, []string{"setup.first_admin", "login.refused", "login.refused", "login", "logout"}) {
		t.Fatalf("audit lines: %v", got)
	}
}

func TestUIIsServedOnEveryClientRoute(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, path := range []string{"/", "/login", "/ranges"} {
		res, err := http.Get(a.url + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(string(body), "Guildhall") {
			t.Fatalf("GET %s: %d %q", path, res.StatusCode, body)
		}
	}
	if r := a.do("GET", "/api/nope", nil); r.status != 404 {
		t.Fatalf("unknown API path: want 404, got %d", r.status)
	}
}

func TestCrossOriginChangesAreRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.createAdmin()
	login := map[string]string{"email": adminEmail, "password": adminPass}

	if r := a.do("POST", "/api/login", login, "Sec-Fetch-Site", "cross-site"); r.status != 403 {
		t.Fatalf("cross-site login: want 403, got %d", r.status)
	}
	if r := a.do("POST", "/api/login", login, "Origin", "https://evil.example"); r.status != 403 {
		t.Fatalf("foreign Origin login: want 403, got %d", r.status)
	}
	r := a.do("POST", "/api/login", login, "Sec-Fetch-Site", "same-origin")
	if r.status != 200 {
		t.Fatalf("same-origin login: %d", r.status)
	}
	cookie := "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
	if r := a.do("POST", "/api/logout", nil, "Cookie", cookie, "Origin", "https://evil.example"); r.status != 403 {
		t.Fatalf("cross-origin logout: want 403, got %d", r.status)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", cookie); r.status != 200 {
		t.Fatalf("session ended by a refused logout: %d", r.status)
	}
	// A proxy may rewrite Host; the GUILDHALL_URL origin is still trusted.
	if r := a.do("POST", "/api/logout", nil, "Cookie", cookie, "Origin", "https://guildhall.example.com"); r.status != 204 {
		t.Fatalf("logout from GUILDHALL_URL origin: want 204, got %d", r.status)
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
