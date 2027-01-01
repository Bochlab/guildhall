package audit

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Bochlab/guildhall/internal/db"
)

// A search reads the events and matches them here, not in SQL: then it finds the same on SQLite and Postgres, which differ in
// what they have for it, and needs no index, which every event would pay for. A million events take about a second to
// read on either.

const (
	maxWords = 8 // of one search, and parts of one of them: the bits of a uint hold them all
	readers  = 3 // at once, of the four connections that read
	maxBars  = 90
	maxFaces = 8 // people counted by name
	maxMeant = 5 // names one misspelled word may stand for
)

// batch is how many events one reader reads at a time. A test makes it small.
var batch int64 = 20_000

// Meant is what a word that is nowhere in the audit was taken for.
type Meant struct {
	Word string
	As   []string
}

// Bar is the events of one step of time.
type Bar struct {
	At                 time.Time
	OK, Denied, Failed int
}

// Count is how many events a filter would leave, with every other filter as it is.
type Count struct {
	Key    string
	Events int
}

// Overview is the shape of what a filter finds.
type Overview struct {
	Total                   int
	Since, Until            time.Time
	Step                    time.Duration
	Bars                    []Bar
	Outcomes, Kinds, People []Count
	OtherPeople             int // how many more did some of them
	Meant                   []Meant
}

// Names reads what people and content are called now.
func (l *Log) Names(ctx context.Context) (Names, error) {
	rows, err := l.q.AuditNames(ctx)
	out := make(Names, len(rows))
	for _, x := range rows {
		out[x.Target] = x.Name
	}
	return out, err
}

// search is the words of a text, each with what it may stand for.
type search struct {
	words [][]string
	names Names
	memo  map[string]uint // which words a string that comes again and again holds
	meant []Meant
}

func (s *search) in(text string) uint {
	if text == "" {
		return 0
	}
	text = strings.ToLower(text)
	var got uint
	for i, as := range s.words {
		if slices.ContainsFunc(as, func(w string) bool { return strings.Contains(text, w) }) {
			got |= 1 << i
		}
	}
	return got
}

// again is in, for what few different strings are asked for.
func (s *search) again(kind, text string, say func() string) uint {
	got, ok := s.memo[kind+text]
	if !ok {
		got = s.in(say())
		s.memo[kind+text] = got
	}
	return got
}

func (s *search) finds(e db.AuditEvent) bool {
	all := uint(1)<<len(s.words) - 1
	if all == 0 {
		return true
	}
	got := s.again("who ", e.Principal, func() string { return e.Principal + "\n" + s.names["person:"+Person(e.Principal)] }) |
		s.again("what ", e.Action+" "+e.Outcome, func() string {
			_, kind := kindOf(Kind(e.Action))
			return strings.Join([]string{e.Action, What(e.Action), kind, outcomeWords[e.Outcome]}, "\n")
		})
	if got != all {
		got |= s.in(e.Target) | s.in(s.names[e.Target]) | s.in(e.Correlation) | s.in(e.LudusRangeID)
	}
	if got != all && e.Reason != "" {
		got |= s.again("why ", e.Reason, func() string { return e.Reason + "\n" + s.names.Why(e.Reason) })
	}
	return got == all
}

var outcomeWords = map[string]string{Denied: "refused denied", Failed: "failed"}

// Tokens are the words of a text in lower case.
func tokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// search makes the search for text. A word that stands nowhere is taken for the closest names that do.
func (l *Log) search(ctx context.Context, text string, names Names) (*search, error) {
	s := &search{names: names, memo: map[string]uint{}}
	var words []string
	typed := map[string]string{} // each word as it was written, for Meant
	for _, w := range strings.Fields(strings.ToLower(text)) {
		words = append(words, stem(w))
		typed[stem(w)] = w
	}
	slices.Sort(words)
	words = slices.Compact(words)
	var known map[string]bool // every word of a name, of what can happen and of who did something
	for _, w := range words[:min(len(words), maxWords)] {
		if mayMiss(w) > 0 && known == nil {
			var err error
			if known, err = l.known(ctx, names); err != nil {
				return nil, err
			}
		}
		if mayMiss(w) == 0 || holds(known, w) {
			s.words = append(s.words, []string{w})
			continue
		}
		there, err := l.q.AuditHolds(ctx, w)
		if err != nil {
			return nil, err
		}
		if len(there) > 0 {
			s.words = append(s.words, []string{w})
			continue
		}
		parts := tokens(w)
		for _, part := range parts[:min(len(parts), maxWords-1)] { // an email or an address has several, and one of them may be wrong
			as := []string{part}
			if mayMiss(part) > 0 && !holds(known, part) {
				if close := closest(known, part); len(close) > 0 {
					as = close
					s.meant = append(s.meant, Meant{cmp.Or(typed[part], part), close})
				}
			}
			s.words = append(s.words, as)
		}
	}
	return s, nil
}

// holds reports whether each part of a word, as an email has several, stands in something known.
func holds(known map[string]bool, word string) bool {
	for _, part := range tokens(word) {
		there := known[part]
		for k := range known {
			if there = there || strings.Contains(k, part); there {
				break
			}
		}
		if !there {
			return false
		}
	}
	return true
}

func (l *Log) known(ctx context.Context, names Names) (map[string]bool, error) {
	known := map[string]bool{}
	add := func(text string) {
		for _, t := range tokens(text) {
			known[t] = true
		}
	}
	for target, name := range names {
		add(target)
		add(name)
	}
	for _, k := range kinds {
		add(k[1])
		add(k[2])
	}
	for _, w := range outcomeWords {
		add(w)
	}
	who, err := l.q.AuditPrincipals(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range who {
		add(p)
	}
	actions, err := l.q.AuditActions(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range actions {
		add(What(a))
	}
	return known, nil
}

// stem is a word without its ending, so that "certified" finds "certify". What is no plain word stays whole.
func stem(word string) string {
	if strings.ContainsFunc(word, func(r rune) bool { return r < 'a' || r > 'z' }) || strings.HasSuffix(word, "ss") {
		return word
	}
	for _, end := range []string{"ied", "ies", "ing", "ed", "s"} {
		if s, ok := strings.CutSuffix(word, end); ok && len(s) >= 3 {
			return s
		}
	}
	return word
}

// mayMiss is how many letters of a word may be wrong. A short one or a number has to be right.
func mayMiss(word string) int {
	n := len([]rune(word))
	switch {
	case n < 4 || strings.ContainsFunc(word, unicode.IsDigit) && !strings.ContainsFunc(word, unicode.IsLetter):
		return 0
	case n < 7:
		return 1
	}
	return 2
}

// closest is what is known with the fewest letters wrong, and nothing when that is too many.
func closest(known map[string]bool, word string) []string {
	best := mayMiss(word)
	var out []string
	for k := range known {
		if d := wrong([]rune(word), []rune(k)); d < best {
			best, out = d, []string{k}
		} else if d == best {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), maxMeant)]
}

// wrong is how many letters are missing, too many, other or swapped with the next in word for it to begin name.
func wrong(word, name []rune) int {
	name = name[:min(len(name), len(word)+2)]
	before, last := []int(nil), make([]int, len(name)+1)
	for j := range last {
		last[j] = j
	}
	for i, w := range word {
		now := make([]int, len(name)+1)
		now[0] = i + 1
		for j, c := range name {
			same := 1
			if w == c {
				same = 0
			}
			now[j+1] = min(last[j]+same, last[j+1]+1, now[j]+1)
			if i > 0 && j > 0 && w == name[j-1] && word[i-1] == c {
				now[j+1] = min(now[j+1], before[j-1]+1)
			}
		}
		before, last = last, now
	}
	return slices.Min(last)
}

// takes reports whether what an event is, who did it and how it ended are as f says, the same as AuditEvents does.
func (f Filter) takes(r db.AuditEvent) (what, who, how bool) {
	kind, prefix := strings.CutSuffix(f.Action, ".")
	what = f.Action == "" || r.Action == f.Action || prefix && (r.Action == kind || strings.HasPrefix(r.Action, f.Action))
	by := strings.ToLower(f.Principal)
	who = by == "" || strings.ToLower(r.Principal) == by || strings.ToLower(Person(r.Principal)) == by
	return what, who, f.Outcome == "" || r.Outcome == f.Outcome
}

// each gives the events that s finds to do, the newest first, until it says to stop. f narrows them by time, target and
// request. What, who and how are left to do (takes).
func (l *Log) each(ctx context.Context, f Filter, s *search, do func(db.AuditEvent) bool) error {
	span, err := l.q.AuditSpan(ctx)
	if err != nil || len(span) == 0 {
		return err
	}
	last, until := span[0].Last, f.Until
	if f.Before > 0 {
		last = min(last, f.Before-1)
	}
	if until.IsZero() {
		until = time.Now().Add(100 * 365 * 24 * time.Hour)
	}
	var parts [readers]*search // each has its own memory of words
	for i := range parts {
		p := *s
		p.memo = map[string]uint{}
		parts[i] = &p
	}
	for last >= span[0].First {
		var found [readers][]db.AuditEvent
		var errs [readers]error
		var wg sync.WaitGroup
		for i := range parts {
			upto := last - int64(i)*batch
			if upto < span[0].First {
				break
			}
			wg.Go(func() {
				rows, err := l.q.AuditRange(ctx, db.AuditRangeParams{After: upto - batch, Upto: upto, Since: db.At(f.Since), Until: db.At(until), Target: f.Target, Correlation: f.Correlation})
				found[i], errs[i] = slices.DeleteFunc(rows, func(r db.AuditEvent) bool { return !parts[i].finds(r) }), err
			})
		}
		wg.Wait()
		if err := errors.Join(errs[:]...); err != nil {
			return err
		}
		for _, rows := range found {
			for _, r := range rows {
				if !do(r) {
					return nil
				}
			}
		}
		last -= readers * batch
	}
	return nil
}

// steps are how long a bar can be. From a day on they begin at midnight.
var steps = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 24 * time.Hour,
	7 * 24 * time.Hour, 28 * 24 * time.Hour, 364 * 24 * time.Hour}

// Overview counts what f finds: over time, and for each filter how many events it would leave. Days begin zone east of UTC.
func (l *Log) Overview(ctx context.Context, f Filter, zone time.Duration) (Overview, error) {
	out := Overview{Since: f.Since, Until: f.Until}
	s, err := l.search(ctx, f.Text, f.Names)
	if err != nil {
		return out, err
	}
	out.Meant = s.meant
	if out.Since.IsZero() {
		first, err := l.q.FirstAuditEvent(ctx)
		if err != nil {
			return out, err
		}
		if len(first) > 0 {
			out.Since = first[0].Time
		}
	}
	if now := time.Now(); out.Until.IsZero() || out.Until.After(now) {
		out.Until = now
	}
	if least := out.Until.Add(-30 * time.Minute); f.Since.IsZero() && out.Since.After(least) || out.Since.IsZero() {
		out.Since = least // a new audit is no single bar
	}
	if !out.Since.Before(out.Until) {
		out.Since = out.Until.Add(-time.Minute)
	}
	start := out.Since
	for _, out.Step = range steps {
		start = out.Since.Add(zone).Truncate(out.Step).Add(-zone)
		if out.Until.Sub(start) <= maxBars*out.Step {
			break
		}
	}
	for at := start; at.Before(out.Until); at = at.Add(out.Step) {
		out.Bars = append(out.Bars, Bar{At: at.UTC()})
	}

	// Each of the three lists counts what the other filters leave.
	outcomes, kindsOf, people := map[string]int{}, map[string]int{}, map[string]int{}
	wide := f
	wide.Before = 0
	err = l.each(ctx, wide, s, func(r db.AuditEvent) bool {
		what, who, how := f.takes(r)
		if what && who {
			outcomes[r.Outcome]++
		}
		if who && how {
			kindsOf[Kind(r.Action)]++
		}
		if what && how {
			people[Person(r.Principal)]++
		}
		if !what || !who || !how {
			return true
		}
		out.Total++
		b := &out.Bars[min(max(int(r.At.Time.Sub(start)/out.Step), 0), len(out.Bars)-1)]
		switch r.Outcome {
		case OK:
			b.OK++
		case Denied:
			b.Denied++
		default:
			b.Failed++
		}
		return true
	})
	out.Outcomes, out.Kinds, out.People = counts(outcomes), counts(kindsOf), counts(people)
	for i := range out.Kinds {
		out.Kinds[i].Key += "."
	}
	if n := len(out.People); n > maxFaces {
		rest := out.People[maxFaces:]
		out.People = slices.Clone(out.People[:maxFaces])
		for _, c := range rest { // the one chosen stays in the list
			if f.Principal != "" && strings.EqualFold(c.Key, f.Principal) {
				out.People = append(out.People, c)
			}
		}
		out.OtherPeople = n - len(out.People)
	}
	return out, err
}

// counts has the most first.
func counts(of map[string]int) []Count {
	out := make([]Count, 0, len(of))
	for k, n := range of {
		out = append(out, Count{k, n})
	}
	slices.SortFunc(out, func(a, b Count) int { return cmp.Or(b.Events-a.Events, strings.Compare(a.Key, b.Key)) })
	return out
}
