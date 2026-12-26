package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"go.yaml.in/yaml/v3"
)

// The kinds of unit a Course holds.
const (
	KindPage           = "page"
	KindKnowledgeCheck = "knowledge_check"
	KindQuiz           = "quiz"
	KindFlashcards     = "flashcards"
	KindRange          = "range"
)

// The cmi5 moveOn rules a unit may set.
const (
	MoveOnCompleted          = "Completed"
	MoveOnPassed             = "Passed"
	MoveOnCompletedAndPassed = "CompletedAndPassed"
	MoveOnCompletedOrPassed  = "CompletedOrPassed"
	MoveOnNotApplicable      = "NotApplicable"
)

// Limits on a page's media and a knowledge check's or quiz's questions.
const (
	maxMedia     = 20
	maxQuestions = 100
	maxChoices   = 12
	maxText      = 2000
	maxWeight    = 100
)

// What each kind of unit takes from course.yml, by field name; a unit without a kind is written in the short
// form: a page with nothing but its file and title, or a Range Unit.
var unitFields = map[string][]string{
	"short page":       {"page", "title"},
	"short range":      {"key", "title", "move_on", "blueprint", "instructions", "summary", "minutes", "pass_mark", "submits", "require_domain", "debrief", "checks"},
	KindPage:           {"kind", "key", "title", "page", "move_on", "media", "sheet"},
	KindKnowledgeCheck: {"kind", "key", "title", "move_on", "questions"},
	KindQuiz:           {"kind", "key", "title", "move_on", "pass_mark", "questions"},
	KindFlashcards:     {"kind", "key", "title", "move_on", "cards"},
	KindRange:          {"kind", "key", "title", "move_on", "blueprint", "instructions", "summary", "minutes", "pass_mark", "submits", "require_domain", "debrief", "checks"},
}

// The moveOn rules each kind may set, the first its default. A short page is there to read and counts toward
// nothing.
var moveOns = map[string][]string{
	"short page":       {MoveOnNotApplicable},
	KindPage:           {MoveOnCompleted, MoveOnNotApplicable},
	KindKnowledgeCheck: {MoveOnCompleted, MoveOnNotApplicable},
	KindQuiz:           {MoveOnCompletedAndPassed, MoveOnCompleted, MoveOnPassed, MoveOnCompletedOrPassed, MoveOnNotApplicable},
	KindFlashcards:     {MoveOnCompleted, MoveOnNotApplicable},
	KindRange:          {MoveOnPassed, MoveOnNotApplicable},
}

// The WEBVTT line that starts a WebVTT file, and a cue's timing line.
var (
	webVTT       = regexp.MustCompile(`^\x{FEFF}?WEBVTT(?:[ \t].*)?$`)
	webVTTBlank  = regexp.MustCompile(`\n[ \t]*\n`)
	webVTTTiming = regexp.MustCompile(`^(?:(\d+):)?([0-5]\d):([0-5]\d)\.(\d{3})[ \t]+-->[ \t]+(?:(\d+):)?([0-5]\d):([0-5]\d)\.(\d{3})(?:[ \t].*)?$`)
	webVTTTag    = regexp.MustCompile(`<[^>]*(?:>|\z)`) // an unclosed tag is markup to the end of the cue, as a browser reads it
)

// captioned reports whether b is a WebVTT file with a cue that shows words: its WEBVTT line, then blocks parted by blank
// lines, a cue being an optional id line, its timing line, and payload lines. A cue counts when its timing is valid
// ((HH:)?MM:SS.mmm with MM and SS 00-59, ending after it starts) and its payload, with every <...> tag removed and
// entities decoded, is not blank; other blocks (NOTE, STYLE, REGION) are skipped.
func captioned(b []byte) bool {
	text := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	blocks := webVTTBlank.Split(text, -1)
	if first, _, _ := strings.Cut(blocks[0], "\n"); !webVTT.MatchString(first) {
		return false
	}
	for _, block := range blocks[1:] {
		lines := strings.Split(strings.Trim(block, "\n"), "\n")
		for i := 0; i < len(lines) && i < 2; i++ {
			t := webVTTTiming.FindStringSubmatch(lines[i])
			if t == nil {
				continue
			}
			if vttMillis(t[1:5]) >= vttMillis(t[5:9]) {
				break
			}
			var payload []string
			for _, l := range lines[i+1:] {
				if strings.Contains(l, "-->") {
					break // a cue's text never holds -->: a second timing line is no text
				}
				payload = append(payload, l)
			}
			if strings.TrimSpace(html.UnescapeString(webVTTTag.ReplaceAllString(strings.Join(payload, "\n"), ""))) != "" {
				return true
			}
			break
		}
	}
	return false
}

// vttMillis is a WebVTT timestamp's hours, minutes, seconds, and milliseconds as milliseconds.
func vttMillis(hmsm []string) int {
	n := 0
	for i, unit := range []int{3600000, 60000, 1000, 1} {
		v, _ := strconv.Atoi(hmsm[i]) // the hours may be absent: 0
		n += v * unit
	}
	return n
}

// plainYAML refuses YAML anchors, aliases, and merge keys in course.yml: each would let a value reach a field unseen by
// the checks that read the file as written, such as a weight merged in from elsewhere.
func plainYAML(n *yaml.Node) error {
	switch {
	case n.Kind == yaml.AliasNode || n.Anchor != "":
		return fmt.Errorf("line %d uses a YAML anchor or alias (&name or *name); write each value out in full", n.Line)
	case n.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; k.Tag == "!!merge" || (k.Kind == yaml.ScalarNode && k.Value == "<<" && k.Style == 0) {
				return fmt.Errorf("line %d uses a YAML merge key (<<); write each field out in full", k.Line)
			}
		}
	}
	for _, c := range n.Content {
		if err := plainYAML(c); err != nil {
			return err
		}
	}
	return nil
}

// A pass mark and a weight as course.yml writes them, before the float or int they decode to can round them.
var (
	passMarkText = regexp.MustCompile(`^(?:0?\.\d{1,2}|1(?:\.0{1,2})?)$`)
	weightText   = regexp.MustCompile(`^(?:[1-9]\d?|100)$`)
)

// The media a page may play, by extension: true for video.
var mediaTypes = map[string]bool{".mp4": true, ".webm": true, ".mp3": false, ".m4a": false, ".ogg": false}

// pageKey is the key of a page written without one: page:<path>, and :<n> for the n-th time the same path is named
// in the Course. A written key cannot hold ':', so the two never meet.
func pageKey(page string, n int) string {
	if n == 1 {
		return "page:" + page
	}
	return fmt.Sprintf("page:%s:%d", page, n)
}

// Units reads a Course version's stored units.
func Units(raw []byte) (us []api.CourseUnit, err error) {
	return us, json.Unmarshal(raw, &us)
}

// keyed is units as course.yml or a release says them, each short page with the key it goes by.
func keyed(us []api.CourseUnit) []api.CourseUnit {
	us, pages := slices.Clone(us), map[string]int{}
	for i, u := range us {
		if u.Kind == "" && u.Page != "" {
			pages[u.Page]++
			us[i].Key = pageKey(u.Page, pages[u.Page])
		}
	}
	return us
}

// keysOf names every unit in us by its key, and what is in it under that: unit/check, unit/question, unit/question/choice.
func keysOf(us []api.CourseUnit) (out []string) {
	for _, u := range keyed(us) {
		out = append(out, u.Key)
		for _, k := range u.Checks {
			out = append(out, u.Key+"/"+k.Key)
		}
		for _, q := range u.Questions {
			out = append(out, u.Key+"/"+q.Key)
			for _, c := range q.Choices {
				out = append(out, u.Key+"/"+q.Key+"/"+c.Key)
			}
		}
	}
	return out
}

// lostKeys says which units, Checks and questions the releases that were live had, newest first, and now has not. What
// people did is kept by these keys. Progress is each release's own; a unit's first pass and its XP count for its key.
func lostKeys(had [][]api.CourseUnit, now []api.CourseUnit) []string {
	now = keyed(now)
	out, said := []string{}, map[string]bool{}
	lost := func(key, format string, args ...any) {
		if !said[key] {
			said[key], out = true, append(out, "An earlier release had "+fmt.Sprintf(format, args...))
		}
	}
	for _, us := range had {
		for _, u := range keyed(us) {
			i := slices.IndexFunc(now, func(n api.CourseUnit) bool { return n.Key == u.Key })
			switch {
			case i < 0:
				lost(u.Key, "the unit %q (%s), and this has not: on people's records one under another key is another unit, and the XP of a Range Unit can be earned again.", u.Key, u.Title)
				continue
			}
			for _, k := range u.Checks {
				if !slices.ContainsFunc(now[i].Checks, func(n api.Check) bool { return n.Key == k.Key }) {
					lost(u.Key+"/checks/"+k.Key, "the Check %q in the unit %q, and this has not: on people's records one under another key is another Check.", k.Key, u.Key)
				}
			}
			for _, q := range u.Questions {
				if !slices.ContainsFunc(now[i].Questions, func(n api.Question) bool { return n.Key == q.Key }) {
					lost(u.Key+"/questions/"+q.Key, "the question %q in the unit %q, and this has not: on people's records one under another key is another question.", q.Key, u.Key)
				}
			}
		}
	}
	return out
}

// rangeUnits is the Range Units of a Course version's stored units, in order.
func rangeUnits(raw []byte) ([]api.CourseUnit, error) {
	us, err := Units(raw)
	return slices.DeleteFunc(us, func(u api.CourseUnit) bool { return u.Kind != KindRange }), err
}

// Reaches reports whether got of total points reach a pass mark, for a quiz and a Range Unit alike: the share does, as it
// is or rounded to the whole percent people see. So 2 of 3 reach 0.67, and 5 of 8 reach 0.63. A mark of 1 takes every
// point. passAt in web/src/lib/course.ts is the same rule.
func Reaches(got, total int, passMark float64) bool {
	const slack = 1e-9 // 0.7 of 30 is 21, not 21.000000000000004
	switch {
	case got <= 0 || total <= 0:
		return false
	case passMark >= 1:
		return got >= total
	}
	share := float64(got) * 100 / float64(total) // in this order 23 of 40 is 57.5, not a little less
	return max(share, math.Round(share)) >= passMark*100-slack
}

// hundredths reports whether f is a whole number of hundredths from 0.01 to 1, as a pass mark is published.
func hundredths(f float64) bool {
	return f >= 0.01 && f <= 1 && math.Round(f*100)/100 == f
}

// checkActivity checks one unit of a Course read from course.yml, giving it its kind, key, and moveOn rule, and every
// file it names to markdown or take, which give its path in the Course folder. written is the unit as course.yml writes
// it, so a field set to its zero value still counts as set. pages counts the short pages read so far by path; keys holds
// the unit keys.
func checkActivity(u *api.CourseUnit, written map[string]yaml.Node, keys map[string]bool, pages map[string]int, files map[string][]byte, markdown func(string) (string, error), take func(from, ref string) (string, error)) error {
	kind := u.Kind
	if kind == "" {
		kind = "short range"
		if u.Page != "" {
			kind = "short page"
		}
	}
	allowed, ok := unitFields[kind]
	if !ok {
		return on("kind", "kind %q is not page, knowledge_check, quiz, flashcards, or range", u.Kind)
	}
	for _, f := range slices.Sorted(maps.Keys(written)) {
		if slices.Contains(allowed, f) {
			continue
		}
		switch kind {
		case "short page":
			if f == "move_on" || f == "media" {
				return on(f, "a page without a kind has only page and title; write kind: page and a key to give it %s", f)
			}
			return on(f, "a page has only page and title")
		case "short range":
			return on(f, "a unit without a kind is a Range Unit, which does not take %s; write the kind it is (page, knowledge_check, quiz, or flashcards)", f)
		}
		return on(f, "a %s does not take %s", strings.ReplaceAll(kind, "_", " "), f)
	}
	if kind == "short range" {
		u.Kind, kind = KindRange, KindRange // checked with the Range Units
	}
	rules := moveOns[kind]
	switch {
	case u.MoveOn == "":
		u.MoveOn = rules[0]
	case !slices.Contains(rules, u.MoveOn):
		if u.Kind == KindRange {
			return on("move_on", "move_on %q: a required Range Unit needs a graded pass, so it is Passed. Use NotApplicable for optional practice in an ordinary Course", u.MoveOn)
		}
		return on("move_on", "move_on %q is not one a %s takes: %s", u.MoveOn, strings.ReplaceAll(u.Kind, "_", " "), strings.Join(rules, ", "))
	}
	if kind == "short page" {
		pages[u.Page]++
		u.Kind, u.Key = KindPage, pageKey(u.Page, pages[u.Page]) // from the path as written
		keys[u.Key] = true
		var err error
		u.Page, err = markdown(u.Page)
		return within("page", err)
	}
	if u.Kind == KindRange {
		return nil // checkRangeUnit
	}
	switch {
	case !folderName.MatchString(u.Key):
		return on("key", "needs a key of letters, digits, '.', '_', and '-'")
	case keys[u.Key]:
		return on("key", "the unit key %q is used twice", u.Key)
	case !oneLine(strings.TrimSpace(u.Title)):
		return on("title", "%q needs a title of one line, at most %d characters", u.Key, maxLine)
	}
	keys[u.Key] = true
	u.Title = strings.TrimSpace(u.Title)
	switch u.Kind {
	case KindPage:
		if u.Page == "" {
			return on("page", "page %q needs page, a Markdown file", u.Key)
		}
		var err error
		if u.Page, err = markdown(u.Page); err != nil {
			return within("page", err)
		}
		return checkMedia(u, files, markdown, take)
	case KindFlashcards:
		return checkCards(u)
	case KindQuiz:
		if !hundredths(u.PassMark) || !passMarkText.MatchString(written["pass_mark"].Value) {
			return on("pass_mark", "quiz %q: pass_mark %v is not a share of the questions' weight from 0.01 to 1 in hundredths, such as 0.8", u.Key, u.PassMark)
		}
	}
	// A weight written as 1.9 would reach the questions as 1: check it as written.
	if qs := written["questions"]; qs.Kind == yaml.SequenceNode {
		for i, q := range qs.Content {
			for j := 0; j+1 < len(q.Content); j += 2 {
				if w := q.Content[j+1]; q.Content[j].Value == "weight" && !weightText.MatchString(w.Value) {
					return on(fmt.Sprintf("questions/%d/weight", i), "%s %q, question %d: weight %s is not a whole number from 1 to %d; leave it out for 1", strings.ReplaceAll(u.Kind, "_", " "), u.Key, i+1, w.Value, maxWeight)
				}
			}
		}
	}
	return checkQuestions(u)
}

// ifElse is a when b, else c.
func ifElse[T any](b bool, a, c T) T {
	if b {
		return a
	}
	return c
}

// checkMedia checks a page's media and stores each file with its text alternatives.
func checkMedia(u *api.CourseUnit, files map[string][]byte, markdown func(string) (string, error), take func(from, ref string) (string, error)) error {
	if len(u.Media) > maxMedia {
		return on("media", "page %q has %d media; a page plays at most %d", u.Key, len(u.Media), maxMedia)
	}
	for i := range u.Media {
		m := &u.Media[i]
		where, at := fmt.Sprintf("page %q, media %d", u.Key, i+1), fmt.Sprintf("media/%d/", i)
		video, ok := mediaTypes[strings.ToLower(path.Ext(m.File))]
		switch {
		case m.File == "":
			return on(at+"file", "%s needs file, an audio or video file in the Course folder", where)
		case !ok:
			return on(at+"file", "%s: %s is not audio or video a page plays: use .mp4 or .webm video, or .mp3, .m4a, or .ogg audio", where, m.File)
		case !oneLine(strings.TrimSpace(m.Alt)):
			return on(at+"alt", "%s: %s needs alt, one line of at most %d characters saying what it shows, for anyone who cannot play it", where, m.File, maxLine)
		case video && m.Captions == "" && m.Transcript == "":
			return on(at+"captions", "%s: the video %s needs captions (a .vtt file) or a transcript (a Markdown file)", where, m.File)
		case !video && m.Transcript == "":
			return on(at+"transcript", "%s: the audio %s needs a transcript (a Markdown file)", where, m.File)
		case m.Captions != "" && strings.ToLower(path.Ext(m.Captions)) != ".vtt":
			return on(at+"captions", "%s: captions %s is not a WebVTT (.vtt) file", where, m.Captions)
		case m.Transcript != "" && strings.ToLower(path.Ext(m.Transcript)) != ".md":
			return on(at+"transcript", "%s: transcript %s is not a Markdown (.md) file", where, m.Transcript)
		}
		m.Alt = strings.TrimSpace(m.Alt)
		var err error
		if m.File, err = take("", m.File); err != nil {
			return on(at+"file", "%s: %w", where, err)
		}
		if m.Captions != "" {
			if m.Captions, err = take("", m.Captions); err != nil {
				return on(at+"captions", "%s: %w", where, err)
			}
			if !captioned(files[m.Captions]) {
				return on(at+"captions", "%s: captions %s is no WebVTT file with a cue that shows words: it starts with a WEBVTT line, then cues parted by blank lines, each a timing such as 00:00.000 --> 00:02.000 and the words under it", where, m.Captions)
			}
		}
		if m.Transcript != "" {
			if m.Transcript, err = markdown(m.Transcript); err != nil {
				return on(at+"transcript", "%s: %w", where, err)
			}
			if len(bytes.TrimSpace(files[m.Transcript])) == 0 {
				return on(at+"transcript", "%s: transcript %s is empty; write what is said in it", where, m.Transcript)
			}
		}
	}
	return nil
}

// checkQuestions checks a knowledge check's or quiz's questions, giving each quiz question its weight.
func checkQuestions(u *api.CourseUnit) error {
	quiz := u.Kind == KindQuiz
	what := ifElse(quiz, "quiz", "knowledge check")
	switch {
	case len(u.Questions) == 0:
		return on("questions", "%s %q needs questions", what, u.Key)
	case len(u.Questions) > maxQuestions:
		return on("questions", "%s %q has %d questions; it may have at most %d", what, u.Key, len(u.Questions), maxQuestions)
	}
	seen := map[string]bool{}
	for i := range u.Questions {
		q := &u.Questions[i]
		where, field := fmt.Sprintf("%s %q, question %d", what, u.Key, i+1), fmt.Sprintf("questions/%d/", i)
		switch {
		case !folderName.MatchString(q.Key):
			return on(field+"key", "%s needs a key of letters, digits, '.', '_', and '-'", where)
		case seen[q.Key]:
			return on(field+"key", "%s: the question key %q is used twice", where, q.Key)
		case strings.TrimSpace(q.Prompt) == "" || utf8.RuneCountInString(q.Prompt) > maxText:
			return on(field+"prompt", "%s needs a prompt of at most %d characters", where, maxText)
		case !quiz && q.Weight != nil:
			return on(field+"weight", "%s: a knowledge check is not scored, so it takes no weight", where)
		case q.Weight != nil && (*q.Weight < 1 || *q.Weight > maxWeight):
			return on(field+"weight", "%s: weight %d is not a whole number from 1 to %d; leave it out for 1", where, *q.Weight, maxWeight)
		}
		if q.Kind == questionChoice {
			q.Kind = "" // as one written without a kind
		}
		if err := questionFields(*q, where, field); err != nil {
			return err
		}
		seen[q.Key] = true
		q.Prompt = strings.TrimSpace(q.Prompt)
		if quiz && q.Weight == nil {
			one := 1
			q.Weight = &one
		}
		if q.Feedback = strings.TrimSpace(q.Feedback); q.Kind != "" && !quiz && q.Feedback == "" {
			return on(field+"feedback", "%s needs feedback, shown once it is answered", where)
		} else if utf8.RuneCountInString(q.Feedback) > maxText {
			return on(field+"feedback", "%s: feedback is longer than %d characters", where, maxText)
		}
		if q.Kind == questionFillIn {
			if err := checkAnswers(q, where, field); err != nil {
				return err
			}
			continue
		}
		choices := map[string]bool{}
		for j := range q.Choices {
			c := &q.Choices[j]
			at, field := fmt.Sprintf("%s, choice %d", where, j+1), fmt.Sprintf("%schoices/%d/", field, j)
			switch {
			case !folderName.MatchString(c.Key):
				return on(field+"key", "%s needs a key of letters, digits, '.', '_', and '-'", at)
			case choices[c.Key]:
				return on(field+"key", "%s: the choice key %q is used twice", at, c.Key)
			case !oneLine(strings.TrimSpace(c.Text)):
				return on(field+"text", "%s needs text of one line, at most %d characters", at, maxLine)
			case q.Kind == questionOrdering && c.Feedback != "":
				return on(field+"feedback", "%s: a step has no feedback of its own; write the question's", at)
			case !quiz && q.Kind == "" && strings.TrimSpace(c.Feedback) == "":
				return on(field+"feedback", "%s needs feedback, shown once it is picked", at)
			case utf8.RuneCountInString(c.Feedback) > maxText:
				return on(field+"feedback", "%s: feedback is longer than %d characters", at, maxText)
			}
			choices[c.Key] = true
			c.Text, c.Feedback = strings.TrimSpace(c.Text), strings.TrimSpace(c.Feedback)
		}
		if q.Kind == questionOrdering {
			if err := checkOrders(q, where, field); err != nil {
				return err
			}
			continue
		}
		if q.Answer == "" {
			return on(field+"answer", "%s: no answer is marked as the right one", where)
		}
		if !choices[q.Answer] {
			return on(field+"answer", "%s: answer %q is not the key of one of its choices, which are %s", where, q.Answer, strings.Join(keysIn(q.Choices), ", "))
		}
	}
	return nil
}
