package catalog

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// RangeSubmit is a Submit of a Range Unit as the launch of its AU binds it: the launch, the person, the
// Course version and slug, the unit's key, the sitting (an Exam's Assignment, 0 for ordinary learning), the Submits
// the unit allows in an Exam, and the browser's ID of the action.
type RangeSubmit struct {
	Launch        int64
	Person        int64
	Version       int64
	Slug          string
	Unit          string
	Sitting       int64
	Submits       int
	Action        string // a UUID
	RequireDomain string // member VM, from this release only
}

// errSubmitElsewhere is a Submit whose page shows another unit or version than its launch's.
var errSubmitElsewhere = &AUError{http.StatusConflict, "This Submit is for another unit or version than the activity it was made in. Open the Range Unit again."}

// SubmitAU is a Submit on launch id of a Range Unit's AU, for the unit and version the page shows. A new action needs
// the launch to be the person's, started, open, in Normal mode, of that unit and version, still theirs to take in its
// sitting, and its AU a Range Unit; an action the launch took already needs only the launch to be the person's, and
// gets its Attempt back. submit records the Attempt: in its transaction it calls check, which checks all of this again, so whatever
// changed while it waited (the login, the grants, the window, the Approved version, a relaunch, a Close) counts.
func (c *Catalog) SubmitAU(ctx context.Context, who func(context.Context) (Viewer, error), id int64, action, unit string, version, sitting int64,
	submit func(ctx context.Context, s RangeSubmit, check func(context.Context) error) error) (err error) {
	// A Submit refused for lost access was rolled back whole, so what was open ends now, as with any other action.
	defer func() {
		if err == errAUReopen {
			if _, e := c.onAU(ctx, who, id, true, func(context.Context, *auRun) error { return nil }); e != nil && e != errAUReopen {
				err = e
			}
		}
	}()
	act := strings.ToLower(action)
	if !cmi5.IsUUID(act) {
		return &AUError{http.StatusBadRequest, "A Submit names its action with a UUID."}
	}
	var rs RangeSubmit
	again := false
	_, err = c.onAU(ctx, who, id, false, func(ctx context.Context, r *auRun) error {
		_, err := r.q.LaunchAttemptByAction(ctx, db.LaunchAttemptByActionParams{LaunchID: sql.NullInt64{Int64: id, Valid: true}, Action: nText(act)})
		switch {
		case err == nil:
			again = true
		case !errors.Is(err, sql.ErrNoRows):
			return err
		default:
			if err := r.submittable(); err != nil {
				return err
			}
		}
		u, err := r.definition(ctx)
		if err != nil {
			return err
		}
		rs = RangeSubmit{Launch: id, Person: r.viewer.ID, Version: r.row.CourseID, Slug: r.row.Slug, Unit: u.Key, Sitting: r.row.Sitting,
			Submits: u.Submits, Action: act, RequireDomain: u.RequireDomain}
		return nil
	})
	if err != nil {
		return err
	}
	if again {
		return submit(ctx, rs, nil)
	}
	if unit != rs.Unit || version != rs.Version || sitting != rs.Sitting {
		return errSubmitElsewhere
	}
	// Run by the Submit in its transaction: every check made again.
	return submit(ctx, rs, func(txctx context.Context) error {
		q := db.New(db.TxOf(txctx))
		// The login, the grants, the live sitting and the window's day, as of now. An Exam's retired or replaced
		// version or Blueprint and its ended or signed sitting were refused before this with their own words.
		r, _, err := c.auHeld(txctx, q, who, id, rs.Person)
		if err != nil {
			return err
		}
		if err := r.submittable(); err != nil { // also when relaunched, closed or ended meanwhile
			return err
		}
		if r.row.CourseID != rs.Version || r.row.Sitting != rs.Sitting {
			return errAUReopen
		}
		if rs.Sitting == 0 {
			on, err := q.StartedOn(txctx, db.StartedOnParams{PersonID: rs.Person, Slug: rs.Slug})
			if errors.Is(err, sql.ErrNoRows) || (err == nil && on != rs.Version) { // moved to another release
				return errAUReopen
			} else if err != nil {
				return err
			}
		}
		return nil
	})
}

// submittable refuses a new Submit on a launch the person may no longer take, one not started and open, a Review, or
// one that is not a Range Unit's.
func (r *auRun) submittable() error {
	if !r.accessOK || r.open() != nil {
		return errAUReopen
	}
	switch {
	case r.s.Mode != cmi5.Normal:
		return errAUReview
	case r.st.Learner.Kind != KindRange:
		return &AUError{http.StatusConflict, "Only a Range Unit takes a Submit."}
	}
	return nil
}
