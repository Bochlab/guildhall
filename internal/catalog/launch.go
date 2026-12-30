package catalog

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

var (
	// ErrNoAU refuses a launch of an AU index the version's package does not have.
	ErrNoAU = errors.New("this Course has no such AU")
	// ErrNoLaunch is a launch that is not the person's, or none at all.
	ErrNoLaunch = errors.New("no such launch")
)

// launchTarget is what a person's launch of a Course resolves to.
type launchTarget struct {
	version int64
	sitting int64 // the Exam's Assignment, 0 for ordinary learning
	au      PackageAU
	files   []PackageFile
	grants  []string // what lets the person launch it now (access.grantsOf), each kept with the launch
}

// Want is the Course version and unit a launch was asked for from a page (api.AULaunchRequest), whose zero values check
// nothing, and whether the browser keeps scripts from the login's cookie.
type Want struct {
	Version      int64
	Unit         string
	CookiesApart bool
}

// mismatch reports whether t is another version or unit than w names.
func (w Want) mismatch(t launchTarget) bool {
	return (w.Version != 0 && w.Version != t.version) || (w.Unit != "" && w.Unit != t.au.ID && (t.au.Key == "" || w.Unit != t.au.Key))
}

// noCookieRule refuses a publisher's AU on Guildhall's own host name to a browser without the __Host-Http- cookie rule
// (hosting.SharesHost): there a package's script could plant a login or a single sign-on of its choosing.
const noCookieRule = "This browser cannot keep a publisher's Course apart from your login, so Guildhall did not open it. Use a current Chrome, Edge or Firefox, or ask an Admin to give publisher packages a separate address (GUILDHALL_DELIVERY_URL)."

// target resolves the launch of AU index of the Course slug by the Learn rule: the version the person takes (an
// Exam's sitting version), refused when they may not see it (ErrNoCourse), may not launch it today (a ClosedError)
// or it is retired.
func (c *Catalog) target(ctx context.Context, v Viewer, slug string, index int) (launchTarget, error) {
	var t launchTarget
	cs, err := c.learn(ctx, v, slug)
	if err != nil {
		return t, err
	}
	if len(cs) == 0 {
		return t, ErrNoCourse
	}
	co := cs[0]
	acc, err := c.access(ctx, v)
	if err != nil {
		return t, err
	}
	switch {
	case co.Retired:
		return t, &ClosedError{ErrCourseRetired.Error()}
	case co.Exam != nil && co.Exam.Blocked != "":
		return t, &ClosedError{co.Exam.Blocked}
	case co.Exam == nil:
		if why := acc.blocked("course", slug); why != "" {
			return t, &ClosedError{why}
		}
	}
	t.version = co.ID
	if co.Exam != nil {
		t.sitting = co.Exam.AssignmentID
		t.grants = []string{fmt.Sprintf("assignment:%d", t.sitting)}
	}
	p, err := c.playable(ctx, db.Or(ctx, c.pool), co.ID)
	if err != nil {
		return t, err
	}
	if index < 0 || index >= len(p.m.AUs) {
		return t, ErrNoAU
	}
	t.au, t.files = p.m.AUs[index], p.m.Files
	if co.Exam == nil {
		t.grants = acc.grantsOf(slug, t.au.Key)
		if len(t.grants) == 0 {
			return t, ErrNoAU
		}
	}
	// A Range Unit that cannot be launched today (its Blueprint retired, an Exam's Submits used) is not launched as an AU either.
	if i := slices.IndexFunc(co.Units, func(u api.LearnUnit) bool { return t.au.Key != "" && u.Key == t.au.Key }); i >= 0 && co.Units[i].Blocked != "" {
		return t, &ClosedError{co.Units[i].Blocked}
	}
	// A publisher's AU runs its own scripts, so it plays only from the publisher site.
	if t.au.Kind == "publisher" && !c.delivery.Ready() {
		return t, &ClosedError{deliveryClosed}
	}
	return t, nil
}

// Launch launches AU index of the Course slug for the person, in mode (empty: Normal, or Review once it is satisfied, but for a Range Unit),
// returning to returnURL. It ends the registration's open session. Access is checked first, and again once the launch
// has its turn on the registration: who resolves the person asking as the access rule sees them then, so a login, role,
// disabled flag or local day that changed while it waited counts.
//
// login is the key of the login asking (identity.LoginKey): a publisher's AU is handed to the browser on the publisher
// site bound to it.
func (c *Catalog) Launch(ctx context.Context, who func(context.Context) (Viewer, error), slug string, index int, want Want, mode, returnURL string, login []byte) (api.Launch, error) {
	var out api.Launch
	v, err := who(ctx)
	if err != nil {
		return out, err
	}
	first, err := c.target(ctx, v, slug, index)
	if err != nil {
		return out, err
	}
	if want.mismatch(first) {
		return out, ChangedError{}
	}
	if first.au.Kind == "publisher" && c.delivery.SharesHost() && !want.CookiesApart {
		return out, &ClosedError{noCookieRule}
	}
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		q, ctx := db.New(tx), db.InTx(ctx, tx)
		// Before anything is recorded: a registration is what lets someone go on with a Course that is retired.
		now, err := who(ctx)
		if err != nil {
			return err
		}
		if now.ID != v.ID {
			return ErrNoCourse
		}
		t, err := c.target(ctx, now, slug, index)
		if err != nil {
			return err
		}
		if t.version != first.version || t.sitting != first.sitting || want.mismatch(t) {
			return ChangedError{}
		}
		id, err := register(ctx, q, v.ID, t.version, t.sitting)
		if err != nil {
			return err
		}
		if t.sitting != 0 { // the first launch starts it, on this version from then on
			if _, err := q.TakeExam(ctx, db.TakeExamParams{AssignmentID: t.sitting, PersonID: v.ID, CourseID: sql.NullInt64{Int64: t.version, Valid: true}}); err != nil {
				return err
			}
		}
		h, err := c.hold(ctx, q, id)
		if err != nil {
			return err
		}
		out, err = c.launch(ctx, h, t, index, mode, returnURL, login)
		return err
	})
	return out, err
}

func (c *Catalog) launch(ctx context.Context, h *held, t launchTarget, index int, mode, returnURL string, login []byte) (api.Launch, error) {
	if mode == "" && t.au.Kind == KindRange {
		mode = cmi5.Normal // it takes Submits after a pass too
	}
	// The address the AU is served at, which its launched statement names.
	at, host := fmt.Sprintf("%s/activities/%d", returnURL, index), ""
	if t.au.Kind == "publisher" {
		host = strings.ToLower(rand.Text())
		at = c.delivery.Launch(host) + auAddress(t.au.URL)
	}
	s, err := h.Launch(ctx, index, mode, at, returnURL)
	if err != nil {
		return api.Launch{}, err
	}
	if err := h.save(ctx); err != nil {
		return api.Launch{}, err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return api.Launch{}, err
	}
	id, err := h.q.AddLaunch(ctx, db.AddLaunchParams{RegistrationID: h.id, AuIndex: int32(index), Mode: s.Mode, Session: b})
	if err != nil {
		return api.Launch{}, err
	}
	out := api.Launch{ID: id, CourseID: t.version, AU: index, Mode: s.Mode, State: "active"}
	if t.au.Kind != "publisher" {
		return out, h.q.AddAUSession(ctx, db.AddAUSessionParams{LaunchID: id, Grants: t.grants})
	}
	handoff := rand.Text()
	out.URL, out.LaunchMethod = c.delivery.Launch(host)+"/handoff/"+handoff, t.au.LaunchMethod
	return out, h.q.AddDelivery(ctx, db.AddDeliveryParams{LaunchID: id, Host: host, Login: login, Grants: t.grants,
		HandoffHash: tokenDigest(handoff), HandoffExpiresAt: db.At(time.Now().Add(c.handoffTTL))})
}

// entry is where the browser opens the AU of session s, served under base, the launch's own address: its address and the
// launch parameters (cmi5 8.1).
func entry(r *cmi5.Registration, s *cmi5.Session, auURL, base string) (string, error) {
	actor, err := json.Marshal(r.Actor)
	if err != nil {
		return "", err
	}
	sep := "?"
	if strings.Contains(auURL, "?") {
		sep = "&"
	}
	return base + auAddress(auURL) + sep + url.Values{"endpoint": {base + "/lrs"}, "fetch": {base + "/fetch"}, "actor": {string(actor)},
		"activityId": {r.Course.AUs[s.AU].ID}, "registration": {r.Code}}.Encode(), nil
}

// PersonLaunch returns launch id when it is the person's.
func (c *Catalog) PersonLaunch(ctx context.Context, person, id int64) (api.Launch, error) {
	l, err := db.Or(ctx, c.pool).PersonLaunch(ctx, db.PersonLaunchParams{ID: id, PersonID: person})
	if err != nil {
		return api.Launch{}, db.NoRow(err, ErrNoLaunch)
	}
	return api.Launch{ID: l.ID, CourseID: l.CourseID, AU: int(l.AuIndex), Mode: l.Mode, State: l.State}, nil
}
