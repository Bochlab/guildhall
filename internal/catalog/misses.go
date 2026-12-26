package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// CourseMisses is what the learners on Course version id get wrong, or those of one Class (0 for everyone).
func (c *Catalog) CourseMisses(ctx context.Context, id, class int64) (api.CourseMisses, error) {
	q := db.Or(ctx, c.pool)
	out := api.CourseMisses{Classes: []api.MissClass{}, Rows: []api.Miss{}}
	co, err := q.GetCourse(ctx, id)
	if err != nil {
		return out, db.NoRow(err, ErrNoCourse)
	}
	var units []api.CourseUnit
	if co.Units != nil {
		if units, err = Units(co.Units); err != nil {
			return out, err
		}
	}
	people, err := q.ListPeople(ctx)
	if err != nil {
		return out, err
	}
	names, err := classNames(ctx, q)
	if err != nil {
		return out, err
	}
	in, err := readMembers(ctx, q)
	if err != nil {
		return out, err
	}
	learner := map[int64]bool{}
	for _, p := range people {
		if !p.Deleting && !p.IsAdmin && !p.IsInstructor && !p.IsAuthor { // staff try things out, and know the answers
			learner[p.ID] = true
		}
	}
	type thing struct {
		unit, key string
		check     bool
	}
	got := map[thing]map[int64]bool{} // who tried it, and whether they ever got it
	classes := map[int64]bool{}
	count := func(t thing, person int64, right bool) {
		if !learner[person] {
			return
		}
		for _, id := range in[person] {
			classes[id] = true
		}
		if class != 0 && !slices.Contains(in[person], class) {
			return
		}
		if got[t] == nil {
			got[t] = map[int64]bool{}
		}
		got[t][person] = got[t][person] || right
	}
	answers, err := q.VersionAnswers(ctx, id)
	if err != nil {
		return out, err
	}
	for _, a := range answers {
		count(thing{a.Unit, a.Question, false}, a.PersonID, a.Got == 1)
	}
	attempts, err := q.VersionResults(ctx, db.VersionResultsParams{CourseID: id, Exam: co.Style == "exam"})
	if err != nil {
		return out, err
	}
	for _, a := range attempts {
		var results []api.CheckResult
		if err := json.Unmarshal(a.Results, &results); err != nil {
			return out, err
		}
		for _, r := range results {
			count(thing{a.Unit, r.Key, true}, a.PersonID, r.Passed)
		}
	}
	for id := range classes {
		out.Classes = append(out.Classes, api.MissClass{ID: id, Name: names[id]})
	}
	slices.SortFunc(out.Classes, func(a, b api.MissClass) int { return cmp.Compare(a.Name, b.Name) })
	add := func(u api.CourseUnit, key, text string, check bool) {
		who := got[thing{u.Key, key, check}]
		if len(who) == 0 {
			return
		}
		m := api.Miss{Unit: u.Key, UnitTitle: cmp.Or(u.Title, u.Key), Key: key, Check: check, Text: text, Practice: u.Kind == KindKnowledgeCheck || u.MoveOn == MoveOnNotApplicable, Tried: len(who)}
		for _, right := range who {
			if !right {
				m.Missing++
			}
		}
		out.Rows = append(out.Rows, m)
	}
	for _, u := range units {
		for _, k := range u.Checks {
			add(u, k.Key, k.Description, true)
		}
		for _, x := range u.Questions {
			add(u, x.Key, x.Prompt, false)
		}
	}
	// The most missed first: by how many people, then by how much of those who tried; else in the Course's order.
	slices.SortStableFunc(out.Rows, func(a, b api.Miss) int {
		return cmp.Or(cmp.Compare(b.Missing, a.Missing), cmp.Compare(a.Tried, b.Tried))
	})
	return out, nil
}
