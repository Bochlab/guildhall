package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestLoad verifies notifications during concurrent changes and measures HTTP requests.
// Run it alone on each engine as described in docs/dev/testing.md.
//
//	GUILDHALL_LOAD=1 go test ./internal/server -run '^TestLoad$' -count=1 -v
func TestLoad(t *testing.T) {
	if os.Getenv("GUILDHALL_LOAD") == "" {
		t.Skip("a measurement: set GUILDHALL_LOAD=1")
	}
	const people, courses, classes, window = 300, 30, 10, 25 * time.Second
	a := newUnstartedApp(t)
	a.start()
	admin := a.adminCookie()
	a.approvedKali(admin)
	var ids []any
	for i := range courses {
		files := flagCourse()
		files["course.yml"] = strings.Replace(files["course.yml"], "title: Flags", fmt.Sprintf("title: Course %d", i), 1)
		ids = append(ids, a.publicCourse(admin, fmt.Sprintf("course-%d", i), files))
	}
	var in []any
	for i := range classes {
		in = append(in, a.newClass(admin, fmt.Sprintf("Class %d", i)).body["id"])
	}
	// Reuse the Admin's login. Signing in for each invite would end the login used for assignments and staff pages.
	learners := make([]string, 90)
	for i := range learners {
		learners[i] = a.addPersonAs(admin, loadEmail(i), false, false)
	}
	teachers := make([]string, 5)
	for i := range teachers {
		teachers[i] = a.addPersonAs(admin, fmt.Sprintf("t%d@example.com", i), false, true)
	}
	for i := len(learners); i < people; i++ {
		a.sql("INSERT INTO people (email, password_hash) VALUES ($1, '')", loadEmail(i))
	}
	for i, class := range in {
		a.sql("INSERT INTO class_people (class_id, person_id) SELECT CAST($1 AS bigint), id FROM people WHERE email LIKE 'p%' AND id % $2 = $3", class, classes, i)
	}
	for i := range courses { // one Class per Course
		r := a.assign(admin, map[string]any{"kind": "course", "slug": fmt.Sprintf("course-%d", i), "classIds": []any{in[i%classes]}})
		if r.status != http.StatusCreated {
			t.Fatalf("assign course-%d: %d", i, r.status)
		}
	}
	for i, id := range ids { // everyone passed the unit of every Course but the last five
		if i >= courses-5 {
			break
		}
		slug := fmt.Sprintf("course-%d", i)
		a.sql(`INSERT INTO attempts (person_id, course, unit, course_id, range_id, answers, graded_at, passed, xp)
			SELECT id, $1, 'one', $2, 0, '{}', now(), true, 10 FROM people WHERE email LIKE 'p%'`, slug, id)
		a.sql(`INSERT INTO unit_passes (person_id, course, unit, attempt_id, passed_at)
			SELECT person_id, course, unit, id, created_at FROM attempts WHERE course = $1`, slug)
	}

	type page struct {
		cookie string
		on     []string
	}
	var pages []page
	for i, c := range learners {
		on := []string{"/api/home", "/api/ranges"}
		if i%9 == 0 {
			on[0] = "/api/learn/courses/course-29"
		}
		pages = append(pages, page{c, on})
	}
	for i, c := range teachers {
		pages = append(pages, page{c, []string{loadLists[i%2], "/api/ranges", "/api/waiting"}}, page{admin, []string{loadLists[i%2], "/api/ranges", "/api/waiting"}})
	}

	campaign := a.loadCampaign(admin, teachers[0], learners)
	id := a.launch(learners[0], map[string]any{"blueprintId": a.publishedDesign(admin, "kali-desktop")["id"]})["id"].(float64)
	a.waitState(learners[0], id, "deploying")
	a.sweep, a.poll = time.Minute, 10*time.Second // from here on as Guildhall runs
	a.start()

	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	defer func() { stop(); wg.Wait() }()
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var current atomic.Pointer[loadStats]
	warm := newLoadStats()
	warmStart := time.Now()
	t.Cleanup(func() {
		if warm.completed != warm.attempts {
			warm.report(t, time.Since(warmStart).Seconds())
		}
	})
	current.Store(warm)
	var told atomic.Int64
	ready := make(chan struct{}, len(pages))
	for _, p := range pages {
		news := a.events("/api/events?on="+strings.Join(p.on, "&on="), p.cookie)
		wg.Go(func() {
			seen := map[string]bool{}
			for {
				select {
				case <-ctx.Done():
					return
				case m, ok := <-news:
					if !ok {
						t.Error("page stream closed")
						return
					}
					var event struct{ Path string }
					if json.Unmarshal([]byte(m), &event) != nil || !slices.Contains(p.on, event.Path) {
						t.Error("invalid page event")
						return
					}
					if seen[event.Path] {
						told.Add(1)
					}
					current.Load().request(client, a.url, event.Path, p.cookie, nil)
					if !seen[event.Path] {
						seen[event.Path] = true
						if len(seen) == len(p.on) {
							ready <- struct{}{}
						}
					}
				}
			}
		})
	}
	timeout := time.After(30 * time.Second)
	for range pages {
		select {
		case <-ready:
		case <-timeout:
			t.Fatal("pages did not finish initial reads")
		}
	}
	observers := []string{teachers[0], admin}
	watches := make([]progressWatch, len(observers))
	connect := func() {
		for i, cookie := range observers {
			if watches[i].cancel != nil {
				watches[i].cancel()
				for range watches[i].tags {
				}
			}
			watches[i] = watchProgress(t, a.url, campaign.progress, cookie)
		}
	}
	connect()
	time.Sleep(10 * time.Second)
	runtime.GC()
	var was, now runtime.MemStats
	runtime.ReadMemStats(&was)
	a.queries.take()
	stats := newLoadStats()
	current.Store(stats)
	toldAt, began := told.Load(), time.Now()
	// Cleanup runs even after a fatal verification error, once all workers have stopped.
	var spent float64
	t.Cleanup(func() {
		if spent == 0 {
			spent = time.Since(began).Seconds()
			t.Log("partial measurement")
		}
		stats.report(t, spent)
	})
	top := was.HeapInuse
	send := func(path, cookie string, body any) { stats.request(client, a.url, path, cookie, body) }
	round, updates := 0, 0
	for time.Since(began) < window || round < loadRounds {
		if round < loadRounds && time.Since(began) >= time.Duration(round)*window/loadRounds {
			if round == loadRounds/2 {
				connect()
			}
			campaign.change(a, round, admin, teachers[0], learners[round], send)
			for i, cookie := range observers {
				updates += watches[i].verify(t, round, func() ([]byte, string, bool) { return stats.request(client, a.url, campaign.progress, cookie, nil) })
			}
			round++
		}
		send("/api/home", learners[1], nil)
		for _, path := range loadLists {
			send(path, admin, nil)
		}
		runtime.ReadMemStats(&now)
		top = max(top, now.HeapInuse)
		time.Sleep(time.Second)
	}
	stop()
	wg.Wait()
	spent = time.Since(began).Seconds()
	runtime.ReadMemStats(&now)
	n, all := a.queries.take(), 0
	for _, x := range n {
		all += x
	}
	t.Logf("%d learners, %d staff, %d Courses, %d open pages + 2 progress streams, 10s warm-up, %.2fs measured, %s/%s GOMAXPROCS=%d", people, len(teachers)+1, courses, len(pages), spent, runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))
	t.Logf("%d rounds of submission, release and roster change with 100ms query delay; 2 reconnects; notifications: %d page, %d progress (%d verified session updates)", round, told.Load()-toldAt, updates, round*len(observers))
	t.Logf("queries=%d (%.1f/s), peak sampled heap=%.1f MB, allocated=%.1f MB/s", all, float64(all)/spent, float64(max(top, now.HeapInuse))/1e6, float64(now.TotalAlloc-was.TotalAlloc)/1e6/spent)
	names := slices.SortedFunc(maps.Keys(n), func(a, b string) int { return n[b] - n[a] })
	for _, name := range names[:min(12, len(names))] {
		t.Logf("  %6d %s", n[name], name)
	}
}

var loadLists = []string{"/api/people/page", "/api/assignments/page"}
