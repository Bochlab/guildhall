package server_test

import (
	"fmt"
	"testing"
	"time"
)

// auIndex is the AU index Learn gives the unit key of the Course slug.
func (a *app) auIndex(cookie, slug, key string) int {
	a.t.Helper()
	r := a.do("GET", "/api/learn/courses/"+slug, nil, "Cookie", cookie)
	units, _ := r.body["units"].([]any)
	for _, u := range units {
		if m := u.(map[string]any); m["key"] == key && m["au"] != nil {
			return int(m["au"].(float64))
		}
	}
	a.t.Fatalf("no AU for %s/%s: %d %v", slug, key, r.status, r.body)
	return -1
}

// A launch a second tab replaced is refused with the au_closed code, so the older page opens the activity again
// rather than offer a retry that can never land; any other refusal keeps the plain au code.
func TestAnActionOnAReplacedLaunchSaysItIsClosed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	first, _ := a.playAU(trainee, "basics", 2, "")
	second, _ := a.playAU(trainee, "basics", 2, "")
	if r := a.auDo(trainee, first, "state", map[string]any{"responses": map[string]string{"q1": "a"}}); r.status != 409 || r.body["code"] != "au_closed" {
		t.Fatalf("a save on the replaced launch: %d %v", r.status, r.body)
	}
	if r := a.auDo(trainee, second, "responses", map[string]any{"responses": map[string]string{"q1": "a"}}); r.status != 400 || r.body["code"] != "au" {
		t.Fatalf("a refused Submit on the open launch: %d %v", r.status, r.body)
	}
}

// A completion, and a quiz result, whose document write fails is an error and leaves nothing behind, its statement
// included; the same action again then finishes it with one statement. Review shows what was acknowledged.
func TestAnActionSucceedsOnlyOnceItsStateIsSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	twice := func(what, query string, id any, action string, body any) {
		t.Helper()
		kept := a.kept()
		stop := a.failQuery(query, "disk full")
		if r := a.auDo(trainee, id, action, body); r.status != 500 {
			t.Fatalf("%s whose last write failed: %d %v", what, r.status, r.body)
		}
		stop()
		if a.kept() != kept {
			t.Fatalf("%s whose last write failed left something behind", what)
		}
		if r := a.auDo(trainee, id, action, body); r.status != 200 {
			t.Fatalf("%s again: %d %v", what, r.status, r.body)
		}
	}
	page, _ := a.playAU(trainee, "basics", 0, "")
	twice("a completion", "SaveAUSession", page, "complete", nil)
	if _, r := a.playAU(trainee, "basics", 0, "Review"); r.body["saved"].(map[string]any)["completed"] != true {
		t.Fatalf("Review of the page: %v", r.body)
	}
	quiz, _ := a.playAU(trainee, "basics", 2, "")
	twice("a quiz result", "PutDocument", quiz, "responses", map[string]any{"responses": map[string]string{"q1": "a", "q2": "a", "q3": "b"}})
	if len(a.statementsOf("passed")) != 1 || len(a.statementsOf("completed")) != 2 {
		t.Fatalf("statements %v", a.verbs())
	}
	// A save after the pass, in a new launch, leaves the submitted answers as they were.
	id, _ := a.playAU(trainee, "basics", 2, "")
	if r := a.auDo(trainee, id, "state", map[string]any{"responses": map[string]string{"q3": "a"}}); r.status != 409 {
		t.Fatalf("a save after the pass: %d %v", r.status, r.body)
	}
	_, rv := a.playAU(trainee, "basics", 2, "Review")
	saved := rv.body["saved"].(map[string]any)
	if saved["responses"].(map[string]any)["q3"] != "b" || saved["result"].(map[string]any)["score"] != 0.67 {
		t.Fatalf("Review of the quiz: %v", rv.body)
	}
}

// An Exam retake on the same version. A generated quiz left open in sitting A is refused once retake B opens; B starts fresh and passes, and the pass gives no XP, Range, Attempt, Submit or Review.
func TestARetakeEndsThePreviousSittingsAU(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	files := examCourse()
	files["course.yml"] += `  - kind: quiz
    key: final
    title: Final quiz
    pass_mark: 0.5
    questions:
      - {key: q1, prompt: "First?", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
`
	a.privateCourse(admin, "exam", files)
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
	if asg.status != 201 {
		t.Fatalf("assign: %d %v", asg.status, asg.body)
	}
	quiz := a.auIndex(trainee, "exam", "final")
	idA, r := a.playAU(trainee, "exam", quiz, "")
	if r.status != 200 {
		t.Fatalf("start in A: %d %v", r.status, r.body)
	}
	if r := a.endExam(admin, asg.body["id"], tid); r.status/100 != 2 {
		t.Fatalf("end A: %d %v", r.status, r.body)
	}
	if r := a.signOff(admin, asg.body["id"], tid, "failed", ""); r.status != 204 {
		t.Fatalf("sign off A: %d %v", r.status, r.body)
	}
	asgB := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
	if asgB.status != 201 {
		t.Fatalf("assign B: %d %v", asgB.status, asgB.body)
	}
	// What B's sitting holds: its state, the Course's pass, and each Range Unit's pass, Attempts and Submits used.
	sitting := func() string {
		t.Helper()
		r := a.do("GET", "/api/learn/courses/exam", nil, "Cookie", trainee)
		exam, _ := r.body["exam"].(map[string]any)
		if r.status != 200 || exam == nil || exam["assignmentId"] != asgB.body["id"] || exam["state"] != "open" {
			t.Fatalf("B's sitting: %d %v", r.status, r.body)
		}
		var ranges []any
		for _, u := range r.body["units"].([]any) {
			if m := u.(map[string]any); m["kind"] == "range" {
				ranges = append(ranges, map[string]any{"key": m["key"], "passedAt": m["passedAt"], "attempts": m["attempts"], "submits": m["submits"], "submitsUsed": m["submitsUsed"]})
			}
		}
		if len(ranges) == 0 {
			t.Fatalf("B's sitting has no Range Unit: %v", r.body)
		}
		return string(mustJSON(map[string]any{"state": exam["state"], "passedAt": r.body["passedAt"], "ranges": ranges}))
	}
	kept := a.kept()
	for _, action := range []string{"responses", "state", "start"} {
		if r := a.auDo(trainee, idA, action, map[string]any{"responses": map[string]string{"q1": "a"}}); r.status != 409 {
			t.Fatalf("%s on A once B is open: %d %v", action, r.status, r.body)
		}
	}
	if r := a.auDo(trainee, idA, "close", nil); r.status != 204 {
		t.Fatalf("close A: %d %v", r.status, r.body)
	}
	if a.kept() != kept {
		t.Fatal("A's actions changed something once B is open")
	}
	before, learnBefore := a.me(trainee), sitting()
	reviews := a.waitingExams(admin)
	calls := len(a.ludus.Calls())
	idB, r := a.playAU(trainee, "exam", quiz, "")
	if saved := r.body["saved"].(map[string]any); r.status != 200 || saved["passed"] != false || len(saved["responses"].(map[string]any)) != 0 {
		t.Fatalf("B's start: %d %v", r.status, r.body)
	}
	r = a.auDo(trainee, idB, "responses", map[string]any{"responses": map[string]string{"q1": "a"}})
	if res, _ := r.body["saved"].(map[string]any)["result"].(map[string]any); r.status != 200 || res["passed"] != true {
		t.Fatalf("B's pass: %d %v", r.status, r.body)
	}
	if after := a.me(trainee); after["xp"] != before["xp"] {
		t.Fatalf("XP %v then %v", before["xp"], after["xp"])
	}
	if got := a.waitingExams(admin); got != reviews {
		t.Fatalf("reviews %v then %v", reviews, got)
	}
	if _, rs := a.list(trainee, "/api/ranges"); len(rs) != 0 || len(a.ludus.Calls()) != calls {
		t.Fatalf("Ranges %v, %d Ludus calls", rs, len(a.ludus.Calls())-calls)
	}
	if learnAfter := sitting(); learnAfter != learnBefore {
		t.Fatalf("B's sitting changed: %s then %s", learnBefore, learnAfter)
	}
}

// An action that waits for its turn to write decides afresh once it has it: with the
// Assignment removed while it waited, it is refused and changes nothing.
func TestAWaitingActionIsRefusedOnceItsAccessWent(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.writeCourse("basics", basicsFiles())
	if r := a.approveCourse(admin, a.submitFolder(admin, "basics")); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "basics", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	id, _ := a.playAU(trainee, "basics", 2, "")
	arrived, release := a.holdQuery("turn")
	submitted := make(chan resp, 1)
	go func() {
		submitted <- a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "a", "q2": "a", "q3": "a"}})
	}()
	<-arrived
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", asg.body["id"]), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("remove the Assignment: %d %v", r.status, r.body)
	}
	release()
	if r := <-submitted; r.status != 409 {
		t.Fatalf("the waiting submission: %d %v", r.status, r.body)
	}
	if n := len(a.statementsOf("passed")) + len(a.statementsOf("failed")); n != 0 {
		t.Fatalf("the waiting submission was recorded: %v", a.verbs())
	}
}

// A relaunch racing a submission waits for it: the old submission's result and its state finish together,
// and the new launch shows them. A submission on a superseded launch, and its Close, change nothing.
func TestARelaunchWaitsForASubmissionAndSupersedesTheOldTab(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	id, _ := a.playAU(trainee, "basics", 2, "")
	arrived, release := a.holdQuery("PutDocument")
	submitted := make(chan resp, 1)
	go func() {
		submitted <- a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "a", "q2": "a", "q3": "a"}})
	}()
	<-arrived // its statement is made, nothing committed
	relaunched := make(chan resp, 1)
	go func() { relaunched <- a.launchAU(trainee, "basics", 2, nil) }()
	a.waitForWriter()
	release()
	sub, rl := <-submitted, <-relaunched
	if rl.status != 201 {
		t.Fatalf("the relaunch: %d %v", rl.status, rl.body)
	}
	r := a.auDo(trainee, rl.body["id"], "start", nil)
	result := r.body["saved"].(map[string]any)["result"]
	switch {
	case sub.status == 200 && result == nil:
		t.Fatalf("the submission answered 200 but the new launch has no result: %v", r.body)
	case sub.status != 200 && sub.status != 409:
		t.Fatalf("the submission: %d %v", sub.status, sub.body)
	}
	// The old tab, superseded: a submission and its Close change nothing.
	kept := a.kept()
	if r := a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "a", "q2": "a", "q3": "a"}}); r.status != 409 {
		t.Fatalf("a submission on the old tab: %d %v", r.status, r.body)
	}
	if r := a.auDo(trainee, id, "close", nil); r.status != 204 {
		t.Fatalf("close the old tab: %d %v", r.status, r.body)
	}
	if a.kept() != kept {
		t.Fatal("the old tab changed something")
	}
}

// Each action of each kind of activity answers as expected in turn: what is allowed once, what may be sent again, and what
// is refused after a completion or a pass; a Close ends it, and nothing works after.
func TestEachActionAnswersAsItsActivityStands(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	type step struct {
		action    string
		responses map[string]string
		status    int
	}
	for au, steps := range [][]step{
		{{"complete", nil, 200}, {"complete", nil, 200}, {"state", map[string]string{"run": "x"}, 409}},
		{{"state", map[string]string{"run": "r"}, 200}, {"responses", map[string]string{"run": "z"}, 400}, {"responses", map[string]string{"run": "x"}, 200}, {"complete", nil, 409}},
		{{"state", map[string]string{"q1": "a"}, 200}, {"responses", map[string]string{"q1": "a", "q2": "a", "q3": "b"}, 200},
			{"responses", map[string]string{"q1": "a", "q2": "a", "q3": "b"}, 200}, {"responses", map[string]string{"q1": "b", "q2": "b", "q3": "b"}, 409},
			{"state", map[string]string{"q1": "b"}, 409}},
	} {
		id, r := a.playAU(trainee, "basics", au, "")
		if r.status != 200 {
			t.Fatalf("start %d: %d %v", au, r.status, r.body)
		}
		for i, s := range steps {
			r := a.auDo(trainee, id, s.action, map[string]any{"responses": s.responses})
			if r.status != s.status {
				t.Fatalf("AU %d step %d (%s): %d %v", au, i, s.action, r.status, r.body)
			}
			if au == 2 && i == 1 {
				if res, _ := r.body["saved"].(map[string]any)["result"].(map[string]any); res["score"] != 0.67 || res["passed"] != true {
					t.Fatalf("the graded quiz: %v", r.body)
				}
			}
		}
		if r := a.auDo(trainee, id, "close", nil); r.status != 204 {
			t.Fatalf("close %d: %d %v", au, r.status, r.body)
		}
		if r := a.auDo(trainee, id, "complete", nil); r.status != 409 {
			t.Fatalf("complete %d once closed: %d %v", au, r.status, r.body)
		}
	}
}

// A page there only to read that has media opens in the Course player, where its media plays; its transcript
// is given with its own path, which images in it are relative to. A text-only page to read stays on the Course page.
func TestAReadOnlyPageWithMediaIsAnActivity(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	files := basicsFiles()
	files["course.yml"] += `  - kind: page
    key: watch
    title: Watch
    move_on: NotApplicable
    page: watch.md
    media:
      - file: media/demo.mp4
        alt: A terminal listing files
        transcript: notes/more/demo.md
  - kind: page
    key: aside
    title: Aside
    move_on: NotApplicable
    page: aside.md
`
	files["watch.md"], files["aside.md"] = "Watch this.\n", "Just text.\n"
	files["notes/more/demo.md"] = "![The listing](../shot.png)\n"
	files["notes/shot.png"] = "\x89PNG\r\n\x1a\n"
	a.writeCourse("basics", files)
	if r := a.approveCourse(admin, a.submitFolder(admin, "basics")); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "basics", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	learn := a.do("GET", "/api/learn/courses/basics", nil, "Cookie", trainee).body
	for _, u := range learn["units"].([]any) {
		if m := u.(map[string]any); m["key"] == "aside" && m["au"] != nil {
			t.Fatalf("a text-only page to read: %v", m)
		}
	}
	id, r := a.playAU(trainee, "basics", a.auIndex(trainee, "basics", "watch"), "")
	media, _ := r.body["media"].([]any)
	if r.status != 200 || len(media) != 1 || media[0].(map[string]any)["transcriptPath"] != "notes/more/demo.md" || r.body["moveOn"] != "NotApplicable" {
		t.Fatalf("the page with media: %d %v", r.status, r.body)
	}
	if r := a.do("GET", fmt.Sprintf("/api/learn/launches/%v/files/media/demo.mp4", id), nil, "Cookie", trainee); r.status != 200 {
		t.Fatalf("its video: %d", r.status)
	}
	if r := a.do("GET", fmt.Sprintf("/api/courses/%v/files/notes/shot.png", r.body["courseId"]), nil, "Cookie", trainee); r.status != 200 {
		t.Fatalf("the transcript's image: %d", r.status)
	}
}

// An action that waits for its turn to write resolves the person again once it has it: with their account
// disabled while it waited, it is refused.
func TestAQueuedActionIsRefusedOnceTheAccountIsDisabled(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	id, _ := a.playAU(trainee, "basics", 2, "")
	arrived, release := a.holdQuery("turn")
	second := make(chan resp, 1)
	go func() {
		second <- a.auDo(trainee, id, "state", map[string]any{"responses": map[string]string{"q1": "b"}})
	}()
	<-arrived
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "trainee@example.com")), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("disable: %d %v", r.status, r.body)
	}
	release()
	if r := <-second; r.status != 401 {
		t.Fatalf("the queued save: %d %v", r.status, r.body)
	}
}

// An action makes every read in its own transaction: starts on more launches than there are connections to the
// database, all at once, all finish.
func TestStartsOnMoreLaunchesThanConnectionsAllFinish(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	const n = 10
	var emails []string
	for i := range n {
		emails = append(emails, fmt.Sprintf("t%d@example.com", i))
	}
	var cookies []string
	for _, e := range emails {
		cookies = append(cookies, a.addPerson(e, false, false))
	}
	a.basicsAssigned(admin, emails...)
	var ids []any
	for _, c := range cookies {
		ids = append(ids, a.launchAU(c, "basics", 0, nil).body["id"])
	}
	results := make(chan resp, n)
	for i := range n {
		go func() { results <- a.auDo(cookies[i], ids[i], "start", nil) }()
	}
	for range n {
		select {
		case r := <-results:
			if r.status != 200 {
				t.Fatalf("a start: %d %v", r.status, r.body)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("the starts stalled")
		}
	}
}
