package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// Flashcards are practice apart from questions: the learner turns a card and says whether they knew it. Nothing is
// scored. A card they missed comes again the next day, and one they knew after a longer time each time they know it.

const (
	maxCards = 200
	maxFront = 500
	maxBack  = 1000
)

// What a learner says of a card.
const (
	cardKnew   = "knew"
	cardMissed = "missed"
)

// auCard is where a card stands: how often in a row they knew it, and when it comes again.
type auCard struct {
	Knew int       `json:"knew"`
	Next time.Time `json:"next"`
}

// cardDays is after how many days a card comes again, by how often in a row they knew it; the last stands for more.
var cardDays = []int{1, 3, 7, 21, 60}

func checkCards(u *api.CourseUnit) error {
	if len(u.Cards) == 0 || len(u.Cards) > maxCards {
		return on("cards", "flashcards %q needs from 1 to %d cards", u.Key, maxCards)
	}
	seen := map[string]bool{}
	for i := range u.Cards {
		c := &u.Cards[i]
		where, field := fmt.Sprintf("flashcards %q, card %d", u.Key, i+1), fmt.Sprintf("cards/%d/", i)
		c.Front, c.Back = strings.TrimSpace(c.Front), strings.TrimSpace(c.Back)
		switch {
		case !folderName.MatchString(c.Key):
			return on(field+"key", "%s needs a key of letters, digits, '.', '_', and '-'", where)
		case seen[c.Key]:
			return on(field+"key", "%s: the card key %q is used twice", where, c.Key)
		case c.Front == "" || utf8.RuneCountInString(c.Front) > maxFront:
			return on(field+"front", "%s needs a front of at most %d characters", where, maxFront)
		case c.Back == "" || utf8.RuneCountInString(c.Back) > maxBack:
			return on(field+"back", "%s needs a back of at most %d characters", where, maxBack)
		}
		seen[c.Key] = true
	}
	return nil
}

// turn keeps what the learner said of some cards, and completes the unit once they saw each.
func (r *auRun) turn(ctx context.Context, said map[string]string) error {
	if err := r.open(); err != nil {
		return err
	}
	if r.s.Mode != cmi5.Normal {
		return errAUReview
	}
	for k, s := range said {
		if s != cardKnew && s != cardMissed || !slices.ContainsFunc(r.st.Learner.Cards, func(c api.Card) bool { return c.Key == k }) {
			return &AUError{http.StatusBadRequest, "An answer names a card this activity does not have."}
		}
	}
	now := r.now().UTC()
	if err := r.change(ctx, func(d *auDoc) {
		if d.Cards == nil {
			d.Cards = map[string]auCard{}
		}
		for k, s := range said {
			was, seen := d.Cards[k]
			c := auCard{}
			switch {
			case s == cardMissed:
			case seen && now.Before(was.Next):
				// Shown again in the same sitting, as they missed it before, or practised ahead: it comes back as planned.
				c = was
			default:
				c.Knew = was.Knew + 1
			}
			if c.Next.IsZero() {
				c.Next = now.AddDate(0, 0, cardDays[min(c.Knew, len(cardDays)-1)])
			}
			d.Cards[k] = c
		}
	}); err != nil {
		return err
	}
	if len(r.doc.Cards) == len(r.st.Learner.Cards) {
		return r.complete(ctx)
	}
	return nil
}

// cards are the unit's flashcards as the learner has them now.
func (r *auRun) cards() (out []api.AUCard) {
	now := r.now()
	for _, c := range r.st.Learner.Cards {
		a := api.AUCard{Key: c.Key, Front: c.Front, Back: c.Back, Due: true}
		if was, seen := r.doc.Cards[c.Key]; seen {
			a.Due, a.Next, a.Missed = !now.Before(was.Next), &was.Next, was.Knew == 0
		}
		out = append(out, a)
	}
	return out
}

func (r *auRun) now() time.Time {
	if r.c == nil { // a local check
		return time.Now()
	}
	return r.c.Now()
}

// DueCards are the flashcards that come again by now, of the Courses in cs that the person may take today. A card never
// seen is not one of them: the Course's own outline leads to those.
func (c *Catalog) DueCards(ctx context.Context, personID int64, cs []api.LearnCourse) ([]api.DueCards, error) {
	q := db.Or(ctx, c.pool)
	rows, err := q.ListPersonStates(ctx, db.ListPersonStatesParams{PersonID: personID, DocID: auStateID})
	if err != nil {
		return nil, err
	}
	now := c.Now()
	var out []api.DueCards
	for _, r := range rows {
		i := slices.IndexFunc(cs, func(co api.LearnCourse) bool { return co.ID == r.CourseID && co.Exam == nil && co.State == "open" })
		if i < 0 {
			continue
		}
		var doc auDoc
		if err := json.Unmarshal(r.Content, &doc); err != nil {
			return nil, err
		}
		n := 0
		for _, card := range doc.Cards {
			if !now.Before(card.Next) {
				n++
			}
		}
		if n == 0 {
			continue
		}
		p, err := c.playable(ctx, q, r.CourseID)
		if err != nil {
			return nil, err
		}
		au := slices.IndexFunc(p.course.AUs, func(x cmi5.AU) bool { return x.ID == r.Activity })
		if au < 0 {
			continue
		}
		co, key := &cs[i], p.m.AUs[au].Key
		if u := slices.IndexFunc(co.Units, func(u api.LearnUnit) bool { return u.Key == key }); u >= 0 {
			out = append(out, api.DueCards{Course: co.Slug, Version: co.ID, Style: co.Style, CourseTitle: co.Title, Unit: key, Title: co.Units[u].Title, Count: n})
		}
	}
	slices.SortFunc(out, func(a, b api.DueCards) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.CourseTitle, b.CourseTitle), cmp.Compare(a.Unit, b.Unit))
	})
	return out, nil
}
