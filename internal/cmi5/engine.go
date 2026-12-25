package cmi5

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/clock"
)

// Verbs, categories and extensions of cmi5 (sections 9.3 and 9.6).
const (
	adl    = "http://adlnet.gov/expapi/verbs/"
	w3id   = "https://w3id.org/xapi/adl/verbs/"
	cmi5is = "https://w3id.org/xapi/cmi5/"

	VerbLaunched    = adl + "launched"
	VerbInitialized = adl + "initialized"
	VerbCompleted   = adl + "completed"
	VerbPassed      = adl + "passed"
	VerbFailed      = adl + "failed"
	VerbTerminated  = adl + "terminated"
	VerbAnswered    = adl + "answered" // of a question of an activity Guildhall plays
	VerbScored      = adl + "scored"   // Guildhall's own: a grade that no open session takes
	VerbAbandoned   = w3id + "abandoned"
	VerbWaived      = w3id + "waived"
	VerbSatisfied   = w3id + "satisfied"

	Category       = cmi5is + "context/categories/cmi5"
	MoveOnCategory = cmi5is + "context/categories/moveon"
	SessionID      = cmi5is + "context/extensions/sessionid"
	MasteryScore   = cmi5is + "context/extensions/masteryscore"
	Reason         = cmi5is + "result/extensions/reason"

	// By is on every statement Guildhall made itself and on no other, with the name of its authority: lms, or au for an
	// activity Guildhall plays. Another record store sets an authority of its own (xAPI 2.4.9), and shows this still.
	By = "https://guildhall.invalid/xapi/extensions/by"
)

// Records keeps a registration's statements and documents.
type Records interface {
	// Statement is the body of the statement id, of whatever registration; nil when there is none.
	Statement(ctx context.Context, id string) ([]byte, error)
	Append(ctx context.Context, s Statement) error
	Documents
}

// Statement is one stored statement: its body as anyone reads it, and what it is filed under.
type Statement struct {
	ID, Session string
	AU          int  // the AU it is about or came from; -1 for the course's or a block's
	LMS         bool // written by Guildhall, not by an AU
	Verb        string
	Stored      time.Time
	Body        []byte
	// What a query finds it by: its context's registration, the statement its object refers to, its agents and
	// activities.
	Registration, Ref string
	Terms             []Term
	Files             []File
}

// Document is a document of the state or a profile resource.
type Document struct {
	Type    string
	Content []byte
	Updated time.Time
}

// Progress is how far a registration is.
type Progress struct {
	Satisfied bool               `json:"satisfied"`
	AUs       map[int]AUProgress `json:"aus"`
	Blocks    map[string]bool    `json:"blocks"` // the satisfied blocks, by publisher ID
	Used      Used               `json:"used"`
}

// AUProgress is how far one AU is; Since is when it was satisfied.
type AUProgress struct {
	Completed bool       `json:"completed,omitempty"`
	Passed    bool       `json:"passed,omitempty"`
	Waived    bool       `json:"waived,omitempty"`
	Satisfied bool       `json:"satisfied"`
	Since     *time.Time `json:"since,omitempty"`
}

// Session is one launch of an AU.
type Session struct {
	ID          string    `json:"id"`
	AU          int       `json:"au"`
	Mode        string    `json:"mode"`
	ReturnURL   string    `json:"returnUrl,omitempty"`
	Launched    time.Time `json:"launched"`
	Last        time.Time `json:"last"`                  // its last statement
	Token       []byte    `json:"token,omitempty"`       // the SHA-256 of the one its fetch gave
	Preferences bool      `json:"preferences,omitempty"` // the learner preferences were read
	Initialized bool      `json:"initialized,omitempty"`
	Completed   bool      `json:"completed,omitempty"`
	Passed      bool      `json:"passed,omitempty"`
	Failed      bool      `json:"failed,omitempty"`
	Terminated  bool      `json:"terminated,omitempty"`
	Abandoned   bool      `json:"abandoned,omitempty"`
}

// Open is whether the session still takes anything.
func (s *Session) Open() bool { return !s.Terminated && !s.Abandoned }

// Registration is one learner's work in one Course version, held for one transaction.
type Registration struct {
	Code   string
	Actor  map[string]any
	Course *Course
	Progress
	Live        *Session // the one open session; nil when there is none
	Preferences []byte   // the learner's cmi5LearnerPreferences; nil when they have none
	Records     Records
}

// Agent is the actor an account named name at home is.
func Agent(home, name string) map[string]any {
	return map[string]any{"objectType": "Agent", "account": map[string]any{"homePage": home, "name": name}}
}

func now() time.Time { return clock.Now() }

func stamp(t time.Time) string { return t.Format("2006-01-02T15:04:05.000Z") }

func duration(d time.Duration) string { return fmt.Sprintf("PT%.2fS", max(d, 0).Seconds()) }

// Launch opens a session of AU au in mode, served at launchURL, once it has abandoned the registration's open session
// (9.3.6). A new registration first satisfies what asks nothing. An empty mode is Normal, or Review once the AU is
// satisfied by the learner's work.
func (r *Registration) Launch(ctx context.Context, au int, mode, launchURL, returnURL string) (*Session, error) {
	a := r.Course.AUs[au]
	switch mode {
	case Normal, Browse, Review:
	case "":
		mode = Normal
		if a.MoveOn != NotApplicable && r.AUs[au].Satisfied {
			mode = Review
		}
	default:
		return nil, fmt.Errorf("no launch mode %q", mode)
	}
	if err := r.Abandon(ctx); err != nil {
		return nil, err
	}
	t := now()
	s := &Session{ID: UUID(), AU: au, Mode: mode, ReturnURL: returnURL, Launched: t, Last: t}
	if err := r.begin(ctx, s.ID); err != nil {
		return nil, err
	}
	ext := map[string]any{cmi5is + "context/extensions/launchmode": mode, cmi5is + "context/extensions/launchurl": launchURL,
		cmi5is + "context/extensions/moveon": a.MoveOn}
	if a.Mastery != nil {
		ext[MasteryScore] = *a.Mastery
	}
	if a.Parameters != "" {
		ext[cmi5is+"context/extensions/launchparameters"] = a.Parameters
	}
	if err := r.say(ctx, VerbLaunched, au, s.ID, ext, nil); err != nil {
		return nil, err
	}
	r.Live = s
	return s, nil
}

// begin satisfies, in a new registration, what asks nothing: before any other statement of it.
func (r *Registration) begin(ctx context.Context, session string) error {
	if r.AUs != nil {
		return nil
	}
	t := now()
	r.AUs, r.Blocks = map[int]AUProgress{}, map[string]bool{}
	for i, a := range r.Course.AUs {
		if a.MoveOn == NotApplicable {
			r.AUs[i] = AUProgress{Satisfied: true, Since: &t}
		}
	}
	for i := range r.Course.AUs {
		if err := r.roll(ctx, i, session); err != nil {
			return err
		}
	}
	return nil
}

// Abandon ends the open session, if any, with no word from its AU.
func (r *Registration) Abandon(ctx context.Context) error {
	s := r.Live
	if s == nil {
		return nil
	}
	r.Live, s.Abandoned = nil, true
	return r.say(ctx, VerbAbandoned, s.AU, s.ID, nil, map[string]any{"duration": duration(s.Last.Sub(s.Launched))})
}

// Fetch answers the session's one-time fetch with its token, once; false after that.
func (r *Registration) Fetch(s *Session) (string, bool) {
	if s.Token != nil || !s.Open() {
		return "", false
	}
	token := base64.StdEncoding.EncodeToString([]byte(":" + rand.Text() + rand.Text()))
	h := sha256.Sum256([]byte(token))
	s.Token = h[:]
	return token, true
}

// Holds is whether token is the one the session's fetch gave.
func (s *Session) Holds(token string) bool {
	h := sha256.Sum256([]byte(token))
	return s.Token != nil && subtle.ConstantTimeCompare(h[:], s.Token) == 1
}

// Waive satisfies AU au without the learner, for reason, once: nothing is written for an AU satisfied already.
func (r *Registration) Waive(ctx context.Context, au int, reason string) error {
	if reason == "" {
		return errors.New("a waiver needs a reason") // 9.5.5.2
	}
	sid := UUID() // a session of its own (9.3.7)
	if err := r.begin(ctx, sid); err != nil {
		return err
	}
	p := r.AUs[au]
	if p.Satisfied {
		return nil
	}
	if err := r.say(ctx, VerbWaived, au, sid, nil, map[string]any{"success": true, "completion": true,
		"extensions": map[string]any{Reason: reason}}); err != nil {
		return err
	}
	p.Waived = true
	r.AUs[au] = p
	return r.satisfy(ctx, au, sid)
}

// Assess files a grade of AU au that no session takes, or with au -1 a person's decision on the whole Course, as
// Guildhall's own statement about object, and returns its ID; instructor is who decided, nil for a grade. It is a cmi5
// allowed statement (7.1.3), so it has a session ID, one of its own, and not the cmi5 category. It satisfies nothing: what
// it makes count is then waived.
func (r *Registration) Assess(ctx context.Context, au int, object string, instructor, result map[string]any) (string, error) {
	id, sid, publisher := UUID(), UUID(), r.Course.Publisher
	if err := r.begin(ctx, sid); err != nil {
		return "", err
	}
	if au >= 0 {
		publisher = r.Course.AUs[au].Publisher
	}
	c := map[string]any{"registration": r.Code, "extensions": map[string]any{SessionID: sid}, "contextActivities": map[string]any{
		"grouping": []any{map[string]any{"id": publisher}},
		"category": []any{map[string]any{"id": "https://guildhall.invalid/xapi/assessment"}}}}
	if instructor != nil {
		c["instructor"] = instructor
	}
	return id, r.write(ctx, id, VerbScored, au, sid, map[string]any{"objectType": "Activity", "id": object}, c, result)
}

// Report makes and records the statement verb of session s's AU, for an AU Guildhall plays itself: with result, and what
// cmi5 asks of every such statement.
func (r *Registration) Report(ctx context.Context, s *Session, verb string, result map[string]any) error {
	st := Launched{Actor: r.Actor, Registration: r.Code, Activity: r.Course.AUs[s.AU].ID, Template: r.Template(s), Mastery: r.Course.AUs[s.AU].Mastery, At: s.Launched}.Say(verb, result, now())
	st["context"].(map[string]any)["extensions"].(map[string]any)[By] = "au"
	return r.record(ctx, s, []map[string]any{st}, nil, true)
}

// Interaction is one answer to a question of an AU Guildhall plays: Key names the question in its AU, Type is xAPI's
// interaction type, Parts what it takes by its Component list (choices for a choice or a sequence), as ID and text.
type Interaction struct {
	Key, Prompt, Type, Response string
	Parts                       [][2]string
	Right                       bool
}

// Answered records answers to questions of session s's AU, each as an xAPI interaction (2.4.4.1) in a cmi5 allowed
// statement (7.1.3): it has the session and not the cmi5 category, so it satisfies nothing. The right answers are not in
// it, as a learner may read their own record.
func (r *Registration) Answered(ctx context.Context, s *Session, answers []Interaction) error {
	var sts []map[string]any
	for _, a := range answers {
		def := map[string]any{"type": "http://adlnet.gov/expapi/activities/cmi.interaction", "interactionType": a.Type, "description": map[string]any{"en-US": a.Prompt}}
		if len(a.Parts) > 0 {
			var parts []any
			for _, p := range a.Parts {
				parts = append(parts, map[string]any{"id": p[0], "description": map[string]any{"en-US": p[1]}})
			}
			def["choices"] = parts
		}
		c := r.Template(s)
		c["registration"] = r.Code
		c["extensions"].(map[string]any)[By] = "au"
		c["contextActivities"].(map[string]any)["parent"] = []any{map[string]any{"id": r.Course.AUs[s.AU].ID}}
		sts = append(sts, map[string]any{"id": UUID(), "version": "1.0.3", "timestamp": stamp(now()), "actor": r.Actor, "context": c,
			"verb":   map[string]any{"id": VerbAnswered, "display": map[string]any{"en-US": verbName(VerbAnswered)}},
			"object": map[string]any{"objectType": "Activity", "id": r.Course.AUs[s.AU].ID + "/questions/" + url.PathEscape(a.Key), "definition": def},
			"result": map[string]any{"response": a.Response, "success": a.Right}})
	}
	return r.record(ctx, s, sts, nil, true)
}

// Launched is what an AU knows of its launch, by Guildhall or by another LMS.
type Launched struct {
	Actor                  any
	Registration, Activity string
	Template               map[string]any // the contextTemplate, which Say adds to
	Mastery                *float64
	At                     time.Time
}

// List is v, or when it is no list the list of it alone: xAPI takes one context activity either way (2.4.6.2).
func List(v any) []any {
	l, ok := v.([]any)
	if !ok && v != nil {
		return []any{v}
	}
	return l
}

// Say is the statement verb of the AU, made at, with result and what cmi5 asks of every such statement (9, 10.2.1).
func (l Launched) Say(verb string, result map[string]any, at time.Time) map[string]any {
	part := func(name string) map[string]any {
		m, _ := l.Template[name].(map[string]any)
		if m == nil {
			m = map[string]any{}
			l.Template[name] = m
		}
		return m
	}
	l.Template["registration"] = l.Registration
	activities, extensions := part("contextActivities"), part("extensions")
	cats := List(activities["category"])
	cats = append(cats, map[string]any{"id": Category})
	if verb == VerbCompleted || verb == VerbPassed || verb == VerbFailed {
		cats = append(cats, map[string]any{"id": MoveOnCategory})
	}
	activities["category"] = cats
	if l.Mastery != nil && (verb == VerbPassed || verb == VerbFailed) {
		extensions[MasteryScore] = *l.Mastery
	}
	st := map[string]any{"id": UUID(), "version": "1.0.3", "timestamp": stamp(at), "actor": l.Actor, "context": l.Template,
		"verb":   map[string]any{"id": verb, "display": map[string]any{"en-US": verbName(verb)}},
		"object": map[string]any{"objectType": "Activity", "id": l.Activity}}
	if verb != VerbInitialized {
		if result == nil {
			result = map[string]any{}
		}
		result["duration"] = duration(at.Sub(l.At))
	}
	if result != nil {
		st["result"] = result
	}
	return st
}

// End ends the open session, if any, of an AU Guildhall plays itself, with no outcome.
func (r *Registration) End(ctx context.Context) error {
	if r.Live == nil || !r.Live.Initialized {
		return r.Abandon(ctx)
	}
	return r.Report(ctx, r.Live, VerbTerminated, nil)
}

// satisfy applies AU au's moveOn, and then that of the blocks it is in and of the course.
func (r *Registration) satisfy(ctx context.Context, au int, session string) error {
	p := r.AUs[au]
	if p.Satisfied || !p.Waived && !Met(r.Course.AUs[au].MoveOn, p.Completed, p.Passed) {
		return nil
	}
	t := now()
	p.Satisfied, p.Since = true, &t
	r.AUs[au] = p
	return r.roll(ctx, au, session)
}

// roll says satisfied of each block AU au is in, innermost first, and of the course, once every AU in it is (9.3.9).
func (r *Registration) roll(ctx context.Context, au int, session string) error {
	all := func(in func(AU) bool) bool {
		for i, a := range r.Course.AUs {
			if in(a) && !r.AUs[i].Satisfied {
				return false
			}
		}
		return true
	}
	blocks := r.Course.AUs[au].Blocks
	for i := len(blocks) - 1; i >= 0; i-- {
		b := blocks[i]
		if r.Blocks[b] || !all(func(a AU) bool { return len(a.Blocks) > i && a.Blocks[i] == b }) {
			continue
		}
		r.Blocks[b] = true
		if err := r.sayOf(ctx, VerbSatisfied, -1, session, r.Course.block(b), "block", b, nil, nil); err != nil {
			return err
		}
	}
	if r.Satisfied || !all(func(AU) bool { return true }) {
		return nil
	}
	r.Satisfied = true
	return r.sayOf(ctx, VerbSatisfied, -1, session, r.Course.ID, "course", r.Course.Publisher, nil, nil)
}

// say files the LMS's own statement about AU au (9.3): the object is its LMS activity ID, its publisher ID the grouping.
func (r *Registration) say(ctx context.Context, verb string, au int, session string, ext, result map[string]any) error {
	a := r.Course.AUs[au]
	return r.sayOf(ctx, verb, au, session, a.ID, "", a.Publisher, ext, result)
}

func (r *Registration) sayOf(ctx context.Context, verb string, au int, session, object, kind, publisher string, ext, result map[string]any) error {
	if ext == nil {
		ext = map[string]any{}
	}
	ext[SessionID] = session
	obj := map[string]any{"objectType": "Activity", "id": object}
	if kind != "" {
		obj["definition"] = map[string]any{"type": cmi5is + "activitytype/" + kind}
	}
	cats := []any{map[string]any{"id": Category}}
	if verb == VerbWaived {
		cats = append(cats, map[string]any{"id": MoveOnCategory})
	}
	return r.write(ctx, UUID(), verb, au, session, obj, map[string]any{"registration": r.Code, "extensions": ext,
		"contextActivities": map[string]any{"grouping": []any{map[string]any{"id": publisher}}, "category": cats}}, result)
}

func (r *Registration) write(ctx context.Context, id, verb string, au int, session string, object, context, result map[string]any) error {
	context["extensions"].(map[string]any)[By] = "lms"
	st := map[string]any{"id": id, "version": "1.0.3", "timestamp": stamp(now()), "actor": r.Actor, "object": object, "context": context,
		"verb": map[string]any{"id": verb, "display": map[string]any{"en-US": verbName(verb)}}}
	if result != nil {
		st["result"] = result
	}
	return r.file(ctx, st, Statement{ID: id, Session: session, AU: au, LMS: true, Verb: verb})
}

// file stores st with what the record store adds to every statement (xAPI 4.1.8 and 4.1.9).
func (r *Registration) file(ctx context.Context, st map[string]any, s Statement) error {
	s.Stored = now()
	st["stored"] = stamp(s.Stored)
	for k, v := range map[string]any{"version": "1.0.0", "timestamp": st["stored"]} { // xAPI 2.4.7 and 2.4.10
		if _, has := st[k]; !has {
			st[k] = v
		}
	}
	who := "au"
	if s.LMS {
		who = "lms"
	}
	st["authority"] = Agent("https://guildhall.invalid/authority", who)
	c, _ := st["context"].(map[string]any)
	reg, _ := c["registration"].(string)
	s.Registration, s.Terms = strings.ToLower(reg), terms(st)
	if o, _ := st["object"].(map[string]any); o["objectType"] == "StatementRef" {
		ref, _ := o["id"].(string)
		s.Ref = strings.ToLower(ref)
	}
	var err error
	if s.Body, err = json.Marshal(st); err != nil {
		return err
	}
	return r.Records.Append(ctx, s)
}

// IsUUID reports whether s is the text of a UUID.
func IsUUID(s string) bool { return uuidRE.MatchString(s) }

// UUID is a random (version 4) UUID.
func UUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
