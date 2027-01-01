package server_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/server"
)

var namedQuery = regexp.MustCompile("(?s)`(-- name: (\\w+) [^`]*)`")

// queryTexts is each named query as Guildhall sends it.
func queryTexts(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile("../db/queries.sql.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range namedQuery.FindAllStringSubmatch(string(b), -1) {
		out[m[2]] = m[1]
	}
	return out
}

// ofContent are the tables that grow with what is published or set up, not with people; each is read whole by some page of one
// person's.
var ofContent = []string{"settings", "blueprints", "blueprint_settings", "blueprint_dependencies", "dependencies", "courses", "course_settings", "course_files", "course_packages", "course_designs", "organizations", "work_roles"}

// One person's pages cost the same however many others there are: no query of theirs reads a table whole that has rows
// of people. The Launch Queue is the exception, as a place in it is counted from the Ranges there are.
func TestOnePersonsPageReadsNoTableOfPeopleWhole(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	if a.pool.Postgres() {
		t.Skip("Postgres plans by what a table holds, and these hold nothing: SQLite shows what can go by an index")
	}
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	ana := a.addPerson("ana@example.com", false, false)
	a.sweep, a.poll = 1<<40, time.Hour // the queries counted are the pages', once the sweeps had their only round
	if err := a.rg.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.queries.take()
	a.start()
	for _, q := range []string{"AnyLifetimeEnded", "ForgetSignInPlaces", keysSweep} {
		a.known(q)
		eventually(t, "the only round of "+q, func() bool { return a.ran(q) > 0 })
	}
	texts, asked := queryTexts(t), map[string]bool{}
	for _, path := range []string{"/api/home", "/api/ranges", "/api/learn/courses", "/api/learn/courses/flags", "/api/designs"} {
		a.queries.take()
		a.must(200, a.do("GET", path, nil, "Cookie", ana))
		for name := range a.queries.take() {
			asked[name] = true
		}
	}
	if !asked["ListPersonReleases"] || !asked["PersonAssignments"] {
		t.Fatalf("these are not the queries of Home: %v", asked)
	}
	whole := regexp.MustCompile(` SCAN (\w+)`)
	for name := range asked {
		text := texts[name]
		if name == "ListQueue" || text == "" { // a background job's, or not a named one
			continue
		}
		args := make([]any, len(slices.Compact(slices.Sorted(slices.Values(regexp.MustCompile(`\$\d+`).FindAllString(text, -1))))))
		for i := range args {
			args[i] = 1
		}
		_, body, _ := strings.Cut(text, "\n")
		for _, step := range a.dbRows("EXPLAIN QUERY PLAN "+body, args...) {
			m := whole.FindStringSubmatch(step)
			if m == nil || slices.Contains(ofContent, m[1]) {
				continue
			}
			// By the alias a query gives a table.
			table := regexp.MustCompile(`(?i)(?:FROM|JOIN) (\w+) ` + m[1] + `\b`).FindStringSubmatch(body)
			if table != nil && slices.Contains(ofContent, table[1]) || strings.Contains(body, ") "+m[1]) { // or one of its own parts
				continue
			}
			t.Errorf("%s reads %s whole: %s", name, m[1], step)
		}
	}
}

// Changed tells nobody of some writes (db.Quiet). No answer that a page may follow reads what those change.
func TestNoPageShowsWhatTellsNobody(t *testing.T) {
	t.Parallel()
	texts := queryTexts(t)
	var tables []string
	for _, text := range texts {
		_, body, _ := strings.Cut(text, "\n")
		if m := regexp.MustCompile(`^(?:INSERT INTO|UPDATE|DELETE FROM) (\w+)`).FindStringSubmatch(body); m != nil && db.Quiet(text) && m[1] != "sessions" && !slices.Contains(tables, m[1]) {
			tables = append(tables, m[1])
		}
	}
	if !slices.Contains(tables, "jobs") {
		t.Fatalf("the tables told of to nobody: %v", tables)
	}
	reads := regexp.MustCompile(`\b(?:FROM|JOIN) (?:` + strings.Join(tables, "|") + `)\b`)

	a := newApp(t)
	a.sweep = 1 << 40 // the queries counted are the pages'
	a.start()
	admin := a.adminCookie()
	a.approvedKali(admin)
	course := a.publicCourse(admin, "flags", flagCourse())
	class := a.newClass(admin, "Night shift").body["id"]
	id := a.testDeploy(admin, a.publishedDesign(admin, "kali-desktop")["id"])
	soc := a.organization(admin, "SOC", "ann@example.com")
	role := soc.role("Analyst")
	soc.invites(soc.owner, map[string]any{"list": a.me(admin)["email"]}) // who reads the pages is in it too
	sam, samC := soc.into(role, "sam@example.com")
	_, tom := soc.trainer("tom@example.com", role)
	a.publish(tom, soc.owner, role, items(2, "Basics")...)
	a.openBook(tom, samC, role, sam)
	fill := map[string]string{
		"GET /api/org/{id}/readiness":                  fmt.Sprint(soc.id),
		"GET /api/org/people/{id}/profile":             fmt.Sprint(sam),
		"GET /api/org/{id}/standings/page":             fmt.Sprint(soc.id),
		"GET /api/org/simulations/{id}/items":          "1",
		"GET /api/learn/roles/{id}":                    fmt.Sprint(role),
		"GET /api/work-roles/{id}/skillbook":           fmt.Sprint(role),
		"GET /api/work-roles/{id}/people/{person}/way": fmt.Sprint(role, "/", sam),
		"GET /api/org/{id}":                            fmt.Sprint(soc.id),
		"GET /api/org/{id}/examples":                   fmt.Sprint(soc.id),
		"GET /api/org/{id}/people/page":                fmt.Sprint(soc.id),
		"GET /api/org/{id}/accounts":                   fmt.Sprint(soc.id),
		"GET /api/work-roles/{id}":                     fmt.Sprint(role),
		"GET /api/work-roles/{id}/holders/page":        fmt.Sprint(role),
		"GET /api/teach/simulations/{id}":              "1",
		"GET /api/learn/simulations/{id}":              "1",
		"GET /api/ranges/{id}":                         fmt.Sprint(id),
		"GET /api/people/{id}":                         "1",
		"GET /api/assignments/{id}":                    fmt.Sprint(a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "flags", "classIds": []any{class}}))["id"]),
		"GET /api/classes/{id}/progress":               fmt.Sprint(class),
		"GET /api/learn/courses/{slug}":                "flags",
		"GET /api/forge/projects/{id}/progress":        fmt.Sprint(a.projectID("courses/flags")),
		"GET /api/reviews/{id}/{person}":               fmt.Sprint(course),
	}
	for _, route := range server.Watched() {
		path := strings.TrimPrefix(route, "GET ")
		parts := strings.Split(fill[route], "/")
		path = regexp.MustCompile(`\{\w+\}`).ReplaceAllStringFunc(path, func(string) string {
			part := parts[0]
			parts = append(parts[1:], part)
			return part
		})
		a.queries.take()
		r := a.do("GET", path, nil, "Cookie", admin)
		if r.status != 200 && route != "GET /api/launched" && route != "GET /api/reviews/{id}/{person}" {
			t.Errorf("%s: %d %v", path, r.status, r.body)
		}
		for name := range a.queries.take() {
			if reads.MatchString(texts[name]) && !slices.Contains([]string{"DueJobs", "ListJobs", "NextJob"}, name) { // the job runner's own
				t.Errorf("%s reads with %s what tells nobody", route, name)
			}
		}
	}
}
