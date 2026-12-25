package catalog

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// The kinds of a question in course.yml. A single choice is stored without one.
const (
	questionChoice   = "choice"
	questionFillIn   = "fill_in"
	questionOrdering = "ordering"
)

// Limits on what a question accepts.
const (
	maxAnswers = 20
	maxOrders  = 20
	// maxRecorded is how many answers one launch records; more of them are still answered, and kept as the last one.
	maxRecorded = 500
	// maxKept is how many different wrong answers to one question are kept for one registration, over all its launches.
	maxKept = 50
)

// questionFields refuses a question of no kind there is, and a field its kind does not take.
func questionFields(q api.Question, where, field string) error {
	choices := func(what string) error {
		if len(q.Choices) < 2 || len(q.Choices) > maxChoices {
			return on(field+"choices", "%s needs from 2 to %d %s", where, maxChoices, what)
		}
		return nil
	}
	no := func(name string, set bool, use string) error {
		if set {
			return on(field+name, "%s: %s", where, use)
		}
		return nil
	}
	switch q.Kind {
	case "":
		return cmp.Or(choices("choices"),
			no("answers", len(q.Answers) > 0, "a single choice takes answer, the key of the right choice; answers are for kind: fill_in"),
			no("orders", len(q.Orders) > 0, "orders are for kind: ordering"),
			no("feedback", q.Feedback != "", "write the feedback of a single choice at each of its choices"))
	case questionFillIn:
		return cmp.Or(no("choices", len(q.Choices) > 0, "a fill-in has no choices; it takes answers, the texts that are right"),
			no("answer", q.Answer != "", "a fill-in takes answers, a list of the texts that are right"),
			no("orders", len(q.Orders) > 0, "orders are for kind: ordering"))
	case questionOrdering:
		return cmp.Or(choices("choices, its steps in the right order"),
			no("answer", q.Answer != "", "an ordering takes no answer: its choices stand in the right order, and orders lists others that are right too"),
			no("answers", len(q.Answers) > 0, "answers are for kind: fill_in"))
	}
	return on(field+"kind", "%s: kind %q is not choice, fill_in, or ordering", where, q.Kind)
}

// checkAnswers checks the texts a fill-in accepts.
func checkAnswers(q *api.Question, where, field string) error {
	if len(q.Answers) == 0 || len(q.Answers) > maxAnswers {
		return on(field+"answers", "%s needs from 1 to %d answers, the texts that are right", where, maxAnswers)
	}
	seen := map[string]int{}
	for i, a := range q.Answers {
		at, plain := field+"answers/"+strconv.Itoa(i), plainAnswer(a)
		switch {
		case plain == "":
			return on(at, "%s: answer %d is empty", where, i+1)
		case !oneLine(strings.TrimSpace(a)):
			return on(at, "%s: answer %d is more than one line or longer than %d characters", where, i+1, maxLine)
		case seen[plain] > 0:
			return on(at, "%s: answer %d is the same as answer %d, as case and extra spaces do not count", where, i+1, seen[plain])
		}
		seen[plain] = i + 1
		q.Answers[i] = strings.TrimSpace(a)
	}
	return nil
}

// checkOrders checks the steps of an ordering and its other right orders.
func checkOrders(q *api.Question, where, field string) error {
	texts := map[string]bool{}
	for i, c := range q.Choices {
		if t := plainAnswer(c.Text); texts[t] {
			return on(field+"choices/"+strconv.Itoa(i)+"/text", "%s: choice %d says the same as an earlier one, so nobody could tell them apart", where, i+1)
		} else {
			texts[t] = true
		}
	}
	if len(q.Orders) > maxOrders {
		return on(field+"orders", "%s has %d orders, more than %d", where, len(q.Orders), maxOrders)
	}
	own := keysIn(q.Choices)
	seen := map[string]bool{strings.Join(own, ","): true}
	for i, o := range q.Orders {
		at := field + "orders/" + strconv.Itoa(i)
		keys := strings.Split(o, ",")
		for k := range keys {
			keys[k] = strings.TrimSpace(keys[k])
		}
		if !slices.Equal(slices.Sorted(slices.Values(keys)), slices.Sorted(slices.Values(own))) {
			return on(at, "%s: order %d does not name each choice's key once, with commas between them", where, i+1)
		}
		if k := strings.Join(keys, ","); seen[k] {
			return on(at, "%s: order %d is there already; the choices themselves are the first right order", where, i+1)
		} else {
			seen[k], q.Orders[i] = true, k
		}
	}
	return nil
}

func keysIn(cs []api.Choice) (out []string) {
	for _, c := range cs {
		out = append(out, c.Key)
	}
	return out
}

// plainAnswer is a typed answer as it is compared, everywhere: in small letters, with one space where there were any,
// and none at the ends.
func plainAnswer(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// offered is a question's choices as a learner gets them: a single choice's as written. The steps of an ordering are
// written in a right order, with keys that may say it, so they come sorted by their text, each under its place there:
// neither tells anything of the right order.
func offered(q api.Question) []api.Choice {
	if q.Kind != questionOrdering {
		return q.Choices
	}
	out := sorted(q)
	for i := range out {
		out[i] = api.Choice{Key: strconv.Itoa(i + 1), Text: out[i].Text}
	}
	return out
}

func sorted(q api.Question) []api.Choice {
	return slices.SortedFunc(slices.Values(q.Choices), func(a, b api.Choice) int {
		return cmp.Or(cmp.Compare(plainAnswer(a.Text), plainAnswer(b.Text)), cmp.Compare(a.Text, b.Text))
	})
}

// order is a learner's response to an ordering by its own keys, or nil when it does not name each step once.
func order(q api.Question, given string) []string {
	steps, places := sorted(q), strings.Split(given, ",")
	if len(places) != len(steps) {
		return nil
	}
	var out []string
	for _, p := range places {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > len(steps) || strconv.Itoa(n) != p || slices.Contains(out, steps[n-1].Key) {
			return nil
		}
		out = append(out, steps[n-1].Key)
	}
	return out
}

// takes reports whether given may be a response to q: a choice it offers, an order of all its steps, or any short text.
func takes(q api.Question, given string) bool {
	switch q.Kind {
	case questionFillIn:
		return utf8.RuneCountInString(given) <= maxLine && utf8.ValidString(given) && !strings.ContainsFunc(given, func(r rune) bool { return unicode.IsControl(r) && !unicode.IsSpace(r) }) // a pasted tab is a space
	case questionOrdering:
		return order(q, given) != nil
	}
	return slices.Contains(keysIn(q.Choices), given)
}

// right is the one rule that scores a response.
func right(q api.Question, given string) bool {
	switch q.Kind {
	case questionFillIn:
		return slices.ContainsFunc(q.Answers, func(a string) bool { return plainAnswer(a) == plainAnswer(given) })
	case questionOrdering:
		o := order(q, given)
		return o != nil && (slices.Equal(o, keysIn(q.Choices)) || slices.Contains(q.Orders, strings.Join(o, ",")))
	}
	return given == q.Answer
}

// said is a response as staff read and count it: a choice's key, an ordering's keys in the order given, or the text as
// it is compared.
func said(q api.Question, given string) string {
	switch q.Kind {
	case questionFillIn:
		return plainAnswer(given)
	case questionOrdering:
		return strings.Join(order(q, given), ",")
	}
	return given
}

// answered records responses to u's questions, in its order: an xAPI statement each, and for the live Courses what was
// answered, by question, for its Author and Instructors.
func (r *auRun) answered(ctx context.Context, u api.CourseUnit, responses map[string]string) error {
	var out []cmi5.Interaction
	for _, q := range u.Questions {
		given, ok := responses[q.Key]
		if was, again := r.doc.Responses[q.Key]; !ok || again && was == given && u.Kind == KindKnowledgeCheck || r.st.Answers >= maxRecorded {
			continue // the same answer once more says nothing new
		}
		r.st.Answers++
		a := cmi5.Interaction{Key: q.Key, Prompt: q.Prompt, Type: "choice", Response: given, Right: right(q, given)}
		switch q.Kind {
		case questionFillIn:
			a.Type = "fill-in"
		case questionOrdering:
			a.Type, a.Response = "sequencing", strings.ReplaceAll(given, ",", "[,]")
		}
		for _, c := range offered(q) {
			a.Parts = append(a.Parts, [2]string{c.Key, c.Text})
		}
		out = append(out, a)
		if r.q != nil { // not in a Preview
			if err := r.q.CountAnswer(ctx, db.CountAnswerParams{RegistrationID: r.row.RegistrationID, Unit: u.Key, Question: q.Key, Response: said(q, given), Correct: a.Right, Most: maxKept}); err != nil {
				return err
			}
		}
	}
	return r.reg.Answered(ctx, r.s, out)
}

// maxWrong is how many different wrong answers of one question an Author is shown.
const maxWrong = 20

// WrongAnswers is what people answered wrongly to the questions of Course project id, in every release: for its Author,
// to find a right answer that was missed. It names nobody.
func (c *Catalog) WrongAnswers(ctx context.Context, id int64) ([]api.WrongAnswer, error) {
	q := db.Or(ctx, c.pool)
	pr, _, err := projectOf(ctx, q, id)
	if err != nil {
		return nil, err
	}
	out := []api.WrongAnswer{}
	if pr.Kind != KindCourse {
		return out, nil
	}
	rows, err := q.WrongAnswers(ctx, pr.Slug)
	n, at := 0, ""
	for _, r := range rows {
		if k := r.Unit + "/" + r.Question; k != at {
			n, at = 0, k
		}
		if n++; n <= maxWrong {
			out = append(out, api.WrongAnswer{Unit: r.Unit, Question: r.Question, Response: r.Response, People: int(r.People), Times: int(r.Times)})
		}
	}
	return out, err
}
