package ranges

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// Ranges made outside Guildhall: those a person's Ludus user holds, made with their own key, and those no
// Ludus user holds, which a staff key can create and cannot remove. Each sweep reads
// them from Ludus into Guildhall's records, so pages and limits never wait on Ludus. Ranges of Ludus users
// that are no person's are never recorded, so never touched.

// RoleError refuses a launch while the person's own Ludus user holds a role the Blueprint uses.
type RoleError string

func (e RoleError) Error() string { return string(e) }

// NotInstalledError refuses a launch of an Approved Blueprint whose Dependencies an Admin approved but has not
// installed on the Ludus server yet.
type NotInstalledError string

func (e NotInstalledError) Error() string { return string(e) }

// checkInstalled refuses a launch, a Candidate's test deploy too, while any of the Blueprint's Dependencies is approved
// and not installed, or is a role or collection Guildhall installed that Ludus confirms it no longer holds: either would
// run another copy of that name, or none. A Candidate's Dependency not approved yet goes on, as its review names what
// the test deploy could not have used. Another version on the server is a warning, not a refusal, and a
// failed look-up refuses nothing.
func (r *Ranges) checkInstalled(ctx context.Context, q *db.Queries, b db.Blueprint) error {
	if err := r.checkPresent(ctx, q, b); err != nil {
		return err
	}
	rows, err := q.BlueprintNotInstalled(ctx, b.ID)
	if err != nil || len(rows) == 0 {
		return err
	}
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Kind + " " + r.Name
	}
	return NotInstalledError(fmt.Sprintf("%s cannot launch yet: what it needs is approved but not installed on the Ludus server: %s. "+
		"Ask an Admin to install them from the Admin page Roles and templates, then launch again; where the page offers no install for one, "+
		"publish a release with a changed version of it.", b.Name, strings.Join(names, ", ")))
}

// checkPresent refuses b while Ludus confirms it no longer holds a role or collection b uses that Guildhall installed.
func (r *Ranges) checkPresent(ctx context.Context, q *db.Queries, b db.Blueprint) error {
	shared, err := q.BlueprintInstalledContent(ctx, b.ID)
	if err != nil || len(shared) == 0 {
		return err
	}
	items, err := r.ludus.Global(ctx)
	if err != nil {
		return nil // not an absence: the deploy then says what Ludus answers
	}
	var gone []string
	for _, s := range shared {
		if !slices.ContainsFunc(items, func(x ludus.Installed) bool { return x.Kind == s.Kind && x.Name == s.Name }) {
			gone = append(gone, s.Kind+" "+s.Name)
		}
	}
	if len(gone) == 0 {
		return nil
	}
	return NotInstalledError(fmt.Sprintf("%s cannot launch: the Ludus server no longer holds its %s, though Guildhall installed it. "+
		"Ask an Admin to install it again from the Admin page Roles and templates, then launch again.", b.Name, strings.Join(gone, ", ")))
}

// recordDrift records with the test deploy row the pinned galaxy roles and collections of b that Ludus holds at another
// version as it is sent to deploy, or whose version it could not establish ("?"): it proves only the version it runs,
// so those stay unverified.
func (r *Ranges) recordDrift(ctx context.Context, q *db.Queries, row db.Range, b db.Blueprint) error {
	pins, err := q.BlueprintGalaxyPins(ctx, b.ID)
	if err != nil || len(pins) == 0 {
		return err
	}
	items, err := r.ludus.Global(ctx) // on an error items is empty, so every pin's version is unknown
	if err != nil {
		r.log.Warn("could not read which versions Ludus holds for a test deploy; its pins stay unverified", "range", row.ID, "err", err)
	}
	drift := []string{}
	for _, p := range pins {
		i := slices.IndexFunc(items, func(x ludus.Installed) bool { return x.Kind == p.Kind && x.Name == p.Name })
		switch {
		case i < 0 || items[i].Version == "":
			drift = append(drift, p.Kind+" "+p.Name+" ?")
		case items[i].Version != p.Version:
			drift = append(drift, p.Kind+" "+p.Name+" "+items[i].Version)
		}
	}
	return q.SetTestDrift(ctx, db.SetTestDriftParams{RangeID: row.ID, Drift: drift})
}

// ludusRoles are the roles Ludus installs into every user's own scope (ludus-server/ansible/requirements.yml
// at 2.3.11). Every user has them, so they are no one's own copy.
var ludusRoles = []string{"lae.proxmox", "geerlingguy.packer", "ansible-thoteam.nexus3-oss"}

// checkOwnRoles refuses Blueprint blueprintID for p while p's own Ludus user holds a role or collection of the same
// name as one it uses, a role named like one of a collection it uses, or Guildhall's grader role when grader says the launch adds it: Ludus runs a user's own roles
// and collections before the global ones, so the approved copy would not run, and a test deploy would prove another
// version.
func (r *Ranges) checkOwnRoles(ctx context.Context, p db.Person, blueprintID int64, grader bool) error {
	if !p.LudusUserID.Valid {
		return nil
	}
	q := db.New(r.pool)
	roles, err := q.BlueprintRoles(ctx, blueprintID)
	if err != nil {
		return err
	}
	if grader {
		roles = append(roles, catalog.GraderRole)
	}
	colls, err := q.BlueprintCollections(ctx, blueprintID)
	if err != nil || len(roles)+len(colls) == 0 {
		return err
	}
	ownRoles, ownColls, err := r.ludus.OwnContent(ctx, p.LudusUserID.String)
	if err != nil {
		return &readError{"cannot read the person's own roles and collections from Ludus", err}
	}
	uses := func(n string) bool { // a role of a collection goes by its full name, namespace.collection.role
		return slices.Contains(roles, n) || slices.ContainsFunc(colls, func(c string) bool { return strings.HasPrefix(n, c+".") })
	}
	ownRoles = slices.DeleteFunc(ownRoles, func(n string) bool { return !uses(n) || slices.Contains(ludusRoles, n) })
	if len(ownRoles) > 0 {
		return RoleError(fmt.Sprintf("Your own Ludus user holds the role %s, which this launch uses, and Ludus would run your copy instead of the approved one. "+
			"Remove it from your Ludus user, then launch again.", strings.Join(ownRoles, ", ")))
	}
	// Ludus 2.3.11 searches a user's own collections before the global ones too (ansible.go, collections path).
	ownColls = slices.DeleteFunc(ownColls, func(n string) bool { return !slices.Contains(colls, n) })
	if len(ownColls) > 0 {
		return RoleError(fmt.Sprintf("Your own Ludus user holds the collection %s, which this Range design uses, and Ludus would run your copy instead of the approved one. "+
			"Remove it from your Ludus user, then launch again.", strings.Join(ownColls, ", ")))
	}
	return nil
}

// syncOutside records the Ranges made outside Guildhall as Ludus has them now, while an Admin has tracking on.
// Off, it asks Ludus nothing; turning it off emptied the record (SetSettings), so capacity counts only Guildhall's own. What it read is
// written only if tracking is still on by then, so a sweep under way when an Admin turns
// it off never lists them again.
func (r *Ranges) syncOutside(ctx context.Context) error {
	q := db.New(r.pool)
	s, err := q.GetSettings(ctx)
	if err != nil {
		return err
	}
	if !s.TrackOutsideRanges {
		return nil // SetSettings forgot them
	}
	all, err := r.ludus.AllRanges(ctx)
	if err != nil {
		return err
	}
	people, err := q.ListPeople(ctx)
	if err != nil {
		return err
	}
	users, err := r.ludus.Users(ctx)
	if err != nil {
		return err
	}
	persons := map[string]bool{} // Ludus users Guildhall made; a linked one's Ranges are its own, never shown
	for _, p := range people {
		if p.LudusUserID.Valid && !p.LudusUserLinked {
			persons[p.LudusUserID.String] = true
		}
	}
	ours, err := q.LudusRangeIDs(ctx) // read after Ludus, so a Range Guildhall just created is in it
	if err != nil {
		return err
	}
	var seen []db.UpsertOutsideRangeParams
	for _, x := range all {
		if slices.Contains(ours, x.RangeID) {
			continue
		}
		// Ludus gives each user a default Range named after it. It is never asked about: one of a Ludus user that
		// is no person's is never shown, and an untouched one is no one's work.
		if slices.ContainsFunc(users, func(u ludus.User) bool { return u.UserID == x.RangeID }) &&
			(!persons[x.RangeID] || x.RangeState == "NEVER DEPLOYED") {
			continue
		}
		owner, ok, err := r.outsideOwner(ctx, x.RangeID, persons)
		if err != nil {
			return err
		}
		if ok {
			seen = append(seen, db.UpsertOutsideRangeParams{LudusRangeID: x.RangeID, LudusUserID: owner,
				Number: int32(x.RangeNumber), State: x.RangeState, RamGb: vmRAM(x.VMs)})
		}
	}
	return r.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		on, err := q.TrackingOutside(ctx)
		if err != nil {
			return err
		}
		ids := []string{}
		for _, x := range seen {
			if !on {
				break
			}
			if err := q.UpsertOutsideRange(ctx, x); err != nil {
				return err
			}
			ids = append(ids, x.LudusRangeID)
		}
		if on && r.cfg.OutsidePublishing != nil {
			r.cfg.OutsidePublishing()
		}
		return q.PruneOutsideRanges(ctx, db.In(ids))
	})
}

// vmRAM is the RAM of a Range's VMs, the router's too, as Ludus lists them: never its config, which may be edited and
// not deployed, and reading which would count as activity in Ludus and keep an idle Range from being powered off.
// Ludus rounds each VM's RAM down to whole GB, so a VM listed with 0 counts as 1.
func vmRAM(vms []ludus.VM) float64 {
	gb := 0
	for _, v := range vms {
		gb += max(v.RAM, 1)
	}
	return float64(gb)
}

// outsideOwner returns the Ludus user of persons that alone holds the Range directly, or "" when no Ludus
// user has access at all. ok is false for a Range Guildhall does not show, such as one another user made
// and assigned to a person, or one Ludus no longer has.
func (r *Ranges) outsideOwner(ctx context.Context, rangeID string, persons map[string]bool) (owner string, ok bool, err error) {
	users, err := r.ludus.RangeUsers(ctx, rangeID)
	var se *ludus.StatusError
	if errors.As(err, &se) && se.Status == http.StatusNotFound {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	if len(users) == 0 {
		return "", true, nil
	}
	for _, u := range users {
		if u.AccessType == "Direct" && (owner == "" || owner == u.UserID) {
			owner = u.UserID
		} else if u.AccessType == "Direct" {
			return "", false, nil // held by two users
		}
	}
	return owner, persons[owner], nil
}

// maySee reports whether p may see the Range made outside Guildhall: p's own, or any for an Admin.
func maySee(p db.Person, owner sql.NullInt64) bool {
	return (owner.Valid && owner.Int64 == p.ID) || p.IsAdmin
}

// ListOutside returns the Ranges made outside Guildhall that p may see (maySee), read-only.
func (r *Ranges) ListOutside(ctx context.Context, p db.Person) ([]api.OutsideRange, error) {
	rows, err := db.New(r.pool).ListOutsideRanges(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.OutsideRange{}
	for _, x := range rows {
		if maySee(p, x.PersonID) {
			out = append(out, api.OutsideRange{RangeID: x.LudusRangeID, Number: int(x.Number), State: outsideState(x.State), Owner: x.OwnerEmail})
		}
	}
	return out, nil
}

// outsideState names a Ludus Range state in the words the Ranges page uses for Guildhall's own.
func outsideState(state string) string {
	switch state {
	case "SUCCESS":
		return "deployed"
	case "ERROR", "ABORTED":
		return "failed"
	case "NEVER DEPLOYED":
		return "not deployed"
	}
	return strings.ToLower(state) // DEPLOYING, DESTROYING
}
