package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPersonalHistoryIsBoundedAndDoesNotRestoreAccess(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("river@example.com", false, false)
	other := a.addPerson("fern@example.com", false, true)
	id := a.personID(admin, "river@example.com")
	const path = "/api/learn/history/page"
	read := func(cookie, filter string) map[string]any {
		a.queries.take()
		start := time.Now()
		page := a.must(200, a.do("GET", path+filter, nil, "Cookie", cookie))
		count := a.queries.take()["PersonalHistory"]
		t.Logf("%s found %v in %v (%d history reads)", filter, page["found"], time.Since(start), count)
		if count != 1 {
			t.Fatal("expected a single history query")
		}
		return page
	}
	a.sql("INSERT INTO campaign_receipts(person_id,assignment_id,title) VALUES ($1,99,'Retained receipt')", id)
	first := read(learner, "?limit=1")
	if first["found"] != float64(1) {
		t.Fatal(first)
	}
	for i := 1; i <= 65; i++ {
		a.sql("INSERT INTO campaign_receipts(person_id,assignment_id,title) VALUES ($1,$2,'Earlier receipt')", id, i)
	}
	page := read(learner, "?only=campaign&limit=5&search=receipt")
	if page["found"] != float64(66) || len(page["items"].([]any)) != 5 {
		t.Fatal(page)
	}
	one := read(learner, "?search=retained")
	key := one["items"].([]any)[0].(map[string]any)["key"].(string)
	detail := read(learner, "?record="+key)
	if !strings.Contains(fmt.Sprint(detail), "Retained receipt") {
		t.Fatal(detail)
	}
	for _, who := range []string{other, admin} {
		denied := read(who, "?search=retained")
		if denied["total"] != float64(0) || denied["found"] != float64(0) {
			t.Fatal(denied)
		}
		a.must(404, a.do("GET", path+"?record="+key, nil, "Cookie", who))
	}
	a.approvedKali(admin)
	course := a.privateCourse(admin, "restricted", twoUnitCourse())
	a.sql("INSERT INTO scenarios(name,description,blueprint_id,course_id,unit) VALUES ('Practice','',1,$1,'one')", course)
	a.sql("INSERT INTO simulations(scenario_id,name,description,starts_at,state) VALUES (1,'Old exercise','hidden briefing',$1,'ended')", time.Now())
	a.sql("INSERT INTO simulation_seats(simulation_id,person_id,last_range) VALUES (1,$1,88)", id)
	a.sql("INSERT INTO simulation_prior_ranges(simulation_id,person_id,range_id) VALUES (1,$1,77)", id)
	a.sql("INSERT INTO attempts(person_id,course,course_id,unit,range_id,answers,graded_at,points,total,passed) VALUES ($1,'restricted',$2,'one',77,'secret answer',$3,9,10,true)", id, course, time.Now())
	history := fmt.Sprint(read(learner, "?record=simulation-1"))
	if !strings.Contains(history, "Old exercise") || !strings.Contains(history, "points:9") || strings.Contains(history, "hidden") || strings.Contains(history, "secret") || strings.Contains(history, "Two Units") {
		t.Fatal(history)
	}
	a.sql("INSERT INTO unit_passes(person_id,course,unit,attempt_id,passed_at) VALUES ($1,'restricted','one',1,$2)", id, time.Now())
	a.sql("INSERT INTO attempts(person_id,course,course_id,unit,range_id,answers,graded_at,points,total) VALUES ($1,'restricted',$2,'one',88,'{}',$3,2,10)", id, course, time.Now())
	a.sql("UPDATE attempts SET xp=10 WHERE person_id=$1", id)
	if h := fmt.Sprint(read(learner, "?only=attempt")); strings.Count(h, "xp:10") != 1 {
		t.Fatal("only the counted pass earned XP", h)
	}
	retry := read(learner, "?record=attempt-2")["items"].([]any)[0].(map[string]any)
	if retry["counted"] != float64(1) || retry["latest"] != float64(2) || retry["outcome"] != "unsuccessful" {
		t.Fatal(retry)
	}
	a.sql(`UPDATE attempts SET results='[{"reason":"not compared","expected":"private"}]' WHERE id=2`)
	technical := fmt.Sprint(read(learner, "?record=attempt-2"))
	if !strings.Contains(technical, "technical") || strings.Contains(technical, "private") || strings.Contains(technical, "total:10") {
		t.Fatal(technical)
	}
	a.sql("UPDATE attempts SET given_back=true WHERE id=2")
	if got := fmt.Sprint(read(learner, "?record=attempt-2")); !strings.Contains(got, "returned") {
		t.Fatal(got)
	}
	a.must(404, a.do("GET", "/api/learn/courses/restricted", nil, "Cookie", learner))
	if got := read(learner, "?search=Two"); got["found"] != float64(0) {
		t.Fatal(got)
	}
}

func TestMyLearningKeepsEveryGrantOnTheRetainedRelease(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	who := a.addPerson("ember@example.com", false, false)
	id := a.personID(admin, "ember@example.com")
	a.approvedKali(admin)
	version := a.publicCourse(admin, "work", twoUnitCourse())
	for _, name := range []string{"North", "West"} {
		class := a.newClass(admin, name).body["id"]
		a.joinClass(admin, id, class)
		a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "work", "classIds": []any{class}, "dueOn": dayFrom(len(name))}))
	}
	rows := assignedOf(a.home(who))
	if len(rows) != 2 || rows[0]["release"] != version || !strings.Contains(fmt.Sprint(rows), "North") || !strings.Contains(fmt.Sprint(rows), "West") {
		t.Fatal(rows)
	}
	if len(assignedOf(a.home(admin))) != 0 {
		t.Fatal("staff inherited learner grants")
	}
}

func TestHomeFollowsInvitationsAndMilestonesTogether(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	a.adminCookie()
	learner := a.addPerson("lark@example.com", false, false)
	news := a.events("/api/events?on=/api/learn/simulations&on=/api/learn/history/page%3Flimit%3D1%26earned%3Dtrue", learner)
	for range 2 {
		if m := <-news; !strings.Contains(m, `"tag":`) {
			t.Fatalf("missing freshness tag: %s", m)
		}
	}
}
