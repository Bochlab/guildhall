package server_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// approvedCourse approves kali-desktop and goodCourse as the Course "good", and returns its version's ID.
func (a *app) approvedCourse(admin string) any {
	a.t.Helper()
	a.approvedKali(admin)
	a.writeCourse("good", goodCourse())
	id := a.submitCourse(admin, "good").body["courseId"]
	if r := a.approveCourse(admin, id); r.status != 200 {
		a.t.Fatalf("approve the Course: %d %v", r.status, r.body)
	}
	return id
}

func (a *app) setVisibility(cookie string, id any, public bool) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/courses/%v/visibility", id), map[string]any{"public": public}, "Cookie", cookie)
}

func (a *app) learn(cookie, slug string) resp {
	a.t.Helper()
	return a.do("GET", "/api/learn/courses/"+slug, nil, "Cookie", cookie)
}

// launchUnit launches the Range Unit key's Range as its page does: for the version the person reads.
func (a *app) launchUnit(cookie, slug, key string) resp {
	a.t.Helper()
	body := map[string]any{}
	if c := a.learn(cookie, slug); c.status == 200 {
		body["version"] = c.body["id"]
		if u := unitByKey(c.body, key); u != nil {
			if b, ok := u["blueprint"].(map[string]any); ok {
				body["blueprint"] = b["id"]
			}
		}
	}
	return a.do("POST", "/api/learn/courses/"+slug+"/units/"+key+"/launch", body, "Cookie", cookie)
}

// unitOf returns the n-th unit, from 0, of a Course as a person taking it sees it.
func unitOf(c map[string]any, n int) map[string]any { return c["units"].([]any)[n].(map[string]any) }

// unitByKey returns the unit key of a Course as a person taking it sees it; nil when it has none.
func unitByKey(c map[string]any, key string) map[string]any {
	for _, u := range c["units"].([]any) {
		if u := u.(map[string]any); u["key"] == key {
			return u
		}
	}
	return nil
}

func TestATraineeSeesAndTakesACourseOnlyWhileItIsPublic(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	id := a.approvedCourse(admin)
	image := fmt.Sprintf("/api/courses/%v/files/img/map.png", id)

	// A new Course is Private: staff see it, and a Trainee finds it nowhere, its image included.
	if c := a.courseVersions(admin, "good")[0]; c["public"] != false {
		t.Fatalf("a new Course: %v", c)
	}
	if status, cs := a.list(trainee, "/api/learn/courses"); status != 200 || len(cs) != 0 {
		t.Fatalf("a Trainee's Courses while Private: %d %v", status, cs)
	}
	if r := a.learn(trainee, "good"); r.status != 404 {
		t.Fatalf("a Trainee opens a Private Course: %d %v", r.status, r.body)
	}
	if status, _, _ := a.raw("GET", image, trainee); status != 404 {
		t.Fatalf("a Trainee loads a Private Course's image: %d", status)
	}
	if r := a.launchUnit(trainee, "good", "one"); r.status != 404 {
		t.Fatalf("a Trainee launches a Private Course: %d %v", r.status, r.body)
	}
	if _, cs := a.list(instructor, "/api/learn/courses"); len(cs) != 1 || cs[0]["public"] != false {
		t.Fatalf("an Instructor's Courses: %v", cs)
	}

	// An Admin sets Visibility on its management page; a Trainee or an Instructor cannot.
	if r := a.setVisibility(trainee, id, true); r.status != 403 {
		t.Fatalf("a Trainee sets Visibility: %d %v", r.status, r.body)
	}
	if r := a.setVisibility(instructor, id, true); r.status != 403 {
		t.Fatalf("an Instructor sets Visibility: %d %v", r.status, r.body)
	}
	if r := a.setVisibility(admin, 999999, true); r.status != 404 {
		t.Fatalf("Visibility of no Course: %d %v", r.status, r.body)
	}
	if r := a.setVisibility(admin, id, true); r.status != 204 {
		t.Fatalf("an Admin sets Visibility: %d %v", r.status, r.body)
	}
	lines := a.logLines("audit")
	if l := lines[len(lines)-1]; l["action"] != "catalog.course_visibility" || l["actor"] != adminEmail || l["slug"] != "good" || l["public"] != true {
		t.Fatalf("audit line: %v", l)
	}
	if c := a.courseVersions(admin, "good")[0]; c["public"] != true {
		t.Fatalf("a Public Course on the management page: %v", c)
	}

	// The list: Ranks, Range Units, and XP, without page text.
	_, cs := a.list(trainee, "/api/learn/courses")
	if len(cs) != 1 {
		t.Fatalf("a Trainee's Courses while Public: %v", cs)
	}
	c := cs[0]
	if c["slug"] != "good" || c["title"] != "Good" || c["style"] != "ctf" || c["xp"] != 10.0 || c["public"] != true || c["retired"] != false || len(c["units"].([]any)) != 2 {
		t.Fatalf("the Course in the list: %v", c)
	}
	page, unit := unitOf(c, 0), unitOf(c, 1)
	if page["page"] != "pages/intro.md" || page["text"] != nil || unit["key"] != "one" || unit["title"] != "One" || unit["xp"] != 10.0 ||
		unit["blueprint"].(map[string]any)["rank"] != "E" || unit["blueprint"].(map[string]any)["slug"] != "kali-desktop" || unit["text"] != nil {
		t.Fatalf("units in the list: %v %v", page, unit)
	}

	// The Course: its pages and Range Units in order, with their text, and nothing that grades them.
	r := a.learn(trainee, "good")
	if r.status != 200 || r.body["id"] != id || !strings.Contains(unitOf(r.body, 0)["text"].(string), "# Intro") ||
		!strings.Contains(unitOf(r.body, 1)["text"].(string), "Do it.") || unitOf(r.body, 1)["blocked"] != nil || unitOf(r.body, 1)["range"] != nil {
		t.Fatalf("the Course: %d %v", r.status, r.body)
	}
	b, _ := json.Marshal(r.body)
	for _, secret := range []string{"\"answer\"", "/root/flag.txt", "\"command\"", "pass_mark", "\"rangeConfig\":\"ludus"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("a Trainee sees %s: %s", secret, b)
		}
	}

	// Its images, and only its images: course.yml holds the answers.
	if status, body, h := a.raw("GET", image, trainee); status != 200 || body != testPNG || h.Get("Content-Type") != "image/png" {
		t.Fatalf("a Trainee loads the image: %d %q %v", status, body, h)
	} else if !strings.Contains(h.Get("Cache-Control"), "no-store") {
		t.Fatal("the browser can keep a Course image after access ends")
	}
	for _, p := range []string{"course.yml", "pages/intro.md", "one.md"} {
		if status, body, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/%s", id, p), trainee); status != 404 {
			t.Fatalf("a Trainee loads %s: %d %s", p, status, body)
		}
	}
	if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/course.yml", id), instructor); status != 200 {
		t.Fatalf("an Instructor loads course.yml: %d", status)
	}

	// Private again hides it again.
	a.setVisibility(admin, id, false)
	if r := a.learn(trainee, "good"); r.status != 404 {
		t.Fatalf("a Trainee opens a Course made Private: %d %v", r.status, r.body)
	}
}

func TestATraineeAlwaysSeesTheLatestApprovedVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	v1 := a.approvedCourse(admin)
	a.setVisibility(admin, v1, true)

	files := goodCourse()
	files["course.yml"] = strings.Replace(files["course.yml"], "title: Good", "title: Better", 1)
	a.writeCourse("good", files)
	v2 := a.submitCourse(admin, "good").body["courseId"]
	if r := a.learn(trainee, "good"); r.body["id"] != v1 || r.body["title"] != "Good" {
		t.Fatalf("with v2 a Candidate: %v", r.body)
	}
	a.approveCourse(admin, v2)
	if r := a.learn(trainee, "good"); r.body["id"] != v2 || r.body["title"] != "Better" || r.body["version"] != 2.0 || r.body["public"] != true {
		t.Fatalf("with v2 Approved: %v", r.body)
	}
	// The old version's images go with it.
	if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/img/map.png", v1), trainee); status != 404 {
		t.Fatalf("a Trainee loads a replaced version's image: %d", status)
	}
}

func TestARangeUnitLaunchesItsBlueprintsApprovedVersionAsThePersonsRange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	course := a.approvedCourse(admin)
	a.setVisibility(admin, course, true)
	kali := a.blueprintVersions(admin, "kali-desktop")[0]

	// While Ludus does not answer nothing launches, and nothing waits for it either.
	a.ludus.FailNext("GET", "/api/v2/", "", 503)
	if r := a.launchUnit(trainee, "good", "one"); r.status != 502 || !strings.Contains(errText(r), "Ludus does not answer") {
		t.Fatalf("a launch while Ludus is away: %d %v", r.status, r.body)
	}
	if n := len(a.ranges(trainee)); n != 0 {
		t.Fatalf("%d Ranges after a launch while Ludus was away", n)
	}

	if r := a.launchUnit(trainee, "good", "nope"); r.status != 404 {
		t.Fatalf("launch of no such unit: %d %v", r.status, r.body)
	}
	r := a.launchUnit(trainee, "good", "one")
	if r.status != 202 || r.body["course"] != "good" || r.body["unit"] != "one" || r.body["blueprint"] != kali["name"] || r.body["blueprintVersion"] != kali["version"] {
		t.Fatalf("launch: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	if cfg := rangeOf(t, a.ludus, "guildhallp2").Config; !strings.Contains(cfg, "{{ range_id }}-desktop") {
		t.Fatalf("the range config sent to Ludus: %s", cfg)
	}
	var launched map[string]any
	for _, l := range a.logLines("audit") {
		if l["action"] == "range.launch" && l["range"] == id {
			launched = l
		}
	}
	if launched["actor"] != "trainee@example.com" || launched["course"] != "good" || launched["unit"] != "one" || launched["course_version"] != 1.0 {
		t.Fatalf("audit line: %v", launched)
	}

	// One Range per person and unit; the Course and the Ranges page show it as theirs.
	if r := a.launchUnit(trainee, "good", "one"); r.status != 409 || !strings.Contains(r.body["error"].(string), "already hold") {
		t.Fatalf("a second launch: %d %v", r.status, r.body)
	}
	if rg := unitOf(a.learn(trainee, "good").body, 1)["range"]; rg == nil || rg.(map[string]any)["id"] != id {
		t.Fatalf("the unit's Range: %v", rg)
	}
	title := unitOf(a.learn(trainee, "good").body, 1)["title"]
	if rg := a.ranges(trainee)[id]; rg["course"] != "good" || rg["unit"] != "one" || rg["unitTitle"] != title || rg["courseClosed"] != nil {
		t.Fatalf("on the Ranges page: %v", rg)
	}
	// The Course taken away, the Range stays theirs and says that its Course no longer opens.
	a.setVisibility(admin, course, false)
	if r := a.learn(trainee, "good"); r.status != 404 {
		t.Fatalf("a Course taken away: %d", r.status)
	}
	if rg := a.ranges(trainee)[id]; rg["unitTitle"] != title || rg["courseClosed"] != true {
		t.Fatalf("the Range of a Course taken away: %v", rg)
	}
	if rg := a.ranges(admin)[id]; rg["courseClosed"] != nil {
		t.Fatalf("the same Range for staff, who may open the Course: %v", rg)
	}
	a.setVisibility(admin, course, true)
	// Its deploy log will print the grading secrets in role_vars, so a Trainee never gets it.
	if status, body, _ := a.raw("GET", fmt.Sprintf("/api/ranges/%d/log", int(id)), trainee); status != 403 {
		t.Fatalf("a Trainee reads a Range Unit's deploy log: %d %s", status, body)
	}
	find(t, a.auditEvents(admin, url.Values{"action": {"access.denied"}}), "access.denied", "trainee@example.com", "route:GET /api/ranges/{id}/log")
	if rg := unitOf(a.learn(admin, "good").body, 1)["range"]; rg != nil {
		t.Fatalf("an Admin sees another person's Range on the Course: %v", rg)
	}

	// Destroyed, it can be launched again, using a Range slot like any Range.
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", trainee)
	a.waitGone(trainee, id)
	if rg := unitOf(a.learn(trainee, "good").body, 1)["range"]; rg != nil {
		t.Fatalf("the unit's Range once destroyed: %v", rg)
	}
	a.setSettings(admin, map[string]any{"rangeLimit": 1, "maxDeploys": 3, "rangeLifetimeHours": 24, "rangeLimitOn": true, "rangeLifetimeOn": true})
	pg := a.launch(trainee, map[string]any{"blueprintId": kali["id"]})["id"].(float64)
	if r := a.launchUnit(trainee, "good", "one"); r.status != 409 || !strings.Contains(r.body["error"].(string), "1 of your 1 Ranges") {
		t.Fatalf("launch past the Range Limit: %d %v", r.status, r.body)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(pg)), nil, "Cookie", trainee)
	a.waitGone(trainee, pg)
	if r := a.launchUnit(trainee, "good", "one"); r.status != 202 || r.body["endsAt"] == nil {
		t.Fatalf("launch again, with Range Lifetime on: %d %v", r.status, r.body)
	}
}

func TestARetiredBlueprintOrCourseCannotBeLaunchedAndSaysWhy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	started := a.addPerson("started@example.com", false, false)
	id := a.approvedCourse(admin)
	a.setVisibility(admin, id, true)

	kali := a.blueprintVersions(admin, "kali-desktop")[0]
	if r := a.do("POST", fmt.Sprintf("/api/blueprints/%v/retire", kali["id"]), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire kali-desktop: %d %v", r.status, r.body)
	}
	// The Course holds the Blueprint it was approved with, so its unit still launches; the Ranges page does not.
	u := unitOf(a.learn(trainee, "good").body, 1)
	if b, _ := u["blueprint"].(map[string]any); u["blocked"] != nil || b["id"] != kali["id"] {
		t.Fatalf("a unit whose Range design is retired: %v", u)
	}
	if r := a.launchUnit(started, "good", "one"); r.status != 202 {
		t.Fatalf("launch a unit whose Range design is retired: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee); r.status != 409 || !strings.Contains(r.body["error"].(string), "retired") {
		t.Fatalf("launch the retired Range design itself: %d %v", r.status, r.body)
	}

	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", id), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire the Course: %d %v", r.status, r.body)
	}
	if _, cs := a.list(trainee, "/api/learn/courses"); len(cs) != 0 {
		t.Fatalf("a retired Course in the list: %v", cs)
	}
	r := a.learn(trainee, "good")
	if r.status != 200 || r.body["retired"] != true || unitOf(r.body, 1)["blocked"] != "this Course is retired, so it cannot be started" {
		t.Fatalf("a retired Course: %d %v", r.status, r.body)
	}
	if r := a.launchUnit(trainee, "good", "one"); r.status != 409 || !strings.Contains(r.body["error"].(string), "retired") {
		t.Fatalf("launch from a retired Course: %d %v", r.status, r.body)
	}
	// Who started it goes on.
	if r := a.learn(started, "good"); r.status != 200 || r.body["retired"] != false || unitOf(r.body, 1)["blocked"] != nil {
		t.Fatalf("a retired Course to who started it: %d %v", r.status, r.body)
	}
}
