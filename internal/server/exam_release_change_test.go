package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// An Exam is started by the first launch of anything in it, on the release it had then. A Course or design retired, or its
// Assignment moved to a new release, while a Submit waits for its turn changes nothing for that sitting: the Submit is
// taken and graded on the release it began on, and the days and the sign-off go on.
func TestAStartedExamGoesOnThroughARetireAndANewRelease(t *testing.T) {
	t.Parallel()
	for _, retire := range []string{"course", "blueprint", "new version"} {
		t.Run(retire, func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
			tid := a.personID(admin, "trainee@example.com")
			a.approvedAD(admin)
			v1 := a.privateCourse(admin, "exam", winStateCourse("exam"))
			r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
			if r.status != 201 {
				t.Fatalf("assign: %d %v", r.status, r.body)
			}
			asg := r.body["id"].(float64)
			id := a.launchWin(trainee, "exam").body["id"].(float64)
			a.waitState(trainee, id, "deploying")
			a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
			a.waitState(trainee, id, "deployed")

			// The Submit waits after the handler has read the Course, before its acceptance.
			l := a.rangeLaunch(trainee, "exam", "one", "")
			reached, release := a.holdQuery("ListRangeChecks")
			sub := make(chan resp, 1)
			go func() { sub <- a.submitOn(trainee, l, newAction(), nil) }()
			a.awaitHold(reached, sub)
			path := fmt.Sprintf("/api/courses/%v/retire", v1)
			switch retire {
			case "blueprint":
				path = fmt.Sprintf("/api/blueprints/%v/retire", a.submitted(admin)["ad-basic"]["id"])
			case "new version":
				files := winStateCourse("exam")
				files["course.yml"] = strings.Replace(files["course.yml"], "title: Windows state", "title: Windows state again", 1)
				a.writeCourse("exam", files)
				path = ""
				v2 := a.submitCourse(admin, "exam").body["courseId"]
				if r := a.approveCourse(admin, v2); r.status != 200 {
					t.Fatalf("approve the new version: %d %v", r.status, r.body)
				}
				a.moved(admin, v2, asg, false)
			}
			if path != "" {
				if r := a.do("POST", path, nil, "Cookie", admin); r.status != 204 {
					t.Fatalf("%s: %d %v", path, r.status, r.body)
				}
			}
			release()
			got := <-sub
			if got.status != 202 || got.body["courseId"] != v1 {
				t.Fatalf("a Submit of a started Exam: %d %v", got.status, got.body)
			}
			if u := a.examUnit(trainee, "one"); len(sliceOf(u["attempts"])) != 1 {
				t.Fatalf("the unit after the Submit: %v", u)
			}
			if k := a.assignments(admin)[asg]["kept"]; k == nil || k == "" {
				t.Fatal("the Assignment of a started Exam can be deleted")
			}
			if r := a.endExam(admin, asg, tid); r.status >= 300 {
				t.Fatalf("end it: %d %v", r.status, r.body)
			}
		})
	}
}

// Whoever opened anything in an Exam goes on with it once it is retired. Who did not is shut out.
func TestOpeningAnActivityStartsAnExam(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam, late := a.addPerson("sam@example.com", false, false), a.addPerson("late@example.com", false, false)
	a.approvedAD(admin)
	v1 := a.privateCourse(admin, "exam", winStateCourse("exam"))
	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "opensOn": dayFrom(0), "closesOn": dayFrom(1),
		"personIds": []any{a.personID(admin, "sam@example.com"), a.personID(admin, "late@example.com")}}))
	a.rangeLaunch(sam, "exam", "one", "")
	a.must(204, a.do("POST", fmt.Sprintf("/api/courses/%v/retire", v1), nil, "Cookie", admin))
	if r := a.launchWin(late, "exam"); r.status != 409 {
		t.Fatalf("a retired Exam was started: %d %v", r.status, r.body)
	}
	if r := a.launchWin(sam, "exam"); r.status != 202 {
		t.Fatalf("a started Exam: %d %v", r.status, r.body)
	}
}
