package server_test

import (
	"context"
	"fmt"
	"io"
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

// TestLoad measures a full install while one Range deploys: 300 learners, 30 Courses and 100 open pages. It proves
// nothing, so it runs only when asked for, alone, and prints what it measured (docs/dev/testing.md):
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
		learners[i] = a.addPersonAs(admin, fmt.Sprintf("p%03d@example.com", i), false, false)
	}
	teachers := make([]string, 5)
	for i := range teachers {
		teachers[i] = a.addPersonAs(admin, fmt.Sprintf("t%d@example.com", i), false, true)
	}
	for i := len(learners); i < people; i++ {
		a.sql("INSERT INTO people (email, password_hash) VALUES ($1, '')", fmt.Sprintf("p%03d@example.com", i))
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

	id := a.launch(learners[0], map[string]any{"blueprintId": a.publishedDesign(admin, "kali-desktop")["id"]})["id"].(float64)
	a.waitState(learners[0], id, "deploying")
	a.sweep, a.poll = time.Minute, 10*time.Second // from here on as Guildhall runs
	a.start()

	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	var told, sent atomic.Int64
	read := func(path, cookie string) time.Duration {
		req, _ := http.NewRequestWithContext(ctx, "GET", a.url+path, nil)
		req.Header.Set("Cookie", cookie)
		began := time.Now()
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		n, _ := io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Errorf("GET %s: %d", path, res.StatusCode)
		}
		sent.Add(n)
		return time.Since(began)
	}
	for _, p := range pages {
		news := a.events("/api/events?on="+strings.Join(p.on, "&on="), p.cookie)
		wg.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case m := <-news:
					told.Add(1)
					for _, path := range p.on {
						if strings.Contains(m, `"`+path+`"`) {
							read(path, p.cookie)
						}
					}
				}
			}
		})
	}
	time.Sleep(10 * time.Second) // every page has read what it shows, and is quiet
	runtime.GC()
	var was, now runtime.MemStats
	runtime.ReadMemStats(&was)
	a.queries.take()
	toldAt, sentAt, began := told.Load(), sent.Load(), time.Now()
	took, top := map[string][]time.Duration{}, uint64(0)
	probes := map[string]string{"/api/home": learners[1], loadLists[0]: admin, loadLists[1]: admin}
	for time.Since(began) < window {
		for path, cookie := range probes {
			took[path] = append(took[path], read(path, cookie))
		}
		runtime.ReadMemStats(&now)
		top = max(top, now.HeapInuse)
		time.Sleep(time.Second)
	}
	spent := time.Since(began).Seconds()
	n, all := a.queries.take(), 0
	for _, x := range n {
		all += x
	}
	t.Logf("%d learners, %d staff, %d Courses, %d open pages, %.0f s", people, len(teachers)+1, courses, len(pages), spent)
	t.Logf("queries per second: %.0f", float64(all)/spent)
	t.Logf("memory: %.0f MB of heap at most, %.1f MB allocated per second", float64(top)/1e6, float64(now.TotalAlloc-was.TotalAlloc)/1e6/spent)
	t.Logf("pages told of news: %d; answers sent: %.1f MB", told.Load()-toldAt, float64(sent.Load()-sentAt)/1e6)
	for _, path := range slices.Sorted(maps.Keys(took)) {
		d := slices.Sorted(slices.Values(took[path]))
		t.Logf("time to answer %s: %s in the middle, %s at worst", path, d[len(d)/2].Round(100*time.Microsecond), d[len(d)-1].Round(100*time.Microsecond))
	}
	names := slices.SortedFunc(maps.Keys(n), func(a, b string) int { return n[b] - n[a] })
	for _, name := range names[:min(12, len(names))] {
		t.Logf("  %6d %s", n[name], name)
	}
	stop()
	wg.Wait()
}

// loadLists are the two long lists that staff keep open.
var loadLists = []string{"/api/people/page", "/api/assignments/page"}
