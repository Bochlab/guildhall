package catalog

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
)

var (
	ErrGalaxyChanged   = errors.New("This review expired or the package, server or affected designs changed. Review the release again.")
	ErrGalaxyInstall   = errors.New("Ludus did not confirm the global version. Refresh the inventory and check the Ludus connection before trying again.")
	ErrGalaxyAccess    = errors.New("Check your Admin session and review the package again.")
	ErrGalaxyInventory = errors.New("Could not check the server. Check Ludus access and refresh the inventory.")
)

type galaxyPlan struct {
	Request                api.GalaxyRequest
	Review                 api.GalaxyReview
	Server, Address, Trust string
	DesignIDs              []int64
	Dependency             int64
}

type pendingGalaxy struct {
	plan    galaxyPlan
	token   string
	expires time.Time
}

// ReviewGalaxy gives one Admin a single-use confirmation. Never retain registry bytes in the session.
func (c *Catalog) ReviewGalaxy(ctx context.Context, admin int64, r api.GalaxyRequest) (api.GalaxyReview, error) {
	plan, _, err := c.planGalaxy(ctx, r)
	if err != nil {
		return api.GalaxyReview{}, err
	}
	out := plan.Review
	if out.Blocked == "" {
		out.Approval = rand.Text()
		c.reviews.Store(admin, &pendingGalaxy{plan, out.Approval, c.Now().Add(15 * time.Minute)})
	}
	return out, nil
}

func (c *Catalog) planGalaxy(ctx context.Context, r api.GalaxyRequest) (galaxyPlan, []byte, error) {
	r.Approval = ""
	p, err := c.inspect(ctx, r)
	if err != nil {
		return galaxyPlan{}, nil, err
	}
	plan := galaxyPlan{Request: r, Review: p.review, Address: c.ludus.URL()}
	global, personal, err := c.ludus.Ansible(ctx)
	if err != nil {
		return plan, nil, ErrGalaxyInventory
	}
	q := db.New(c.pool)
	plan.Server, err = q.LudusServer(ctx)
	if err != nil || plan.Server == "" {
		return plan, nil, ErrGalaxyInventory
	}
	plan.Trust, _, _ = c.ludus.Certificate()
	g, err := c.load(ctx)
	if err != nil {
		return plan, nil, err
	}
	for _, d := range g.deps {
		if d.Name != r.Name || d.Kind != r.Kind {
			continue
		}
		for _, b := range g.blueprints {
			if (b.Status == "approved" || b.Status == "candidate") && slices.Contains(g.links[b.ID], d.ID) {
				plan.Review.Designs = append(plan.Review.Designs, b.Name+" v"+b.Version)
				plan.DesignIDs = append(plan.DesignIDs, b.ID)
			}
		}
		if d.Origin != "galaxy" || d.Version != r.Version || d.InstalledAt.Valid || d.LentOver.Valid || d.InstalledUnsure || g.historical(d) || d.Status != "candidate" {
			plan.Review.Blocked = "Guildhall already tracks this name. Open All dependency versions to review its history and any replacement."
		}
		plan.Dependency = d.ID
	}
	for _, x := range personal {
		if x.Name == r.Name && x.Kind == r.Kind {
			plan.Review.Blocked = "A personal copy already takes precedence for the service account. Check its version in the inventory."
		}
	}
	for _, x := range global {
		if x.Name == r.Name && x.Kind == r.Kind {
			v := receipt(x.Version)
			if v == "" {
				v = "unknown"
			}
			plan.Review.Blocked = "Ludus already has a global copy (version " + v + "). Adding a package never replaces it."
		}
	}
	return plan, p.role, nil
}

// InstallGalaxy holds the same claim as Forge publication, test runs and repairs. Re-read
// the registry and the server under the claim. An observed name alone never grants approval.
func (c *Catalog) InstallGalaxy(ctx context.Context, admin int64, r api.GalaxyRequest, approve func(string) bool) (string, error) {
	if r.Approval == "" {
		return "", ErrGalaxyInput
	}
	value, ok := c.reviews.Load(admin)
	if !ok {
		return "", ErrGalaxyChanged
	}
	pending := value.(*pendingGalaxy)
	if r.Approval != pending.token || !c.reviews.CompareAndDelete(admin, pending) || !c.Now().Before(pending.expires) {
		return "", ErrGalaxyChanged
	}
	r.Approval = ""
	if r != pending.plan.Request {
		return "", ErrGalaxyChanged
	}
	claim, err := c.pool.Claim(ctx, DependencyClaim(r.Kind, r.Name))
	if err != nil {
		return "", err
	}
	defer claim.Release()
	plan, role, err := c.planGalaxy(ctx, r)
	if err != nil {
		return "", err
	}
	if !reflect.DeepEqual(plan, pending.plan) || plan.Review.Blocked != "" || !c.Now().Before(pending.expires) {
		return "", ErrGalaxyChanged
	}
	q := db.New(c.pool)
	busy, err := q.NameInUse(ctx, db.NameInUseParams{Kind: r.Kind, Name: r.Name})
	if err != nil {
		return "", err
	}
	if busy {
		return "", ErrGalaxyChanged
	}
	if !approve(plan.Review.Digest) {
		return "", ErrGalaxyAccess
	}
	if err := c.ludus.AddGalaxy(ctx, r.Kind, r.Name, r.Version, role); err != nil {
		return "", ErrGalaxyInstall
	}
	items, err := c.ludus.Global(ctx)
	if err != nil {
		return "", ErrGalaxyInstall
	}
	matches := 0
	for _, item := range items {
		if item.Kind == r.Kind && item.Name == r.Name {
			if item.Version != r.Version {
				return "", ErrGalaxyInstall
			}
			matches++
		}
	}
	if matches != 1 {
		return "", ErrGalaxyInstall
	}
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		id := plan.Dependency
		if id == 0 {
			id, err = q.AddDependency(ctx, db.AddDependencyParams{Kind: r.Kind, Name: r.Name, Version: r.Version, Origin: "galaxy"})
			if err != nil {
				return err
			}
		}
		// Keep the immutable content pin with the dependency. A subsequent repair must
		// verify it too, including restores after a temporary Test run.
		if err := q.SaveArchive(ctx, db.SaveArchiveParams{DependencyID: id, Archive: []byte(plan.Review.Digest)}); err != nil {
			return err
		}
		return q.InstallDependency(ctx, id)
	})
	if err != nil {
		return "", ErrGalaxyInstall
	}
	return r.Version, nil
}

// Older Forge dependencies have no archive. Preserve their original install path.
func (c *Catalog) putPinned(ctx context.Context, d db.Dependency) (bool, error) {
	sum, err := db.New(c.pool).GetArchive(ctx, d.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	pkg, err := c.inspect(ctx, api.GalaxyRequest{Kind: d.Kind, Name: d.Name, Version: d.Version})
	if err != nil || pkg.review.Blocked != "" || pkg.review.Digest != string(sum) {
		return true, &InstallBlockedError{[]string{fmt.Sprintf("Verify %s on Ansible Galaxy. Guildhall could not confirm the reviewed files and dependencies.", d.Name)}}
	}
	if d.Kind == "role" {
		return true, c.ludus.UploadRole(ctx, d.Name, pkg.role)
	}
	return true, c.ludus.InstallCollection(ctx, d.Name, d.Version)
}

// GalaxyPins supplies the Admin editing a VM with only verified shared pins.
// The design still needs its own release review and host-code check.
func (c *Catalog) GalaxyPins(ctx context.Context) ([]db.LibraryPinsRow, error) {
	pins, err := db.New(c.pool).LibraryPins(ctx)
	if err != nil || len(pins) == 0 {
		return []db.LibraryPinsRow{}, err
	}
	items, err := c.ludus.Global(ctx)
	if err != nil {
		return nil, ErrGalaxyInventory
	}
	return slices.DeleteFunc(pins, func(pin db.LibraryPinsRow) bool {
		return !slices.ContainsFunc(items, func(i ludus.Installed) bool {
			return i.Kind == pin.Kind && i.Name == pin.Name && i.Version == pin.Version
		})
	}), nil
}
