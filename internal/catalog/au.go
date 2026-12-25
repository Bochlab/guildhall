package catalog

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// LearnerUnit is a generated AU's learner data (unit.json beside its entry): what a Trainee may see of the unit.
type LearnerUnit = learnerUnit

// generated are the kinds of unit Guildhall generates an AU for and plays itself; a publisher's AU is not one of them.
var generated = []string{KindPage, KindKnowledgeCheck, KindQuiz, KindFlashcards, KindRange}

// LoadEntry loads AU au of a generated package z as Guildhall ships it: its entry must be exactly the entry this build
// writes, and its learner data must describe this AU. It returns the learner data and the Markdown and WebVTT files
// the unit names, by their path in the archive. A publisher's AU, an AU whose entry or data is not where a generated
// AU's is, or one whose entry was changed, is refused, whatever its cmi5.xml says.
func LoadEntry(z []byte, au PackageAU) (LearnerUnit, map[string]string, error) {
	var l LearnerUnit
	if !slices.Contains(generated, au.Kind) || au.Key == "" {
		return l, nil, errors.New("this AU is not one Guildhall generated")
	}
	dir := auDir(au.Key)
	if au.URL != dir+auEntry || au.Data != dir+auData {
		return l, nil, errors.New("this AU's entry is not where Guildhall puts it")
	}
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		return l, nil, fmt.Errorf("the package is not a ZIP: %w", err)
	}
	read := func(name string) ([]byte, bool) {
		for _, f := range zr.File {
			if f.Name == name {
				rc, err := f.Open()
				if err != nil {
					return nil, false
				}
				defer rc.Close()
				b, err := io.ReadAll(io.LimitReader(rc, maxPackageBytes))
				return b, err == nil
			}
		}
		return nil, false
	}
	if b, ok := read(au.URL); !ok || string(b) != entryHTML {
		return l, nil, errors.New("this AU's entry is not the one Guildhall ships")
	}
	data, ok := read(au.Data)
	if !ok {
		return l, nil, errors.New("this AU has no learner data")
	}
	dj := json.NewDecoder(bytes.NewReader(data))
	dj.DisallowUnknownFields()
	if err := dj.Decode(&l); err != nil || l.Format != unitFormat || l.Kind != au.Kind || l.Key != au.Key {
		return l, nil, errors.New("this AU's learner data does not describe it")
	}
	texts := map[string]string{}
	names := []string{l.Page, l.Instructions}
	for _, m := range l.Media {
		names = append(names, m.Transcript, m.Captions)
	}
	for _, n := range names {
		if n == "" {
			continue
		}
		b, ok := read(n)
		if !ok || !utf8.Valid(b) {
			return l, nil, fmt.Errorf("this AU names %s, which its package does not hold as text", n)
		}
		texts[n] = string(b)
	}
	return l, texts, nil
}

// auStateID is the state document Guildhall keeps for each generated AU in a registration: the person's submitted and draft
// responses and the last result, carried across launches.
const auStateID = "https://guildhall.invalid/cmi5/state/au"

type auDoc struct {
	Responses map[string]string `json:"responses,omitempty"`
	Draft     map[string]string `json:"draft,omitempty"`
	Result    *auDocResult      `json:"result,omitempty"`
	Cards     map[string]auCard `json:"cards,omitempty"` // the flashcards seen
}

type auDocResult struct {
	Score     float64 `json:"score"`
	Passed    bool    `json:"passed"`
	Simulated bool    `json:"simulated,omitempty"` // a Range Unit's result a local check or a Preview made, not a grader
}

// auState is what Guildhall keeps of a generated AU's launch beside its session, in au_sessions.state.
type auState struct {
	Learner LearnerUnit       `json:"learner"`
	Files   map[string]string `json:"files,omitempty"` // archive path to SHA-256 of the files the unit names
	Prefs   api.AUPreferences `json:"prefs"`
	Score   *float64          `json:"score,omitempty"`   // of the quiz submitted in this launch
	Answers int               `json:"answers,omitempty"` // how many were recorded in this launch
}

// AUError is an action on a launch that Guildhall refuses or could not carry out, with the HTTP status to answer and a
// fixed message.
type AUError struct {
	Status int
	Msg    string
}

func (e *AUError) Error() string { return e.Msg }

var (
	errAUReopen   = &AUError{http.StatusConflict, "This activity is no longer open here. Open it again from its Course."}
	errAUReview   = &AUError{http.StatusConflict, "This is a Review: it shows your work and records nothing."}
	errAURecorded = &AUError{http.StatusConflict, "Your answers in this attempt are recorded. To try again, open the quiz again."}
	errAUPassed   = &AUError{http.StatusConflict, "You passed this quiz already; it records nothing more."}
	errAUNotPlay  = &AUError{http.StatusConflict, "This activity is a publisher's, which plays on the delivery site, not here."}
)

// ErrAUReopen refuses an action on a launch that is closed, or that a newer launch of the same AU replaced, as in
// another tab: the page acting on it is out of date and must open the AU again.
var ErrAUReopen = errAUReopen

// auRun is one action on a launch of an AU Guildhall plays itself, with its registration held.
type auRun struct {
	c        *Catalog
	q        *db.Queries
	row      db.LaunchOfRow
	reg      *cmi5.Registration
	s        *cmi5.Session
	st       *auState
	doc      auDoc
	unit     *api.CourseUnit // the private definition, loaded on first use
	viewer   Viewer
	accessOK bool // the person may still take this AU of this version, in this sitting, by a grant it was launched with
	// src is where the AU's package and private definition come from, and files where its view serves the media the unit
	// names: a stored Course version, or a package in memory for a local check and a Preview (LocalAU).
	src   auSource
	files string
}

// auSource is where an AU's package, private definition and files come from.
type auSource interface {
	pkg(ctx context.Context) (Manifest, []byte, error)
	units(ctx context.Context) ([]api.CourseUnit, error)
	file(ctx context.Context, p string) ([]byte, error) // a Course file by its path in the Course
}

// storedSource is a Course version as Guildhall stored and froze it, read with the action's queries.
type storedSource struct{ r *auRun }

func (s storedSource) pkg(ctx context.Context) (Manifest, []byte, error) {
	var m Manifest
	p, err := s.r.q.GetCoursePackage(ctx, s.r.row.CourseID)
	if err != nil {
		return m, nil, err
	}
	if err := json.Unmarshal(p.Manifest, &m); err != nil {
		return m, nil, err
	}
	z, err := s.r.q.GetCoursePackageZip(ctx, s.r.row.CourseID)
	return m, z, err
}

func (s storedSource) units(ctx context.Context) ([]api.CourseUnit, error) {
	co, err := s.r.q.GetCourse(ctx, s.r.row.CourseID)
	if err != nil {
		return nil, err
	}
	return Units(co.Units)
}

func (s storedSource) file(ctx context.Context, p string) ([]byte, error) {
	return s.r.c.CourseFile(ctx, s.r.row.CourseID, p)
}

// onAU runs f on launch id with its registration held, so a later launch, a retry or a second tab waits its turn. The
// launch must be the person's (ErrNoLaunch otherwise) and a generated AU's. With needAccess, it must also still be open
// and the person still allowed to take its AU of its version, in its sitting, by one of the grants it was launched
// with, as the person is now; otherwise f is not run and the answer is errAUReopen, and a session whose
// access is lost ends. What f does is kept as one, or
// nothing of it when f refuses. Every read is made in that one transaction (db.InTx), so an action holds one connection.
func (c *Catalog) onAU(ctx context.Context, who func(context.Context) (Viewer, error), id int64, needAccess bool, f func(ctx context.Context, r *auRun) error) (*auRun, error) {
	first, err := who(ctx)
	if err != nil {
		return nil, err
	}
	var r *auRun
	var lost error
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx := db.InTx(ctx, tx)
		var h *held
		var err error
		if r, h, err = c.auHeld(ctx, db.New(tx), who, id, first.ID); err != nil {
			return err
		}
		switch {
		case needAccess && r.row.State != "active":
			return errAUReopen
		case needAccess && !r.accessOK:
			lost = errAUReopen // losing access ends what is open
			err = h.end(ctx)
		default:
			err = f(ctx, r)
		}
		if err != nil {
			return err
		}
		if err := h.save(ctx); err != nil {
			return err
		}
		if !r.s.Open() {
			r.row.State = "ended"
		}
		st, err := json.Marshal(r.st)
		if err != nil {
			return err
		}
		var score sql.NullFloat64
		if r.st.Score != nil {
			score = sql.NullFloat64{Float64: *r.st.Score, Valid: true}
		}
		return r.q.SaveAUSession(ctx, db.SaveAUSessionParams{LaunchID: id, State: st, Score: score})
	})
	if err = cmp.Or(err, lost); err != nil {
		return nil, err
	}
	r.q = db.Or(ctx, c.pool) // for the view, after the transaction
	return r, nil
}

// auHeld holds the registration of person's launch id and reads the launch and the person as they are now.
func (c *Catalog) auHeld(ctx context.Context, q *db.Queries, who func(context.Context) (Viewer, error), id, person int64) (*auRun, *held, error) {
	of := db.LaunchOfParams{ID: id, PersonID: person}
	row, err := q.LaunchOf(ctx, of)
	if err != nil {
		return nil, nil, db.NoRow(err, ErrNoLaunch)
	}
	if !row.Generated {
		return nil, nil, errAUNotPlay
	}
	h, err := c.hold(ctx, q, row.RegistrationID)
	if err != nil {
		return nil, nil, err
	}
	if row, err = q.LaunchOf(ctx, of); err != nil { // again, in turn
		return nil, nil, err
	}
	v, err := who(ctx)
	if err != nil {
		return nil, nil, err
	}
	if v.ID != person {
		return nil, nil, ErrNoLaunch
	}
	r := &auRun{c: c, q: q, row: row, reg: h.Registration, s: h.session, st: &auState{}, viewer: v, files: fmt.Sprintf("/api/learn/launches/%d/files/", id)}
	r.src = storedSource{r}
	if h.launch != id {
		r.s = &cmi5.Session{}
		if err := json.Unmarshal(row.Session, r.s); err != nil {
			return nil, nil, err
		}
	}
	if err := json.Unmarshal(row.Au, r.st); err != nil {
		return nil, nil, fmt.Errorf("launch %d: its session does not read: %w", id, err)
	}
	if r.accessOK, err = c.auHolds(ctx, v, row); err != nil {
		return nil, nil, err
	}
	return r, h, r.load(ctx)
}

// auHolds reports whether launch row's person may still take its AU of its version, in its sitting, by one of the
// grants it was launched with (as a delivery does).
func (c *Catalog) auHolds(ctx context.Context, v Viewer, row db.LaunchOfRow) (bool, error) {
	t, err := c.target(ctx, v, row.Slug, int(row.AuIndex))
	var ce *ClosedError
	switch {
	case errors.Is(err, ErrNoCourse) || errors.Is(err, ErrNoAU) || errors.As(err, &ce):
		return false, nil
	case err != nil:
		return false, err
	}
	return t.version == row.CourseID && t.sitting == row.Sitting && t.au.Kind != "publisher" &&
		slices.ContainsFunc(row.Grants, func(g string) bool { return slices.Contains(t.grants, g) }), nil
}

// progress is how far the AU is in the registration.
func (r *auRun) progress() cmi5.AUProgress { return r.reg.AUs[int(r.row.AuIndex)] }

// load reads the AU's state document; change changes and keeps it.
func (r *auRun) load(ctx context.Context) error {
	d, err := r.reg.Records.Document(ctx, r.reg.StateKey(int(r.row.AuIndex), auStateID))
	if err != nil || d == nil {
		return err
	}
	return json.Unmarshal(d.Content, &r.doc)
}

func (r *auRun) change(ctx context.Context, f func(d *auDoc)) error {
	f(&r.doc)
	b, err := json.Marshal(r.doc)
	if err != nil {
		return err
	}
	return r.reg.Records.PutDocument(ctx, r.reg.StateKey(int(r.row.AuIndex), auStateID), &cmi5.Document{Type: "application/json", Content: b, Updated: time.Now().UTC()})
}

// open refuses an action on a session that is not started and running.
func (r *auRun) open() error {
	if !r.s.Initialized || !r.s.Open() {
		return errAUReopen
	}
	return nil
}

// definition is the AU's private definition: its answers and feedback, from the Course version.
func (r *auRun) definition(ctx context.Context) (api.CourseUnit, error) {
	if r.unit != nil {
		return *r.unit, nil
	}
	units, err := r.src.units(ctx)
	if err != nil {
		return api.CourseUnit{}, err
	}
	i := slices.IndexFunc(units, func(u api.CourseUnit) bool { return u.Key == r.st.Learner.Key && u.Kind == r.st.Learner.Kind })
	if i < 0 {
		return api.CourseUnit{}, &AUError{http.StatusConflict, "This activity has no definition in its Course version."}
	}
	r.unit = &units[i]
	return units[i], nil
}

// StartAU starts launch id of a generated AU: it loads the shipped entry and its learner data from the frozen package,
// the learner preferences and the AU's saved state, and records initialized. Starting a started launch returns its view.
func (c *Catalog) StartAU(ctx context.Context, who func(context.Context) (Viewer, error), id int64) (api.AUView, error) {
	return c.act(ctx, who, id, func(ctx context.Context, r *auRun) error { return r.start(ctx) })
}

// act runs f on launch id as onAU does and answers the AU's view.
func (c *Catalog) act(ctx context.Context, who func(context.Context) (Viewer, error), id int64, f func(ctx context.Context, r *auRun) error) (api.AUView, error) {
	r, err := c.onAU(ctx, who, id, true, f)
	if err != nil {
		return api.AUView{}, err
	}
	return r.view(ctx)
}

func (r *auRun) start(ctx context.Context) error {
	if r.s.Initialized {
		return r.open()
	}
	m, z, err := r.src.pkg(ctx)
	if err != nil {
		return err
	}
	if int(r.row.AuIndex) >= len(m.AUs) {
		return ErrNoAU
	}
	learner, texts, err := LoadEntry(z, m.AUs[r.row.AuIndex])
	if err != nil {
		return &AUError{http.StatusConflict, "This activity's package is not one Guildhall can play: " + err.Error()}
	}
	st := r.st
	st.Learner, st.Files = learner, map[string]string{}
	named := map[string]bool{}
	for n := range texts {
		named[n] = true
	}
	for _, md := range learner.Media {
		named[md.File], named[md.Captions] = true, true
	}
	for _, f := range m.Files {
		if named[f.Path] {
			st.Files[f.Path] = f.SHA256
		}
	}
	st.Prefs = api.AUPreferences{Language: packageLang, Audio: "on"}
	var p struct {
		Language string `json:"languagePreference"`
		Audio    string `json:"audioPreference"`
	}
	if json.Unmarshal(r.reg.Preferences, &p) == nil {
		if languages.MatchString(p.Language) {
			st.Prefs.Language, _, _ = strings.Cut(p.Language, ",")
		}
		if p.Audio == "on" || p.Audio == "off" {
			st.Prefs.Audio = p.Audio
		}
	}
	r.s.Preferences = true
	return r.reg.Report(ctx, r.s, cmi5.VerbInitialized, nil)
}

// languages is a cmi5 languagePreference: language codes separated by commas.
var languages = regexp.MustCompile(`^[-A-Za-z0-9]+(?:,[-A-Za-z0-9]+)*$`)

// complete records the AU completed, once in its registration.
func (r *auRun) complete(ctx context.Context) error {
	if r.progress().Completed {
		return nil
	}
	return r.reg.Report(ctx, r.s, cmi5.VerbCompleted, map[string]any{"completion": true})
}

// CompleteAU records a page as completed: its criterion is that the person read it to the end and said so.
func (c *Catalog) CompleteAU(ctx context.Context, who func(context.Context) (Viewer, error), id int64) (api.AUView, error) {
	return c.act(ctx, who, id, func(ctx context.Context, r *auRun) error { return r.completePage(ctx) })
}

func (r *auRun) completePage(ctx context.Context) error {
	if err := r.open(); err != nil {
		return err
	}
	switch {
	case r.s.Mode != cmi5.Normal:
		return errAUReview
	case r.st.Learner.Kind != KindPage:
		return &AUError{http.StatusConflict, "Only a page is completed by reading it."}
	}
	return r.complete(ctx)
}

// SaveAU saves a knowledge check's or quiz's responses so far as a draft, without answering them. The answers of a
// quiz's submission are never written over.
func (c *Catalog) SaveAU(ctx context.Context, who func(context.Context) (Viewer, error), id int64, responses map[string]string) (api.AUView, error) {
	return c.act(ctx, who, id, func(ctx context.Context, r *auRun) error { return r.saveDraft(ctx, responses) })
}

func (r *auRun) saveDraft(ctx context.Context, responses map[string]string) error {
	if err := r.writable(ctx); err != nil {
		return err
	}
	if err := r.checkResponses(ctx, responses, false); err != nil {
		return err
	}
	if r.st.Learner.Kind == KindQuiz {
		switch {
		case r.st.Score != nil:
			return errAURecorded
		case r.progress().Passed:
			return errAUPassed
		}
	}
	return r.change(ctx, func(d *auDoc) { d.Draft = maps.Clone(responses) })
}

func (r *auRun) writable(ctx context.Context) error {
	if err := r.open(); err != nil {
		return err
	}
	switch {
	case r.s.Mode != cmi5.Normal:
		return errAUReview
	case r.st.Learner.Kind != KindKnowledgeCheck && r.st.Learner.Kind != KindQuiz:
		return &AUError{http.StatusConflict, "This activity has no questions."}
	}
	_, err := r.definition(ctx)
	return err
}

// checkResponses refuses a response to a question the unit does not ask, or a choice it does not offer; all, for a
// quiz's submission, needs every question answered.
func (r *auRun) checkResponses(ctx context.Context, responses map[string]string, all bool) error {
	u, err := r.definition(ctx)
	if err != nil {
		return err
	}
	if len(responses) == 0 && all {
		return &AUError{http.StatusBadRequest, "Answer every question."}
	}
	for qk, given := range responses {
		i := slices.IndexFunc(u.Questions, func(q api.Question) bool { return q.Key == qk })
		switch {
		case i >= 0 && u.Questions[i].Kind == questionFillIn && utf8.RuneCountInString(given) > maxLine:
			return &AUError{http.StatusBadRequest, fmt.Sprintf("An answer may be at most %d characters.", maxLine)}
		case i >= 0 && u.Questions[i].Kind == questionFillIn && plainAnswer(given) == "" && all:
			return &AUError{http.StatusBadRequest, "Answer every question before you submit."}
		case i < 0 || !takes(u.Questions[i], given):
			return &AUError{http.StatusBadRequest, "An answer names a question or choice this activity does not have."}
		}
	}
	if all && len(responses) != len(u.Questions) {
		return &AUError{http.StatusBadRequest, "Answer every question before you submit."}
	}
	return nil
}

// RespondAU answers questions: a knowledge check's (any of them; each answered question shows its feedback, and the
// check is completed once every question has an answer), or a quiz's (all of them, once per launch: completed, then
// passed or failed on the share of weight right, compared as the pass mark is published). The same answers again change
// nothing; other answers in the same launch are refused.
func (c *Catalog) RespondAU(ctx context.Context, who func(context.Context) (Viewer, error), id int64, responses map[string]string) (api.AUView, error) {
	return c.act(ctx, who, id, func(ctx context.Context, r *auRun) error { return r.answer(ctx, responses) })
}

func (r *auRun) answer(ctx context.Context, responses map[string]string) error {
	if r.st.Learner.Kind == KindFlashcards {
		return r.turn(ctx, responses)
	}
	if err := r.writable(ctx); err != nil {
		return err
	}
	if r.st.Learner.Kind == KindQuiz {
		return r.submit(ctx, responses)
	}
	u, _ := r.definition(ctx)
	if err := r.checkResponses(ctx, responses, false); err != nil {
		return err
	}
	if len(responses) > 0 {
		for q, given := range responses {
			if plainAnswer(given) == "" {
				return &AUError{http.StatusBadRequest, "Write an answer to question " + q + " first."}
			}
		}
		if err := r.answered(ctx, u, responses); err != nil {
			return err
		}
		if err := r.change(ctx, func(d *auDoc) {
			if d.Responses == nil {
				d.Responses = map[string]string{}
			}
			maps.Copy(d.Responses, responses)
			for k := range responses {
				delete(d.Draft, k)
			}
		}); err != nil {
			return err
		}
	}
	if len(r.doc.Responses) == len(u.Questions) {
		return r.complete(ctx)
	}
	return nil
}

// submit grades a quiz's submission and records it.
func (r *auRun) submit(ctx context.Context, responses map[string]string) error {
	if err := r.checkResponses(ctx, responses, true); err != nil {
		return err
	}
	if r.st.Score != nil {
		if !maps.Equal(r.doc.Responses, responses) {
			return errAURecorded
		}
		return nil
	}
	if r.progress().Passed {
		return errAUPassed
	}
	u, _ := r.definition(ctx)
	correct, total := 0, 0
	for _, q := range u.Questions {
		w := 1
		if q.Weight != nil {
			w = *q.Weight
		}
		total += w
		if right(q, responses[q.Key]) {
			correct += w
		}
	}
	passed := Reaches(correct, total, u.PassMark)
	score := math.Round(float64(correct)*100/float64(total)) / 100
	if !passed {
		score = min(score, 0.99) // 299 of 300 are not every point, and a score at the mark cannot have failed (9.3.6)
	}
	if err := r.answered(ctx, u, responses); err != nil {
		return err
	}
	if err := r.complete(ctx); err != nil {
		return err
	}
	verb := cmi5.VerbFailed
	if passed {
		verb = cmi5.VerbPassed
	}
	if err := r.reg.Report(ctx, r.s, verb, map[string]any{"score": map[string]any{"scaled": score}, "success": passed}); err != nil {
		return err
	}
	r.st.Score = &score
	return r.change(ctx, func(d *auDoc) {
		d.Responses, d.Draft, d.Result = maps.Clone(responses), nil, &auDocResult{Score: score, Passed: passed}
	})
}

// CloseAU ends the launch: its session is terminated, also when the person may no longer take it. A launch that is over
// already stays as it is.
func (c *Catalog) CloseAU(ctx context.Context, who func(context.Context) (Viewer, error), id int64) error {
	_, err := c.onAU(ctx, who, id, false, func(ctx context.Context, r *auRun) error {
		if !r.s.Open() {
			return nil
		}
		return r.reg.End(ctx)
	})
	return err
}

// AUFile is a media or captions file the started unit of launch id names, by its path in the Course, with the
// frozen package's bytes (checked against its manifest).
func (c *Catalog) AUFile(ctx context.Context, who func(context.Context) (Viewer, error), id int64, p string) ([]byte, error) {
	var sum string
	var version int64
	_, err := c.onAU(ctx, who, id, true, func(_ context.Context, r *auRun) error {
		if err := r.open(); err != nil {
			return err
		}
		for _, root := range []string{contentRoot, importContentRoot} { // Guildhall's package, or one composed with a publisher's
			if slices.ContainsFunc(r.st.Learner.Media, func(m learnerMedia) bool { return m.File == root+p || m.Captions == root+p }) {
				sum, version = r.st.Files[root+p], r.row.CourseID
			}
		}
		return nil
	})
	if errors.Is(err, errAUReopen) || errors.Is(err, errAUNotPlay) {
		return nil, ErrNoCourseFile // a launch that is over, or not the person's to take now, serves nothing
	} else if err != nil {
		return nil, err
	}
	if sum == "" {
		return nil, ErrNoCourseFile
	}
	return c.checkedFile(ctx, version, p, sum)
}

// checkedFile is file p of Course version id, when its bytes are the frozen package's.
func (c *Catalog) checkedFile(ctx context.Context, version int64, p, sum string) ([]byte, error) {
	b, err := c.CourseFile(ctx, version, p)
	if err != nil {
		return nil, err
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != sum {
		return nil, ErrNoCourseFile
	}
	return b, nil
}

// courseRel is a learner file's path in the Course folder, from its path in Guildhall's package or in one composed with
// a publisher's.
func courseRel(p string) string {
	if q, ok := strings.CutPrefix(p, importContentRoot); ok {
		return q
	}
	return strings.TrimPrefix(p, contentRoot)
}

// view is the AU as its player view shows it now.
func (r *auRun) view(ctx context.Context) (api.AUView, error) {
	var err error
	st := r.st
	course := courseRel
	file := func(p string) string {
		if p == "" {
			return ""
		}
		return r.files + (&url.URL{Path: course(p)}).EscapedPath()
	}
	text := func(p string) (string, error) {
		if p == "" {
			return "", nil
		}
		b, err := r.src.file(ctx, course(p))
		if err == nil && digestOf(b) != st.Files[p] {
			err = ErrNoCourseFile
		}
		return string(b), err
	}
	l := st.Learner
	v := api.AUView{Launch: r.row.ID, CourseID: r.row.CourseID, AU: int(r.row.AuIndex), Mode: r.s.Mode,
		Open: r.open() == nil && r.row.State == "active", Kind: l.Kind, Title: cmpOr(l.Title, l.Key),
		MoveOn: l.MoveOn, PassMark: l.PassMark, Summary: l.Summary, Minutes: l.Minutes, Preferences: st.Prefs}
	if p := cmpOr(l.Page, l.Instructions); p != "" {
		if v.Text, err = text(p); err != nil {
			return api.AUView{}, err
		}
		v.Page = course(p)
	}
	for _, m := range l.Media {
		kind := "video"
		if ext := strings.ToLower(path.Ext(m.File)); ext == ".mp3" || ext == ".m4a" || ext == ".ogg" {
			kind = "audio"
		}
		t, err := text(m.Transcript)
		if err != nil {
			return api.AUView{}, err
		}
		v.Media = append(v.Media, api.AUMedia{Kind: kind, File: file(m.File), Alt: m.Alt, Captions: file(m.Captions), Transcript: t,
			TranscriptPath: course(m.Transcript)})
	}
	for _, q := range l.Questions {
		aq := api.AUQuestion{Key: q.Key, Kind: q.Kind, Prompt: q.Prompt, Weight: q.Weight, Choices: []api.AUChoice{}}
		for _, ch := range q.Choices {
			aq.Choices = append(aq.Choices, api.AUChoice{Key: ch.Key, Text: ch.Text})
		}
		v.Questions = append(v.Questions, aq)
	}
	v.Sheet, v.Cards = l.Sheet, r.cards()
	d, done := r.doc, r.progress()
	v.Saved = api.AUSaved{Responses: map[string]string{}, Completed: done.Completed, Passed: done.Passed, Satisfied: done.Satisfied}
	maps.Copy(v.Saved.Responses, d.Responses)
	maps.Copy(v.Saved.Responses, d.Draft)
	if l.Kind == KindKnowledgeCheck {
		u, err := r.definition(ctx)
		if err != nil {
			return api.AUView{}, err
		}
		v.Saved.Feedback = map[string]api.AUFeedback{}
		for _, q := range u.Questions {
			given, ok := d.Responses[q.Key]
			if !ok || !takes(q, given) {
				continue
			}
			says := q.Feedback
			if i := slices.IndexFunc(q.Choices, func(c api.Choice) bool { return c.Key == given }); q.Kind == "" && i >= 0 {
				says = q.Choices[i].Feedback
			}
			v.Saved.Feedback[q.Key] = api.AUFeedback{Response: given, Correct: right(q, given), Feedback: says}
		}
	}
	if res := d.Result; res != nil {
		v.Saved.Result = &api.AUResult{Score: res.Score, Passed: res.Passed, Simulated: res.Simulated, ThisSession: r.s.Passed || r.s.Failed}
	}
	return v, nil
}
