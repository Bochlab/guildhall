package ranges

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

// graderCollection is the collection the grader's Windows tasks use. Ludus installs it into every user's own scope
// and runs that copy before the global one.
const graderCollection = "ansible.windows"

// stockCollections is the version of graderCollection each Ludus version installs into every user's own scope
// (ludus-server/ansible/requirements.yml at 2.3.11).
var stockCollections = map[string]string{"2.3.11": "2.7.0"}

// The states of a receipt (api.Receipt).
const (
	receiptStock   = "stock"
	receiptChanged = "changed"
	receiptMissing = "missing"
	receiptUnknown = "unknown"
)

// ReceiptError refuses a launch whose Windows grader would run a person's own ansible.windows Guildhall cannot accept:
// another version than Ludus installs, or, for an Exam, one it could not verify.
type ReceiptError string

func (e ReceiptError) Error() string { return string(e) }

// readReceipt asks Ludus what it holds of the person's own graderCollection and keeps the answer. A failed look-up
// keeps the last receipt and returns a readError, which the launch retries, never a refusal.
func (r *Ranges) readReceipt(ctx context.Context, q *db.Queries, p db.Person) (api.Receipt, error) {
	began := r.cfg.Now() // a read that finishes after a later one never replaces it
	version, listed, err := r.ludus.OwnCollection(ctx, p.LudusUserID.String, graderCollection)
	if err != nil {
		return api.Receipt{}, &readError{"cannot read the person's own " + graderCollection + " from Ludus", err}
	}
	lv, err := r.ludus.Version(ctx)
	if err != nil {
		return api.Receipt{}, &readError{"cannot read the Ludus version", err}
	}
	lv, _, _ = strings.Cut(lv, "+")
	rc := api.Receipt{Version: version, Expected: stockCollections[lv], CheckedAt: began}
	switch {
	case !listed:
		rc.State = receiptMissing
	case version == "" || rc.Expected == "":
		rc.State = receiptUnknown
	case version == rc.Expected:
		rc.State = receiptStock
	default:
		rc.State = receiptChanged
	}
	n, err := q.KeepReceipt(ctx, db.KeepReceiptParams{PersonID: p.ID, Name: graderCollection, LudusUserID: p.LudusUserID.String,
		State: rc.State, Version: rc.Version, Expected: rc.Expected, CheckedAt: db.At(rc.CheckedAt)})
	if err != nil {
		return rc, err
	}
	if n == 0 {
		// A newer look came first, or the person no longer holds this Ludus user: this answer is not the one that
		// counts, so it decides nothing. A launch looks again.
		return rc, &readError{"cannot use this look at the person's own " + graderCollection, errSuperseded}
	}
	r.audit("ludus.collection_receipt", "user_id", p.LudusUserID.String, "person", p.Email, "collection", graderCollection,
		"state", rc.State, "version", rc.Version, "expected", rc.Expected)
	return rc, nil
}

// UnitError refuses a Range Unit launch whose Blueprint cannot run the unit's Checks.
type UnitError string

func (e UnitError) Error() string { return string(e) }

// errSuperseded is a receipt read the database did not keep: a newer one, or a change of Ludus user, came first.
var errSuperseded = errors.New("a newer look, or a change of Ludus user, came first")

// checkGrader refuses a launch whose grading could not be believed. An Exam is taken only on a Ludus user nobody holds a
// key of but Guildhall: a key reads the Range's config with its seeded flags, and changes what the grader runs. So a
// linked Ludus user, or one whose key was asked for, launches none. Where the grader runs on a Windows VM of config
// (checkVMs are the VMs its Checks name), it also reads the person's receipt and refuses while their own ansible.windows
// is at another version than Ludus installs, and for an Exam one it could not verify. Otherwise an unverified receipt
// only shows on the People page.
func (r *Ranges) checkGrader(ctx context.Context, q *db.Queries, p db.Person, config string, checkVMs []string, exam bool) error {
	if !p.LudusUserID.Valid {
		return nil
	}
	if exam {
		// Before the receipt: a key shown while Ludus answers is caught by the check when the launch leaves the queue.
		switch shown, err := q.KeyShown(ctx, p.ID); {
		case err != nil:
			return err
		case shown:
			return ReceiptError("An Exam is taken on a Ludus user only Guildhall has a key to, and a key to yours was asked for on Profile (even if none appeared, Guildhall counts it as shown). " +
				"Ask staff to give you an account Guildhall makes for the Exam.")
		case p.LudusUserLinked:
			return ReceiptError("An Exam is taken on a Ludus user only Guildhall has a key to, and yours is linked, so it has a key of its own. " +
				"Ask staff to give you an account Guildhall made for the Exam.")
		}
	}
	if windows, err := windowsGrader(config, checkVMs); err != nil || !windows {
		return err
	}
	rc, err := r.readReceipt(ctx, q, p)
	if err != nil {
		return err
	}
	switch {
	case rc.State == receiptChanged:
		return ReceiptError(fmt.Sprintf("Your own Ludus user holds %s %s, and Guildhall's grader on Windows runs the %s that Ludus installs (%s). "+
			"Guildhall never replaces it: ask an Admin to put Ludus's copy back on your Ludus user, then launch again.", graderCollection, rc.Version, graderCollection, rc.Expected))
	case exam && rc.State != receiptStock:
		return ReceiptError(fmt.Sprintf("This Exam grades a Windows VM, and Guildhall could not verify the %s on your Ludus user (%s). "+
			"Ask staff to check it on the People page.", graderCollection, rc.State))
	}
	return nil
}

// ExamRangeError refuses an Exam's Submit on a Range Guildhall cannot take for it. Whatever the reason, the Trainee is
// told only to keep the Range and ask staff: whether a new Range would launch depends on things the Submit cannot
// see (the person's own copy now, the account, the Blueprint), which staff check first. Reason is for
// staff, in the audit line.
type ExamRangeError struct{ Reason string }

// RangeMismatchError refuses an ordinary Submit on a Range that does not fit the version it would be graded on: it
// was launched from another Blueprint or with other Check bindings than the version's (an Approval changed them).
type RangeMismatchError struct{ Reason string }

func (e RangeMismatchError) Error() string {
	return "This Range was launched for another version of the Range Unit, so it cannot be graded for this one. No Submit was used: destroy the Range and launch the Range Unit again."
}

func (e ExamRangeError) Error() string {
	return "Guildhall cannot take this Range for the Exam. No Submit was used and your Range is kept, so do not destroy it: " +
		"ask staff, who check what a new Range needs and tell you whether to launch again."
}

// provisioned refuses a Submit on a Range that does not fit the version it is graded on: launched from another
// Blueprint (the Approved one the Range Unit launches now), with other Check
// bindings, or with a VM whose OS differs under the same name, or a target that cannot run the Checks. An Exam's
// (exam) gets ExamRangeError, an ordinary one RangeMismatchError. An Exam's also needs a still controlled account, and
// where either side grades on Windows a Range launched under the Exam's checks (rg.Exam). Each
// config is judged as it runs: the held Range with its Workstation, a new one with the default. No Submit is used.
func provisioned(ctx context.Context, q *db.Queries, personID int64, rg db.Range, bp db.Blueprint, courseID int64, unitKey string, exam bool) error {
	refuse := func(why string) error {
		if exam {
			return ExamRangeError{why}
		}
		return RangeMismatchError{why}
	}
	checks, err := q.ListRangeChecks(ctx, rg.ID)
	if err != nil {
		return err
	}
	co, err := q.GetCourse(ctx, courseID)
	if err != nil {
		return err
	}
	unit, err := catalog.FindUnit(co.Units, unitKey)
	if err != nil {
		return err
	}
	// What a new Range of the unit would launch: the design release this Course release holds.
	want, err := q.CourseDesign(ctx, db.CourseDesignParams{CourseID: courseID, Slug: unit.Blueprint})
	if err != nil {
		return db.NoRow(err, refuse("the Course holds no Range design for the Range Unit"))
	}
	heldConfig, err := rangeConfig(bp, rg.Workstation)
	if err != nil {
		return err
	}
	newConfig, err := rangeConfig(want, "")
	if err != nil {
		return err
	}
	if err := catalog.ChecksFit(unit.Checks, newConfig); err != nil {
		return refuse("the Range design the unit launches now cannot run its Checks: " + err.Error())
	}
	had, err := vmsByName(heldConfig)
	if err != nil {
		return err
	}
	now, err := vmsByName(newConfig)
	if err != nil {
		return err
	}
	if name := unit.RequireDomain; name != "" {
		a, b := had[name], now[name]
		if !a.Windows || !b.Windows || a.DomainRole != "member" || b.DomainRole != "member" ||
			a.Domain == "" || !strings.EqualFold(a.Domain, b.Domain) {
			return refuse("the Windows member or its domain differs from the Range design this unit requires")
		}
	}
	// The VMs the Range was launched with Checks on, and those the sitting's version grades: each must be bound the
	// same way, on a VM of the same OS.
	bound := map[string]db.RangeCheck{}
	var vms []string
	for _, k := range checks {
		bound[k.CheckKey] = k
		vms = append(vms, k.Vm)
	}
	fits := want.Slug == bp.Slug
	for _, k := range unit.Checks {
		if k.VM == "" {
			continue
		}
		vms = append(vms, k.VM)
		b, ok := bound[k.Key]
		fits = fits && ok && b.Vm == k.VM && b.Path == k.Path && b.Source == k.Source
	}
	windows := false
	for _, vm := range vms {
		w1, in1 := had[vm]
		w2, in2 := now[vm]
		fits = fits && in1 == in2 && w1.Windows == w2.Windows
		windows = windows || w1.Windows || w2.Windows
	}
	if !fits {
		return refuse("the Range was launched from another Range design, with other Checks, or with a VM of another OS than the version graded")
	}
	if !exam {
		return nil
	}
	p, err := q.GetPerson(ctx, personID)
	if err != nil {
		return err
	}
	shown, err := q.KeyShown(ctx, personID)
	if err != nil {
		return err
	}
	switch {
	case p.LudusUserLinked:
		return ExamRangeError{"the account's Ludus user is linked"}
	case shown:
		return ExamRangeError{"a key to the account's Ludus user was asked for"}
	case windows && !rg.Exam:
		return ExamRangeError{"the Range was not launched under the Exam's checks (before the Course was an Exam, or before the upgrade)"}
	}
	return nil
}

// vmsByName indexes the VMs in a held or proposed Range design.
func vmsByName(config string) (map[string]api.VM, error) {
	vms, _, err := catalog.Network(config, nil)
	out := map[string]api.VM{}
	for _, vm := range vms {
		out[vm.Name] = vm
	}
	return out, err
}

// windowsGrader reports whether a Check of checkVMs runs the grader on a Windows VM of config.
func windowsGrader(config string, checkVMs []string) (bool, error) {
	if len(checkVMs) == 0 {
		return false, nil
	}
	vms, _, err := catalog.Network(config, nil)
	return slices.ContainsFunc(vms, func(vm api.VM) bool { return vm.Windows && slices.Contains(checkVMs, vm.Name) }), err
}

// Receipts returns each person's receipt of graderCollection on the Ludus user they hold now, by person ID.
func (r *Ranges) Receipts(ctx context.Context) (map[int64]api.Receipt, error) {
	rows, err := db.New(r.pool).ListReceipts(ctx)
	out := map[int64]api.Receipt{}
	for _, x := range rows {
		if x.Name == graderCollection {
			out[x.PersonID] = api.Receipt{State: x.State, Version: x.Version, Expected: x.Expected, CheckedAt: x.CheckedAt.Time}
		}
	}
	return out, err
}
