package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// ActorHome is the home page of every person's xAPI actor: an account with a random name, so no email or other
// personal detail is ever in a statement.
const ActorHome = "https://guildhall.invalid/person"

// playable is a Course version as the engine plays it, from its frozen package.
type playable struct {
	m      Manifest
	course *cmi5.Course
}

// cmi5Course is the Course of manifest m; key tells it from every other version's.
func cmi5Course(m Manifest, key string) *cmi5.Course {
	aus := make([]cmi5.AU, len(m.AUs))
	for i, a := range m.AUs {
		aus[i] = cmi5.AU{Publisher: a.ID, MoveOn: a.EffectiveMoveOn, Mastery: a.MasteryScore, Parameters: a.LaunchParameters,
			Entitlement: a.EntitlementKey, Blocks: a.Blocks}
	}
	return cmi5.New(key, m.CourseID, aus)
}

// playable is Course version id, read once: a frozen package never changes.
func (c *Catalog) playable(ctx context.Context, q *db.Queries, id int64) (*playable, error) {
	if p, ok := c.playables.Load(id); ok {
		return p.(*playable), nil
	}
	row, err := q.GetCoursePackage(ctx, id)
	if err != nil {
		return nil, err
	}
	p := &playable{}
	if err := json.Unmarshal(row.Manifest, &p.m); err != nil {
		return nil, err
	}
	p.course = cmi5Course(p.m, row.ActivityKey)
	c.playables.Store(id, p)
	return p, nil
}

// held is a registration in q's write transaction, with its active launch: whatever changes it is kept by save.
type held struct {
	*cmi5.Registration
	q                   *db.Queries
	id, person, sitting int64
	m                   Manifest
	launch              int64         // the active launch; 0 when there is none
	session             *cmi5.Session // and its session
	was                 bool          // satisfied before
}

// register is the ID of person's registration in version and sitting (0 outside an Exam), made on first use with their
// actor. Outside an Exam it is where they start, so later releases of the Course leave them on it.
func register(ctx context.Context, q *db.Queries, person, version, sitting int64) (int64, error) {
	if _, err := q.EnsureActor(ctx, db.EnsureActorParams{PersonID: person, Actor: cmi5.UUID()}); err != nil {
		return 0, err
	}
	if err := q.AddRegistration(ctx, db.AddRegistrationParams{PersonID: person, CourseID: version, Sitting: sitting, Code: cmi5.UUID()}); err != nil {
		return 0, err
	}
	if sitting == 0 {
		if err := q.StartRelease(ctx, db.StartReleaseParams{PersonID: person, ID: version}); err != nil {
			return 0, err
		}
	}
	return q.FindRegistration(ctx, db.FindRegistrationParams{PersonID: person, CourseID: version, Sitting: sitting})
}

// hold reads registration id in q's write transaction, so nothing else changes it until that ends.
func (c *Catalog) hold(ctx context.Context, q *db.Queries, id int64) (*held, error) {
	r, err := q.HoldRegistration(ctx, id)
	if err != nil {
		return nil, err
	}
	p, err := c.playable(ctx, q, r.CourseID)
	if err != nil {
		return nil, err
	}
	h := &held{Registration: &cmi5.Registration{Code: r.Code, Actor: cmi5.Agent(ActorHome, r.Actor), Course: p.course, Records: records{q, id}},
		q: q, id: id, person: r.PersonID, sitting: r.Sitting, m: p.m}
	if r.Preferences.Valid {
		h.Preferences = []byte(r.Preferences.String)
	}
	if r.Progress != nil {
		if err := json.Unmarshal(r.Progress, &h.Progress); err != nil {
			return nil, err
		}
	}
	h.was = h.Satisfied
	l, err := q.ActiveLaunch(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return h, nil
	} else if err != nil {
		return nil, err
	}
	h.launch, h.session = l.ID, &cmi5.Session{}
	h.Live = h.session
	return h, json.Unmarshal(l.Session, h.session)
}

// save keeps the registration's progress and its launch's session, and ends the launch once the session is over. A
// Course satisfied now may complete a Campaign or the pipeline of a Work Role: that is written in the same transaction.
func (h *held) save(ctx context.Context) error {
	b, err := json.Marshal(h.Progress)
	if err != nil {
		return err
	}
	if err := h.q.SaveRegistration(ctx, db.SaveRegistrationParams{ID: h.id, Progress: b, Satisfied: h.Satisfied}); err != nil {
		return err
	}
	if h.launch != 0 {
		if b, err = json.Marshal(h.session); err != nil {
			return err
		}
		if err := h.q.SaveLaunch(ctx, db.SaveLaunchParams{ID: h.launch, Session: b, Over: !h.session.Open()}); err != nil {
			return err
		}
	}
	if !h.Satisfied || h.was || h.sitting != 0 {
		return nil
	}
	if err := recordReceipts(ctx, h.q, h.person, localDay()); err != nil {
		return err
	}
	return RecordQualified(ctx, h.q, h.person, 0)
}

// end ends the open session with no outcome: Guildhall says terminated for an AU it plays itself, and as the LMS
// abandoned for a publisher's.
func (h *held) end(ctx context.Context) error {
	if h.Live != nil && h.m.AUs[h.Live.AU].Kind == "publisher" {
		return h.Abandon(ctx)
	}
	return h.End(ctx)
}

// endSitting ends what is open in person's sitting of an Exam on version: launch alone when it is not 0.
func (c *Catalog) endSitting(ctx context.Context, q *db.Queries, person, version, sitting, launch int64) error {
	id, err := q.FindRegistration(ctx, db.FindRegistrationParams{PersonID: person, CourseID: version, Sitting: sitting})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	h, err := c.hold(ctx, q, id)
	if err != nil || h.Live == nil || launch != 0 && launch != h.launch {
		return err
	}
	if err := h.end(ctx); err != nil {
		return err
	}
	return h.save(ctx)
}

// result is Guildhall's grade of a Range Unit on its way into the registration.
type result struct {
	person, version, sitting int64
	unit                     string
	launch                   int64 // the launch it was submitted in; 0 in an Exam, where the sign-off decides
	points, total            int32
	passed                   bool
	signedOff                string // the statement of the sign-off that passed the Exam; empty outside one and after a failed one
}

// score is points of total as a statement gives them; success and no score when nothing was graded.
func score(points, total int32, success bool) map[string]any {
	res := map[string]any{"success": success}
	if total > 0 {
		res["score"] = map[string]any{"scaled": math.Round(float64(points)/float64(total)*1e4) / 1e4, "raw": points, "min": 0, "max": total}
	}
	return res
}

// decide files the sign-off of a person's sitting by signer, in q's transaction, as one statement about the Exam, and
// returns its ID.
func (c *Catalog) decide(ctx context.Context, q *db.Queries, person, version, sitting, signer int64, points, total int32, passed bool) (string, error) {
	id, err := register(ctx, q, person, version, sitting)
	if err != nil {
		return "", err
	}
	h, err := c.hold(ctx, q, id)
	if err != nil {
		return "", err
	}
	name, err := q.EnsureActor(ctx, db.EnsureActorParams{PersonID: signer, Actor: cmi5.UUID()})
	if err != nil {
		return "", err
	}
	fact, err := h.Assess(ctx, -1, h.Course.ID, cmi5.Agent(ActorHome, name), score(points, total, passed))
	if err != nil {
		return "", err
	}
	return fact, h.save(ctx)
}

// record files a graded or signed result in its registration, in q's transaction. It goes through the open session of
// its own launch while the unit is unmet: completed, passed or failed, and terminated. Otherwise the session it closes
// ends with no outcome and the result is filed as Guildhall's own scored statement. A pass still unmet is then waived,
// naming that statement; in an Exam the sign-off's pass is what waives, whatever the unit's own result.
func (c *Catalog) record(ctx context.Context, q *db.Queries, r result) error {
	p, err := c.playable(ctx, q, r.version)
	if err != nil {
		return err
	}
	au := slices.IndexFunc(p.m.AUs, func(a PackageAU) bool { return a.Kind == KindRange && a.Key == r.unit })
	if au < 0 {
		return fmt.Errorf("the Range Unit %s is not in the package of version %d", r.unit, r.version)
	}
	id, err := register(ctx, q, r.person, r.version, r.sitting)
	if err != nil {
		return err
	}
	h, err := c.hold(ctx, q, id)
	if err != nil {
		return err
	}
	res := score(r.points, r.total, r.passed)
	own := h.launch != 0 && h.launch == r.launch
	if own && h.session.Initialized && h.session.Mode == cmi5.Normal && !h.AUs[au].Satisfied && !h.AUs[au].Passed {
		if s, ok := res["score"].(map[string]any); ok {
			res["score"] = map[string]any{"scaled": s["scaled"]}
		}
		verb := cmi5.VerbFailed
		if r.passed {
			verb = cmi5.VerbPassed
			if !h.AUs[au].Completed {
				if err := h.Report(ctx, h.session, cmi5.VerbCompleted, map[string]any{"completion": true}); err != nil {
					return err
				}
			}
		}
		if err := h.Report(ctx, h.session, verb, res); err != nil {
			return err
		}
		if err := h.end(ctx); err != nil {
			return err
		}
		return h.save(ctx)
	}
	if h.Live != nil && h.Live.AU == au && (own || r.passed || r.launch == 0) {
		if err := h.end(ctx); err != nil {
			return err
		}
	}
	fact, err := h.Assess(ctx, au, "https://guildhall.invalid/range-unit/"+p.m.Course+"/"+url.PathEscape(r.unit), nil, res)
	if err != nil {
		return err
	}
	why := ""
	if r.signedOff != "" {
		why = "Administrative: the Exam was signed off as passed, statement " + r.signedOff
	} else if r.passed && r.sitting == 0 && p.m.AUs[au].EffectiveMoveOn != MoveOnNotApplicable {
		why = "Guildhall assessed pass, fact " + fact
	}
	if why != "" {
		if err := h.Waive(ctx, au, why); err != nil {
			return err
		}
	}
	return h.save(ctx)
}

// RecordAttempt files graded Attempt id in the grade's own transaction tx. An Exam's Attempts are not filed, only its
// signed results are (SignOff); a unit's last Submit in the sitting ends its session, with no outcome.
func (c *Catalog) RecordAttempt(ctx context.Context, tx *db.Tx, id int64) error {
	q := db.New(tx)
	a, err := q.GetAttempt(ctx, id)
	if err != nil {
		return err
	}
	if asg := a.AssignmentID.Int64; a.AssignmentID.Valid {
		co, err := q.GetCourse(ctx, a.CourseID)
		if err != nil {
			return err
		}
		us, err := units(co)
		if err != nil {
			return err
		}
		sits, err := sittings(ctx, q, asg, a.PersonID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(us, func(u api.CourseUnit) bool { return u.Key == a.Unit })
		if i < 0 || !sits[[2]int64{asg, a.PersonID}].used(us[i]) {
			return nil
		}
		return c.endSitting(ctx, q, a.PersonID, a.CourseID, asg, a.LaunchID.Int64)
	}
	if !a.LaunchID.Valid {
		return nil
	}
	return c.record(ctx, q, result{person: a.PersonID, version: a.CourseID, unit: a.Unit, launch: a.LaunchID.Int64,
		points: a.Points, total: a.Total, passed: a.Passed})
}

// records keeps a registration's statements and documents in the database, in q's transaction.
type records struct {
	q  *db.Queries
	id int64
}

func (r records) Statement(ctx context.Context, id string) ([]byte, error) {
	b, err := r.q.GetStatement(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return []byte(b), err
}

func (r records) Append(ctx context.Context, s cmi5.Statement) error {
	p := db.AddStatementParams{ID: s.ID, RegistrationID: r.id, Session: s.Session, AuIndex: int32(s.AU), Lms: s.LMS, Verb: s.Verb,
		Body: string(s.Body), StoredAt: db.At(s.Stored), ContextRegistration: s.Registration, Ref: s.Ref}
	if err := r.q.AddStatement(ctx, p); err != nil {
		return err
	}
	for _, t := range s.Terms {
		if err := r.q.AddStatementTerm(ctx, db.AddStatementTermParams{StatementID: s.ID, Term: t.Value, Broad: t.Broad}); err != nil {
			return err
		}
	}
	if err := r.q.QueueCopy(ctx, s.ID); err != nil {
		return err
	}
	for _, f := range s.Files {
		if err := r.q.AddAttachment(ctx, db.AddAttachmentParams{StatementID: s.ID, Sha2: f.SHA2, ContentType: f.Type, Content: append([]byte{}, f.Content...)}); err != nil {
			return err
		}
	}
	return nil
}

func (r records) Document(ctx context.Context, k cmi5.Key) (*cmi5.Document, error) {
	d, err := r.q.GetDocument(ctx, db.GetDocumentParams{RegistrationID: r.id, Resource: k.Resource, Activity: k.Activity, Agent: k.Agent,
		ContextRegistration: k.Registration, DocID: k.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &cmi5.Document{Type: d.ContentType, Content: d.Content, Updated: d.UpdatedAt.Time}, nil
}

func (r records) PutDocument(ctx context.Context, k cmi5.Key, d *cmi5.Document) error {
	if d == nil {
		return r.q.DeleteDocument(ctx, db.DeleteDocumentParams{RegistrationID: r.id, Resource: k.Resource, Activity: k.Activity, Agent: k.Agent,
			ContextRegistration: k.Registration, DocID: k.ID})
	}
	return r.q.PutDocument(ctx, db.PutDocumentParams{RegistrationID: r.id, Resource: k.Resource, Activity: k.Activity, Agent: k.Agent,
		ContextRegistration: k.Registration, DocID: k.ID, ContentType: d.Type, Content: append([]byte{}, d.Content...),
		UpdatedAt: db.At(d.Updated)})
}

func (r records) Documents(ctx context.Context, k cmi5.Key, since time.Time) ([]string, error) {
	return r.q.ListDocuments(ctx, db.ListDocumentsParams{RegistrationID: r.id, Resource: k.Resource, Activity: k.Activity, Agent: k.Agent,
		ContextRegistration: k.Registration, UpdatedAt: db.At(since)})
}
