// Package catalog owns the Forge (projects, revisions, releases and their review), what it publishes (Blueprints,
// Courses, Dependencies), and what people do with it (Assignments, launches, records).
package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/hosting"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/source"
)

type Catalog struct {
	// GalaxyGet reads public registry metadata and release archives. Tests supply an offline registry.
	GalaxyGet       func(context.Context, string) ([]byte, error)
	reviews         sync.Map // most recent standalone Galaxy review per Admin
	templateReviews sync.Map // one expiring file review per Admin, without file contents

	pool  *db.DB
	ludus *ludus.Client
	// secret seals the credentials of linked repositories, and Git reads one.
	secret []byte
	Git    func(context.Context, source.Remote) (source.Commit, source.Files, error)
	Now    func() time.Time // Guildhall's clock, which tests move on
	// playables holds each version's package as the engine plays it (playable), and packages the ZIPs last served.
	playables sync.Map
	packages  lru[int64, sharedZip]
	skips     sync.Mutex              // held while an entryReader reads up to its place
	files     lru[fileOf, sharedFile] // those last read, for whoever reads them at the same time
	// delivery is the publisher site (UseDelivery): a publisher's AU launches only while it is ready.
	delivery   *hosting.Hosting
	handoffTTL time.Duration // how long a handoff may be redeemed (UseDelivery)
	// outlines holds each version's publisher AUs as read from its frozen package (publisherAUs), by Course ID.
	outlines sync.Map
	// names holds what staff read each version's AUs by (auNames), by Course ID.
	names sync.Map
	// checks holds what Check found in the newest revision of each project (checked), by project ID.
	checks sync.Map
	// readyMade is the content that comes with this program (UseReadyMade).
	readyMade []readyMade
}

// New returns the Catalog of pool. secret is Guildhall's key for what it keeps encrypted.
func New(pool *db.DB, lc *ludus.Client, secret []byte) *Catalog {
	c := &Catalog{pool: pool, ludus: lc, secret: secret, Git: source.Git, GalaxyGet: galaxyGet, Now: time.Now}
	c.packages.most, c.files.most = keptPackages, keptFiles
	if err := c.UseReadyMade(starter()); err != nil {
		panic(err) // it is part of the program
	}
	return c
}

// Pool is the database the catalog works on.
func (c *Catalog) Pool() *db.DB { return c.pool }

// Blueprints lists every Blueprint version with its Dependencies, what
// blocks or warns about approving it.
func (c *Catalog) Blueprints(ctx context.Context) ([]api.Blueprint, error) {
	g, err := c.load(ctx)
	if err != nil {
		return nil, err
	}
	deps := map[int64]api.Dependency{}
	for _, d := range g.deps {
		deps[d.ID] = g.dependency(d)
	}
	private, err := db.Or(ctx, c.pool).ListPrivateBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	times, err := db.Or(ctx, c.pool).ListLaunchTimes(ctx)
	if err != nil {
		return nil, err
	}
	usual := map[string]int{}
	for _, t := range times {
		usual[t.Slug] = int(t.LaunchUsual)
	}
	out := make([]api.Blueprint, 0, len(g.blueprints))
	for _, r := range g.blueprints {
		b := api.Blueprint{
			ID: r.ID, Slug: r.Slug, Name: r.Name, Description: r.Description, Version: r.Version, Tags: r.Tags,
			Status: r.Status, WasLive: r.ApprovedAt.Valid, Rank: r.Rank.String, TestDeploy: g.testDeploy(r.ID), RangeConfig: r.RangeConfig,
			Dependencies: []api.Dependency{}, Banner: r.Banner != nil, Public: !slices.Contains(private, r.Slug), UsualSeconds: usual[r.Slug],
		}
		for _, id := range g.links[r.ID] {
			b.Dependencies = append(b.Dependencies, deps[id])
		}
		b.SubmittedBy, b.SubmittedAt = r.SubmittedBy, r.CreatedAt.Time
		if r.Workstation != nil {
			b.Workstation = &api.Workstation{}
			if err := json.Unmarshal(r.Workstation, b.Workstation); err != nil {
				return nil, err
			}
		}
		if err := describe(&b); err != nil {
			return nil, fmt.Errorf("Range design %s: %w", r.Slug, err)
		}
		if err := g.review(&b); err != nil {
			return nil, fmt.Errorf("Range design %s: %w", r.Slug, err)
		}
		out = append(out, b)
	}
	return out, nil
}

// testDeploy is the test run of a version that an approval counts, none when it never had one.
func (g graph) testDeploy(id int64) api.TestDeploy {
	t, ok := g.tests[id]
	if !ok {
		return api.TestDeploy{State: "none"}
	}
	return api.TestDeploy{State: cmp.Or(map[string]string{"launching": "running"}[t.State], t.State), At: &t.CreatedAt.Time, Error: t.Problem}
}

// baseline reports whether a version approved at at, now with status, is a better baseline than one with status other
// approved at otherAt: an active Approved version first, then the one approved last.
func baseline(status string, at db.Time, other string, otherAt db.Time) bool {
	if (status == "approved") != (other == "approved") {
		return status == "approved"
	}
	return at.Time.After(otherAt.Time)
}

// Banner returns a Blueprint version's own banner.png and its status; ErrNoBlueprint when it has none.
func (c *Catalog) Banner(ctx context.Context, id int64) ([]byte, string, error) {
	row, err := db.Or(ctx, c.pool).GetBlueprintBanner(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && row.Banner == nil) {
		return nil, "", ErrNoBlueprint
	}
	return row.Banner, row.Status, err
}
