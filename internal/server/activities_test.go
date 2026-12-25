package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// mixedCourse is a Course with every kind of unit: two short pages on one file, a page with media, a knowledge
// check, a scored quiz, and a Range Unit on the starter's kali-desktop, in the short and the full form.
func mixedCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Mixed
units:
  - page: intro.md
    title: Before you start
  - kind: page
    key: watch
    title: Watch first
    page: watch.md
    media:
      - file: media/demo.mp4
        alt: A terminal running ls -l
        captions: media/demo.vtt
      - file: media/talk.mp3
        alt: A short talk on permissions
        transcript: media/talk.md
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - key: run
        prompt: Which letter lets the owner run a file?
        choices:
          - {key: r, text: r, feedback: "No: r lets them read it."}
          - {key: x, text: x, feedback: "Yes: x lets them run it."}
        answer: x
  - page: intro.md
  - kind: quiz
    key: final
    title: Final quiz
    pass_mark: 0.75
    questions:
      - key: q1
        prompt: What does chmod 600 leave the group?
        weight: 3
        choices: [{key: none, text: Nothing}, {key: read, text: Read}]
        answer: none
      - key: q2
        prompt: Who may change a file's mode?
        choices: [{key: owner, text: Its owner}, {key: anyone, text: Anyone}]
        answer: owner
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: A fixed flag, points: 5, answer: abc}
  - kind: range
    key: two
    title: Two
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: A fixed flag, points: 5, answer: abc}
`,
		"intro.md":       "# Intro\n",
		"watch.md":       "Watch this.\n",
		"media/demo.mp4": "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom\x00\x00\x00\x08free",
		"media/demo.vtt": "WEBVTT\n\n00:00.000 --> 00:01.000\nls -l\n",
		"media/talk.mp3": "ID3\x04\x00\x00\x00\x00\x00\x00\xff\xfb\x90\x64\x00",
		"media/talk.md":  "The talk, word for word.\n",
		"one.md":         "Do it.\n",
	}
}

// unitsByKey returns a Course version's units from the Courses list, by key, and their keys in order.
func unitsByKey(t *testing.T, c map[string]any) (map[string]map[string]any, []string) {
	t.Helper()
	out, keys := map[string]map[string]any{}, []string{}
	for _, u := range c["units"].([]any) {
		m := u.(map[string]any)
		k, _ := m["key"].(string)
		if _, dup := out[k]; dup || k == "" {
			t.Fatalf("unit key %q missing or repeated: %v", k, c["units"])
		}
		out[k], keys = m, append(keys, k)
	}
	return out, keys
}

func TestACourseDescribesEachActivityWithAKindAStableKeyAndItsMoveOnRule(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.published(admin, "kali-desktop")
	a.writeCourse("mixed", mixedCourse())
	if msg := a.problem(admin, "mixed"); msg != "" {
		t.Fatalf("Check: %s", msg)
	}
	if r := a.submitCourse(admin, "mixed"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	_, cs := a.courses(admin)
	us, keys := unitsByKey(t, cs[0])
	if strings.Join(keys, " ") != "page:intro.md watch practice page:intro.md:2 final one two" {
		t.Fatalf("keys: %v", keys)
	}
	for key, want := range map[string][2]string{
		"page:intro.md": {"page", "NotApplicable"}, "page:intro.md:2": {"page", "NotApplicable"}, "watch": {"page", "Completed"},
		"practice": {"knowledge_check", "Completed"}, "final": {"quiz", "CompletedAndPassed"}, "one": {"range", "Passed"}, "two": {"range", "Passed"},
	} {
		if us[key]["kind"] != want[0] || us[key]["move_on"] != want[1] {
			t.Errorf("%s: kind %v move_on %v, want %v", key, us[key]["kind"], us[key]["move_on"], want)
		}
	}
	media := us["watch"]["media"].([]any)
	if len(media) != 2 || media[0].(map[string]any)["captions"] != "media/demo.vtt" || media[1].(map[string]any)["transcript"] != "media/talk.md" {
		t.Fatalf("media: %v", media)
	}
	qs := us["final"]["questions"].([]any)
	if us["final"]["pass_mark"] != 0.75 || len(qs) != 2 || qs[0].(map[string]any)["weight"] != 3.0 || qs[1].(map[string]any)["weight"] != 1.0 || qs[1].(map[string]any)["answer"] != "owner" {
		t.Fatalf("quiz: %v", us["final"])
	}
	if us["one"]["pass_mark"] != 1.0 || us["two"]["pass_mark"] != 1.0 {
		t.Fatalf("Range Units: %v %v", us["one"], us["two"])
	}
	// Staff read every stored file, the media too.
	for _, p := range []string{"media/demo.mp4", "media/demo.vtt", "media/talk.mp3", "media/talk.md", "watch.md"} {
		if st, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/%s", cs[0]["id"], p), admin); st != 200 {
			t.Errorf("staff read %s: %d", p, st)
		}
	}

	// Unchanged, it is the same release; the same keys come back however often it is read.
	if r := a.submitCourse(admin, "mixed"); r.status != 200 || r.body["courseId"] != cs[0]["id"] {
		t.Fatalf("a release again: %d %v", r.status, r.body)
	}
}

func TestAQuizOnlyCourseIsOrdinaryLearningAndNeedsNoRange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("quiz-only", map[string]string{"course.yml": `title: Quiz only
units:
  - kind: quiz
    key: final
    title: Final quiz
    pass_mark: 0.5
    questions:
      - key: q1
        prompt: Is this a quiz?
        choices: [{key: y, text: "Yes"}, {key: n, text: "No"}]
        answer: y
`})
	if msg := a.problem(admin, "quiz-only"); msg != "" {
		t.Fatalf("Check: %s", msg)
	}
	if r := a.submitCourse(admin, "quiz-only"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	_, cs := a.courses(admin)
	if us, _ := unitsByKey(t, cs[0]); len(cs) != 1 || us["final"]["kind"] != "quiz" || us["final"]["move_on"] != "CompletedAndPassed" {
		t.Fatalf("Courses: %v", cs)
	}
	// An outline with no unit at all is refused.
	a.writeCourse("empty", map[string]string{"course.yml": "title: Empty\n"})
	if r := a.submitCourse(admin, "empty"); r.status != 422 || !strings.Contains(r.body["error"].(string), "no units") {
		t.Fatalf("empty: %d %v", r.status, r.body)
	}
}

func TestCourseSubmitRefusesABadActivityWithThePathAndTheFix(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.published(admin, "kali-desktop")

	with := func(pairs ...string) map[string]string {
		f := mixedCourse()
		for i := 0; i < len(pairs); i += 2 {
			if !strings.Contains(f["course.yml"], pairs[i]) {
				t.Fatalf("mixedCourse has no %q", pairs[i])
			}
			f["course.yml"] = strings.Replace(f["course.yml"], pairs[i], pairs[i+1], 1)
		}
		return f
	}
	file := func(p, body string) map[string]string {
		f := mixedCourse()
		if body == "" {
			delete(f, p)
		} else {
			f[p] = body
		}
		return f
	}
	quizWith := func(style, questions string) map[string]string {
		return map[string]string{"course.yml": "title: Q\nstyle: " + style + "\nunits:\n  - kind: quiz\n    key: q\n    title: Q\n    pass_mark: 1\n" + questions +
			"  - {key: r, title: R, blueprint: kali-desktop, instructions: r.md, checks: [{key: k, kind: flag, description: d, points: 1, answer: a}]}\n", "r.md": "R"}
	}
	question := func(is string) map[string]string {
		return quizWith("course", "    questions: [{key: a, prompt: P, "+is+"}]\n")
	}
	practice := func(is string) map[string]string {
		return map[string]string{"course.yml": "title: Q\nunits:\n  - {kind: knowledge_check, key: q, title: Q, questions: [{key: a, prompt: P, " + is + "}]}\n"}
	}
	quizOnly := func(style string) map[string]string {
		return map[string]string{"course.yml": "title: Q\nstyle: " + style + "\nunits:\n  - kind: quiz\n    key: q\n    title: Q\n    pass_mark: 1\n    questions:\n      - {key: a, prompt: Pick one, choices: [{key: y, text: y}, {key: n, text: n}], answer: y}\n"}
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		// Media
		"missing video":                         {file("media/demo.mp4", ""), "media/demo.mp4 is missing"},
		"missing captions":                      {file("media/demo.vtt", ""), "media/demo.vtt is missing"},
		"missing transcript":                    {file("media/talk.md", ""), "media/talk.md is missing"},
		"video without captions":                {with("        captions: media/demo.vtt\n", ""), "needs captions (a .vtt file) or a transcript"},
		"audio without transcript":              {with("        transcript: media/talk.md\n", ""), "the audio media/talk.mp3 needs a transcript"},
		"no text alternative":                   {with("        alt: A terminal running ls -l\n", ""), "needs alt"},
		"captions not WebVTT":                   {file("media/demo.vtt", "00:00 hello"), "media/demo.vtt is no WebVTT file with a cue"},
		"captions without a cue":                {file("media/demo.vtt", "WEBVTTbad"), "media/demo.vtt is no WebVTT file with a cue"},
		"captions with an empty cue":            {file("media/demo.vtt", "WEBVTT\n\n00:00.000 --> 00:01.000\n\n"), "media/demo.vtt is no WebVTT file with a cue"},
		"captions with a bare arrow":            {file("media/demo.vtt", "WEBVTT\n\n-->\n"), "media/demo.vtt is no WebVTT file with a cue"},
		"captions of timings alone":             {file("media/demo.vtt", "WEBVTT\n\n00:00.000 --> 00:01.000\n00:01.000 --> 00:02.000\n"), "media/demo.vtt is no WebVTT file with a cue that shows words"},
		"captions past 59 seconds":              {file("media/demo.vtt", "WEBVTT\n\n00:00.000 --> 00:60.000\nls lists files\n"), "media/demo.vtt is no WebVTT file with a cue that shows words"},
		"captions of a voice tag alone":         {file("media/demo.vtt", "WEBVTT\n\n00:00.000 --> 00:01.000\n<v Ann>\n"), "media/demo.vtt is no WebVTT file with a cue that shows words"},
		"captions of an unclosed voice tag":     {file("media/demo.vtt", "WEBVTT\n\n00:00.000 --> 00:01.000\n<v Ann ls lists files\n"), "media/demo.vtt is no WebVTT file with a cue that shows words"},
		"captions after an unclosed tag":        {file("media/demo.vtt", "WEBVTT\n\n00:00.000 --> 00:01.000\n<v Ann\nls lists files\n"), "media/demo.vtt is no WebVTT file with a cue that shows words"},
		"captions ending before they start":     {file("media/demo.vtt", "WEBVTT\n\n00:02.000 --> 00:01.000\nls lists files\n"), "media/demo.vtt is no WebVTT file with a cue that shows words"},
		"captions of an entity space":           {file("media/demo.vtt", "WEBVTT\n\n00:00.000 --> 00:01.000\n<b>&nbsp;</b>\n"), "media/demo.vtt is no WebVTT file with a cue that shows words"},
		"merged weight":                         {with("weight: 3", "<<: {weight: 1.9}"), "uses a YAML merge key (<<)"},
		"merged weight over 100":                {with("weight: 3", "<<: {weight: 100.9}"), "uses a YAML merge key (<<)"},
		"anchored pass mark":                    {with("pass_mark: 0.75", "pass_mark: &mark 0.75"), "uses a YAML anchor or alias"},
		"weight over 100":                       {with("weight: 3", "weight: 101"), "weight 101 is not a whole number from 1 to 100"},
		"pass mark past 1 in decoding":          {with("pass_mark: 0.75", "pass_mark: 1.0000000000000001"), "quiz \"final\": pass_mark"},
		"pass mark past hundredths in decoding": {with("pass_mark: 0.75", "pass_mark: 0.75000000000000001"), "quiz \"final\": pass_mark"},
		"weight written in hex":                 {with("weight: 3", "weight: 0x3"), "weight 0x3 is not a whole number"},
		"blank transcript":                      {file("media/talk.md", "  \n\n"), "transcript media/talk.md is empty"},
		"page is course.yml":                    {with("    page: watch.md\n", "    page: course.yml\n"), "course.yml holds the Course's answers"},
		"page is ./course.yml":                  {with("    page: watch.md\n", "    page: ./course.yml\n"), "course.yml holds the Course's answers"},
		"instructions are course.yml":           {with("instructions: one.md", "instructions: course.yml"), "course.yml holds the Course's answers"},
		"image of course.yml":                   {file("watch.md", "![the answers](course.yml)\n"), "course.yml holds the Course's answers"},
		"transcript is course.yml":              {with("transcript: media/talk.md", "transcript: media/../course.yml"), "is not a Markdown (.md) file"},
		"fractional weight":                     {with("weight: 3", "weight: 1.9"), "weight 1.9 is not a whole number from 1 to 100"},
		"fractional weight over 100":            {with("weight: 3", "weight: 100.9"), "weight 100.9 is not a whole number"},
		"tiny pass mark":                        {with("pass_mark: 0.75", "pass_mark: 0.000000000001"), "pass_mark 1e-12 is not a share"},
		"pass mark past hundredths":             {with("pass_mark: 0.75", "pass_mark: 0.750000000001"), "pass_mark 0.750000000001 is not a share"},
		"submits 0 on a quiz":                   {with("    pass_mark: 0.75\n", "    pass_mark: 0.75\n    submits: 0\n"), "a quiz does not take submits"},
		"empty blueprint on a quiz":             {with("    pass_mark: 0.75\n", "    pass_mark: 0.75\n    blueprint: \"\"\n"), "a quiz does not take blueprint"},
		"pass_mark 0 on a page":                 {with("    page: watch.md\n", "    page: watch.md\n    pass_mark: 0\n"), "a page does not take pass_mark"},
		"empty questions":                       {quizWith("ctf", "    questions: []\n"), "quiz \"q\" needs questions"},
		"captions not .vtt":                     {with("captions: media/demo.vtt", "captions: media/talk.md"), "is not a WebVTT (.vtt) file"},
		"not media":                             {with("file: media/demo.mp4", "file: media/demo.vtt"), "is not audio or video"},
		"media outside":                         {with("file: media/demo.mp4", "file: ../demo.mp4"), "a Course uses only its own files"},
		// Scores
		"zero weight":                 {with("weight: 3", "weight: 0"), "weight 0 is not a whole number from 1 to 100"},
		"negative weight":             {with("weight: 3", "weight: -2"), "weight -2"},
		"quiz without pass mark":      {with("    pass_mark: 0.75\n", ""), "pass_mark 0 is not a share"},
		"zero pass mark":              {with("pass_mark: 0.75", "pass_mark: 0"), "pass_mark 0 is not a share"},
		"pass mark over 1":            {with("pass_mark: 0.75", "pass_mark: 1.5"), "pass_mark 1.5"},
		"pass mark too precise":       {with("pass_mark: 0.75", "pass_mark: 0.755"), "in hundredths"},
		"NaN pass mark":               {with("pass_mark: 0.75", "pass_mark: .nan"), "pass_mark NaN"},
		"weight on a knowledge check": {with("prompt: Which letter", "weight: 2\n        prompt: Which letter"), "takes no weight"},
		// Wrong fields
		"unknown kind":                     {with("kind: knowledge_check", "kind: video"), "kind \"video\" is not page, knowledge_check, quiz, flashcards, or range"},
		"checks on a quiz":                 {with("    pass_mark: 0.75\n", "    pass_mark: 0.75\n    checks: [{key: k, kind: flag, description: d, points: 1, answer: a}]\n"), "a quiz does not take checks"},
		"media on a short page":            {with("  - page: intro.md\n    title: Before you start\n", "  - page: intro.md\n    title: Before you start\n    media: [{file: media/demo.mp4, alt: x, captions: media/demo.vtt}]\n"), "write kind: page and a key to give it media"},
		"move_on on a short page":          {with("  - page: intro.md\n    title: Before you start\n", "  - page: intro.md\n    title: Before you start\n    move_on: Completed\n"), "give it move_on"},
		"questions without a kind":         {with("  - key: one\n", "  - key: one\n    questions: [{key: a, prompt: A, choices: [{key: y, text: y}, {key: n, text: n}], answer: y}]\n"), "does not take questions"},
		"Range Unit not Passed":            {with("  - kind: range\n", "  - kind: range\n    move_on: Completed\n"), "so it is Passed"},
		"knowledge check Passed":           {with("    key: practice\n", "    key: practice\n    move_on: Passed\n"), "move_on \"Passed\" is not one a knowledge check takes"},
		"unknown move_on":                  {with("    key: final\n", "    key: final\n    move_on: Sometimes\n"), "Sometimes"},
		"unknown choice field":             {with("{key: none, text: Nothing}", "{key: none, text: Nothing, correct: true}"), "correct"},
		"page without a file":              {with("    page: watch.md\n", ""), "needs page, a Markdown file"},
		"knowledge check without feedback": {with("{key: r, text: r, feedback: \"No: r lets them read it.\"}", "{key: r, text: r}"), "needs feedback"},
		"one choice":                       {with("choices: [{key: owner, text: Its owner}, {key: anyone, text: Anyone}]", "choices: [{key: owner, text: Its owner}]"), "needs from 2 to 12 choices"},
		"key with a colon":                 {with("key: watch", "key: \"page:intro.md\""), "needs a key of letters"},
		// Fill-in and ordering questions
		"unknown question kind":      {with("        weight: 3\n", "        weight: 3\n        kind: essay\n"), "kind \"essay\" is not choice, fill_in, or ordering"},
		"fill-in with choices":       {with("      - key: q2\n", "      - key: q2\n        kind: fill_in\n"), "a fill-in has no choices"},
		"fill-in without answers":    {question("kind: fill_in"), "needs from 1 to 20 answers"},
		"fill-in with one answer":    {question("kind: fill_in, answer: a"), "a fill-in takes answers, a list"},
		"the same answer twice":      {question("kind: fill_in, answers: [ls -l, ' LS   -l ']"), "answer 2 is the same as answer 1"},
		"an empty answer":            {question("kind: fill_in, answers: [ls, ' ']"), "answer 2 is empty"},
		"ordering with an answer":    {question("kind: ordering, answer: a, choices: [{key: a, text: A}, {key: b, text: B}]"), "an ordering takes no answer"},
		"flashcards without a card":  {map[string]string{"course.yml": "title: Q\nunits: [{kind: flashcards, key: q, title: Q}]\n"}, "needs from 1 to 200 cards"},
		"a flashcard without a back": {map[string]string{"course.yml": "title: Q\nunits: [{kind: flashcards, key: q, title: Q, cards: [{key: a, front: F}]}]\n"}, "card 1 needs a back"},
		"two flashcards of one key":  {map[string]string{"course.yml": "title: Q\nunits: [{kind: flashcards, key: q, title: Q, cards: [{key: a, front: F, back: B}, {key: a, front: G, back: B}]}]\n"}, "used twice"},
		"a quiz as a sheet":          {map[string]string{"course.yml": "title: Q\nunits: [{kind: quiz, key: q, title: Q, pass_mark: 1, sheet: true, questions: [{key: a, prompt: P, answer: a, choices: [{key: a, text: A}, {key: b, text: B}]}]}]\n"}, "a quiz does not take sheet"},
		"a diagram without a text":   {map[string]string{"course.yml": "title: Q\nunits: [{page: a.md, title: A}]\n", "a.md": "```diagram\nKali -> Server\n```\n"}, "diagram 1: line 1: a diagram starts with alt:"},
		"an order with a gap":        {question("kind: ordering, orders: [a], choices: [{key: a, text: A}, {key: b, text: B}]"), "order 1 does not name each choice's key once"},
		"the first order again":      {question("kind: ordering, orders: [\"a, b\"], choices: [{key: a, text: A}, {key: b, text: B}]"), "order 1 is there already"},
		"steps of one text":          {question("kind: ordering, choices: [{key: a, text: A}, {key: b, text: ' a'}]"), "choice 2 says the same as an earlier one"},
		"practice needs feedback":    {practice("kind: fill_in, answers: [x]"), "needs feedback, shown once it is answered"},
		"answers on single choice":   {with("        answer: owner\n", "        answer: owner\n        answers: [a]\n"), "answers are for kind: fill_in"},
		"feedback on a step":         {practice("kind: ordering, feedback: f, choices: [{key: a, text: A, feedback: no}, {key: b, text: B}]"), "a step has no feedback of its own"},
		// Duplicate IDs
		"unit key twice":      {with("key: final", "key: watch"), "the unit key \"watch\" is used twice"},
		"Range key of a quiz": {with("key: two", "key: final"), "the unit key \"final\" is used twice"},
		"question key twice":  {with("key: q2", "key: q1"), "the question key \"q1\" is used twice"},
		"choice key twice":    {with("{key: anyone, text: Anyone}", "{key: owner, text: Anyone}"), "the choice key \"owner\" is used twice"},
		"answer not a choice": {with("answer: owner", "answer: nobody"), "answer \"nobody\" is not the key of one of its choices"},
		// Assessed styles need a Range Unit
		"unassessed CTF":  {quizOnly("ctf"), "a CTF (style: ctf) is assessed only by its Range Units, and it has none: add a Range Unit"},
		"unassessed Exam": {quizOnly("exam"), "an Exam (style: exam) is assessed only by its Range Units, and it has none: add a Range Unit"},
	} {
		a.writeCourse("bad", c.files)
		r := a.submitCourse(admin, "bad")
		msg, _ := r.body["error"].(string)
		if r.status != 422 || !strings.Contains(msg, c.want) || !strings.HasPrefix(msg, "courses/bad/") {
			t.Errorf("%s: want 422 naming %q, got %d %v", name, c.want, r.status, r.body)
		}
		if got := a.problem(admin, "bad"); got != msg {
			t.Errorf("%s: Check says %q, the release %q", name, got, msg)
		}
	}
	if _, cs := a.courses(admin); len(cs) != 0 {
		t.Fatalf("a refused Submit recorded something: %v", cs)
	}
}

// pagedCourse is a Course a Trainee can take today: short pages on one file twice, an explicit page, and a Range Unit.
func pagedCourse() map[string]string {
	f := goodCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "units:\n  - page: pages/intro.md\n",
		"units:\n  - page: pages/intro.md\n  - kind: page\n    key: notes\n    title: Notes\n    page: pages/intro.md\n    move_on: NotApplicable\n  - page: pages/intro.md\n", 1)
	return f
}

func TestAPageIsNeverLaunchedOrSubmittedAsARangeUnit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	trainee := a.addPerson("trainee@example.com", false, false)
	a.publicCourse(admin, "good", pagedCourse())

	r := a.learn(trainee, "good")
	var kinds, keys []string
	for _, u := range r.body["units"].([]any) {
		u := u.(map[string]any)
		kinds, keys = append(kinds, u["kind"].(string)), append(keys, u["key"].(string))
		if u["kind"] == "page" && (u["blueprint"] != nil || u["text"] == nil) {
			t.Fatalf("a page as the Trainee sees it: %v", u)
		}
	}
	if strings.Join(kinds, " ") != "page page page range" || strings.Join(keys, " ") != "page:pages/intro.md notes page:pages/intro.md:2 one" {
		t.Fatalf("units: %v %v", kinds, keys)
	}
	for _, key := range []string{"page:pages/intro.md", "notes", "page:pages/intro.md:2"} {
		if r := a.launchUnit(trainee, "good", key); r.status != 404 {
			t.Fatalf("launch the page %s: %d %v", key, r.status, r.body)
		}
		if r := a.submitUnit(trainee, "good", key, nil); r.status != 404 { // no Range Unit AU to submit on
			t.Fatalf("submit the page %s: %d %v", key, r.status, r.body)
		}
	}
	if rs := a.ranges(trainee); len(rs) != 0 {
		t.Fatalf("a page launched a Range: %v", rs)
	}
	if r := a.launchUnit(trainee, "good", "one"); r.status != 202 {
		t.Fatalf("launch the Range Unit: %d %v", r.status, r.body)
	}
}

// Now that the Course player plays media, knowledge checks and quizzes, a Course holding them is approved
// like any other; the Course file route still serves a Trainee only images.
func TestACourseWithActivitiesIsApprovedNowThatThePlayerPlaysThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	trainee := a.addPerson("trainee@example.com", false, false)
	a.writeCourse("mixed", mixedCourse())
	id := a.submitCourse(admin, "mixed").body["courseId"]
	_, cs := a.courses(admin)
	if blocks := cs[0]["blocks"].([]any); len(blocks) != 0 {
		t.Fatalf("blocks: %v", blocks)
	}
	if r := a.learn(trainee, "mixed"); r.status != 404 {
		t.Fatalf("a Trainee sees the Candidate: %d %v", r.status, r.body)
	}
	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	for _, p := range []string{"media/demo.mp4", "media/demo.vtt", "media/talk.md", "course.yml"} {
		if st, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/%s", id, p), trainee); st != 404 {
			t.Fatalf("a Trainee reads %s: %d", p, st)
		}
	}
}

func TestAPassMarkInHundredthsIsAcceptedAndFieldsLeftOutAreNotRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("q", map[string]string{"course.yml": "title: Q\nunits:\n  - kind: quiz\n    key: q\n    title: Q\n    pass_mark: 0.29\n    questions:\n      - {key: a, prompt: Pick one, weight: 100, choices: [{key: y, text: y}, {key: n, text: n}], answer: y}\n"})
	if r := a.submitCourse(admin, "q"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
}

func TestARequiredPageIsApprovedAndAnAllInformationalCourseWarns(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)

	// A page a Trainee must complete is recorded by the Course player, beside a Range Unit or alone.
	for name, extra := range map[string]string{"beside a Range Unit": "", "alone": "drop"} {
		f := pagedCourse()
		f["course.yml"] = strings.Replace(f["course.yml"], "    move_on: NotApplicable\n", "", 1)
		if extra == "drop" {
			f["course.yml"] = "title: Notes\nunits:\n  - kind: page\n    key: notes\n    title: Notes\n    page: pages/intro.md\n"
		}
		slug := "required" + extra // a Course of its own, as the two are of different styles
		a.writeCourse(slug, f)
		id := a.submitCourse(admin, slug).body["courseId"]
		c := a.courseVersions(admin, slug)
		last := c[len(c)-1]
		if len(last["blocks"].([]any)) != 0 {
			t.Fatalf("%s: blocks %v", name, last["blocks"])
		}
		if r := a.approveCourse(admin, id); r.status != 200 {
			t.Fatalf("%s: approve: %d %v", name, r.status, r.body)
		}
	}

	// Short pages alone: Approval is allowed, with a warning that there is nothing to do.
	a.writeCourse("reading", map[string]string{"course.yml": "title: Reading\nunits:\n  - page: a.md\n", "a.md": "Read me.\n"})
	id := a.submitCourse(admin, "reading").body["courseId"]
	v := a.courseVersions(admin, "reading")[0]
	if !strings.Contains(fmt.Sprint(v["warnings"]), "Every unit is NotApplicable") || len(v["blocks"].([]any)) != 0 {
		t.Fatalf("an all-informational Candidate: %v %v", v["warnings"], v["blocks"])
	}
	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve it: %d %v", r.status, r.body)
	}
	a.writeCourse("reading", pagedCourse())
	a.submitCourse(admin, "reading")
	if v := a.courseVersions(admin, "reading")[1]; strings.Contains(fmt.Sprint(v["warnings"]), "Every unit is NotApplicable") {
		t.Fatalf("a Range Unit still warns: %v", v["warnings"])
	}
}

func TestPathsAreStoredAsTheFilesTheyNameSoEveryTextShows(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	trainee := a.addPerson("trainee@example.com", false, false)
	f := goodCourse()
	f["course.yml"] = strings.Replace(strings.Replace(f["course.yml"], "- page: pages/intro.md", "- page: ./pages/intro.md", 1), "instructions: one.md", "instructions: ./one.md", 1)
	a.publicCourse(admin, "good", f)
	r := a.learn(trainee, "good")
	page, unit := unitOf(r.body, 0), unitOf(r.body, 1)
	if page["key"] != "page:./pages/intro.md" || page["page"] != "pages/intro.md" || !strings.Contains(fmt.Sprint(page["text"]), "# Intro") ||
		unit["instructions"] != "one.md" || !strings.Contains(fmt.Sprint(unit["text"]), "Do it.") {
		t.Fatalf("Learn: %v %v", page, unit)
	}
	m := mixedCourse()
	m["course.yml"] = strings.Replace(m["course.yml"], "transcript: media/talk.md", "transcript: ./media/talk.md", 1)
	a.writeCourse("mixed", m)
	a.submitCourse(admin, "mixed")
	us, _ := unitsByKey(t, a.courseVersions(admin, "mixed")[0])
	if tr := us["watch"]["media"].([]any)[1].(map[string]any)["transcript"]; tr != "media/talk.md" {
		t.Fatalf("the transcript is stored as %v", tr)
	}
}

func TestAnExamIsTakenReviewedAndSignedOff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))

	x := a.assignments(admin)[asg.(float64)]
	if units := x["units"].([]any); len(units) != 2 || units[0].(map[string]any)["key"] != "one" || units[1].(map[string]any)["key"] != "two" {
		t.Fatalf("the Assignment's units: %v", x)
	}
	a.examTaken(admin, trainee, courseID, tid)
	_, list := a.reviews(instructor)
	if len(list) != 1 || list[0]["submits"] != 3.0 || list[0]["submitsAllowed"] != 3.0 {
		t.Fatalf("Reviews: %v", list)
	}
	r := a.review(instructor, asg, tid)
	units := r.body["units"].([]any)
	if r.status != 200 || len(units) != 2 || units[0].(map[string]any)["key"] != "one" || units[1].(map[string]any)["key"] != "two" {
		t.Fatalf("the review: %d %v", r.status, r.body)
	}
	if r := a.signOff(instructor, asg, tid, "passed", ""); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	if a.xp(trainee) != 20 {
		t.Fatalf("XP: %v", a.xp(trainee))
	}
	if us := a.traineeUnits(admin, courseID, tid); len(us) != 2 || us["one"]["passedAt"] == nil || us["two"]["passedAt"] == nil {
		t.Fatalf("progress: %v", us)
	}
}

func TestAnUnsignedExamResultNeverShowsInTheOrdinaryCourseThatReplacesIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	a.examTaken(admin, trainee, courseID, tid)

	// The next version is an ordinary Course: a page keyed as the Exam's first Range Unit, and its second Range Unit.
	f := examCourse()
	f["course.yml"] = strings.Replace(strings.Replace(f["course.yml"], "style: exam\n", "", 1),
		"  - key: one\n    title: One\n    blueprint: kali-desktop\n    instructions: one.md\n    checks:\n      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc, hints: [Think of abc]}\n",
		"  - kind: page\n    key: one\n    title: One\n    page: one.md\n    move_on: NotApplicable\n", 1)
	f["course.yml"] = strings.Replace(f["course.yml"], "    submits: 2\n", "", 1)
	a.writeCourse("exam", f)
	next := a.submitCourse(admin, "exam").body["courseId"]
	approved := a.approveCourse(admin, next)
	r := a.learn(trainee, "exam")
	if approved.status != 204 {
		// Refused: the sitting stays as it was, ready for review.
		if rv := a.review(admin, asg, tid); rv.status != 200 || len(rv.body["units"].([]any)) != 2 {
			t.Fatalf("after a refused replacement (%d %v), the review: %d %v", approved.status, approved.body, rv.status, rv.body)
		}
		return
	}
	body := fmt.Sprint(r.body)
	for _, u := range r.body["units"].([]any) {
		u := u.(map[string]any)
		if at, _ := u["attempts"].([]any); len(at) != 0 {
			t.Fatalf("unit %v carries Attempts: %v", u["key"], u["attempts"])
		}
	}
	if strings.Contains(body, "Think of abc") || strings.Contains(body, "gradedAt") {
		t.Fatalf("the ordinary Course shows the unsigned Exam result: %s", body)
	}
}

func TestCaptionsWithAWordedCueInAnyWebVTTLayoutAreAccepted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	for name, vtt := range map[string]string{
		"cue with an id":          "WEBVTT\n\nintro\n00:00.000 --> 00:01.000\nls lists files\n",
		"note then a cue":         "WEBVTT - a demo\n\nNOTE made by hand\n\n00:00:00.000 --> 00:00:01.000 align:start\nls lists files\n",
		"voice tag with text":     "WEBVTT\n\n00:00.000 --> 00:01.000\n<v Ann>ls lists files\n",
		"an entity as the words":  "WEBVTT\n\n00:00.000 --> 00:01.000\n&lt;Enter&gt;\n",
		"CRLF and an empty first": "WEBVTT\r\n\r\n00:00.000 --> 00:01.000\r\n\r\n00:01.000 --> 00:02.000\r\n<v Ann>ls lists files\r\n",
	} {
		f := mixedCourse()
		f["media/demo.vtt"] = vtt
		a.writeCourse("mixed", f)
		if r := a.submitCourse(admin, "mixed"); r.status != 200 {
			t.Fatalf("%s: %d %v", name, r.status, r.body)
		}
	}
}
