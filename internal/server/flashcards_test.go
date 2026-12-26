package server_test

import (
	"testing"
	"time"
)

// Flashcards are practice: a missed card comes again the next day, a known one later each time, and nothing is scored.
// A page marked as a sheet opens in the player, which prints it.
func TestFlashcardsComeAgainAndASheetIsAnActivity(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	files := basicsFiles()
	files["course.yml"] += `  - kind: flashcards
    key: cards
    title: Commands
    cards:
      - {key: ls, front: List files, back: ls}
      - {key: pwd, front: Print the working directory, back: pwd}
  - kind: page
    key: sheet
    title: Commands on one page
    move_on: NotApplicable
    page: sheet.md
    sheet: true
`
	files["sheet.md"] = "| Command | What |\n| --- | --- |\n| ls | List files |\n"
	a.writeCourse("basics", files)
	if r := a.approveCourse(admin, a.submitFolder(admin, "basics")); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "basics", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	if _, r := a.playAU(trainee, "basics", a.auIndex(trainee, "basics", "sheet"), ""); r.status != 200 || r.body["sheet"] != true {
		t.Fatalf("the sheet: %d %v", r.status, r.body)
	}
	open := func() (any, []any) {
		t.Helper()
		id, r := a.playAU(trainee, "basics", a.auIndex(trainee, "basics", "cards"), "Normal")
		cards, _ := r.body["cards"].([]any)
		if r.status != 200 || len(cards) != 2 {
			t.Fatalf("the cards: %d %v", r.status, r.body)
		}
		return id, cards
	}
	due := func(cards []any) (out [2]bool) {
		for i, c := range cards {
			out[i] = c.(map[string]any)["due"] == true
		}
		return
	}
	say := func(id any, card, what string) []any {
		t.Helper()
		r := a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{card: what}})
		if r.status != 200 {
			t.Fatalf("%s %s: %d %v", card, what, r.status, r.body)
		}
		return r.body["cards"].([]any)
	}
	// What Home says comes again: of nobody else, and nothing before a card was seen.
	home := func(want int) {
		t.Helper()
		got := 0
		cards, _ := a.home(trainee)["cards"].([]any)
		for _, c := range cards {
			c := c.(map[string]any)
			if c["course"] != "basics" || c["unit"] != "cards" || c["title"] != "Commands" || c["version"] == nil {
				t.Fatalf("Home's cards: %v", c)
			}
			got += int(c["count"].(float64))
		}
		if got != want {
			t.Fatalf("Home says %d cards come again, want %d", got, want)
		}
		if o := a.home(admin)["cards"]; o != nil {
			t.Fatalf("somebody else's Home: %v", o)
		}
	}
	id, cards := open()
	home(0)
	if due(cards) != [2]bool{true, true} {
		t.Fatalf("new cards: %v", cards)
	}
	for card, what := range map[string]string{"ls": "maybe", "cd": "knew"} {
		if r := a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{card: what}}); r.status != 400 {
			t.Fatalf("%s %s: %d", card, what, r.status)
		}
	}
	say(id, "ls", "missed")
	if n := len(a.statementsOf("completed")); n != 0 {
		t.Fatalf("completed %d times with a card not seen", n)
	}
	cards = say(id, "pwd", "knew")
	if n := len(a.statementsOf("completed")); n != 1 || len(a.statementsOf("answered")) != 0 {
		t.Fatalf("completed %d times once both were seen: %v", n, a.verbs())
	}
	// Known in the same sitting after it was missed, it still comes again the next day.
	if cards = say(id, "ls", "knew"); due(cards) != [2]bool{} || cards[0].(map[string]any)["missed"] != true {
		t.Fatalf("both seen: %v", cards)
	}
	for _, step := range []struct {
		after time.Duration
		want  [2]bool
	}{{25 * time.Hour, [2]bool{true, false}}, {48 * time.Hour, [2]bool{true, true}}} {
		a.advance(step.after)
		n := 0
		for _, d := range step.want {
			if d {
				n++
			}
		}
		home(n)
		if _, cards = open(); due(cards) != step.want {
			t.Fatalf("after %v: %v, want due %v", step.after, cards, step.want)
		}
	}
	id, _ = open()
	say(id, "ls", "knew")  // for the first time since it was missed: three days
	say(id, "pwd", "knew") // for the second: seven
	a.advance(73 * time.Hour)
	if _, cards = open(); due(cards) != [2]bool{true, false} {
		t.Fatalf("three days later: %v", cards)
	}
	home(1)
}
