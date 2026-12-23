package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// What the Forge keeps has a limit, as an agent that saves in a loop would else fill the volume, and grading would stop
// with it. Every project and release has its size in its row, so the total is a sum over those few.

// room is what is left of the limit; without one there is no end to it.
type room struct {
	bytes   int64
	limitGB int32
}

func forgeLeft(ctx context.Context, q *db.Queries) (room, error) {
	s, err := q.GetSettings(ctx)
	if err != nil || !s.ForgeLimitOn {
		return room{bytes: math.MaxInt64}, err
	}
	used, err := q.ForgeUse(ctx)
	return room{int64(s.ForgeLimitGb)<<30 - used, s.ForgeLimitGb}, err
}

func (r room) full() error {
	return refused("the Forge is full: it may keep %d GB, and this would go past that. Clear old revisions of a project or delete one, or ask an Admin to raise the Forge limit in Settings", r.limitGB)
}

// Storage is what the Forge keeps. Limit is 0 while it has none, and Largest the folder of the project that takes most.
type Storage struct {
	Used, Limit  int64
	Largest      string
	LargestBytes int64
}

func (c *Catalog) Storage(ctx context.Context) (Storage, error) {
	q := db.Or(ctx, c.pool)
	s, err1 := q.GetSettings(ctx)
	used, err2 := q.ForgeUse(ctx)
	out := Storage{Used: used}
	if s.ForgeLimitOn {
		out.Limit = int64(s.ForgeLimitGb) << 30
	}
	p, err := q.LargestProject(ctx)
	if err == nil {
		out.Largest, out.LargestBytes = strings.TrimSuffix(root(p.Kind, p.Slug), "/"), p.Bytes
	}
	return out, errors.Join(err1, err2, db.NoRow(err, nil))
}

// clearedAtOnce is how many revisions go in one transaction: each may hold 5,000 files, and other writes wait.
const clearedAtOnce = 20

// ClearRevisions deletes the old revisions of project id, whose newest the caller names as base, and the files only they
// held. toClear says which stay.
func (c *Catalog) ClearRevisions(ctx context.Context, id int64, base int32) (out api.Cleared, err error) {
	var pr db.Project
	unmoved := func(q *db.Queries) (err error) {
		var last db.Revision
		if pr, last, err = projectOf(ctx, q, id); err == nil && last.Number != base {
			err = &MovedError{Revision: last.Number, By: last.Email}
		}
		return err
	}
	var old []int32
	err = c.pool.Snapshot(ctx, func(tx *db.Tx) (err error) {
		q := db.New(tx)
		if err = unmoved(q); err == nil {
			old, err = toClear(ctx, q, id, base)
		}
		return err
	})
	if err != nil || len(old) == 0 {
		return out, err
	}
	was := pr.Bytes
	for some := range slices.Chunk(old, clearedAtOnce) {
		if err = c.pool.Write(ctx, func(q *db.Queries) error {
			// A revision saved since may be an old one restored, whose makers then count again.
			if err := unmoved(q); err != nil {
				return err
			}
			return q.DropRevisions(ctx, db.DropRevisionsParams{ProjectID: id, Numbers: db.In(some)})
		}); err != nil {
			break
		}
		out.Revisions += len(some)
	}
	// Also after a failure: what went is gone, and its files take room no longer.
	return out, errors.Join(err, c.pool.Write(ctx, func(q *db.Queries) error {
		if err := q.DropLooseFiles(ctx, id); err != nil {
			return err
		}
		now, err := q.CountProject(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoProject
		}
		out.Bytes = max(0, was-now)
		return err
	}))
}

// toClear lists the revisions of project id, up to its newest, that nobody needs. These stay:
//
//   - the newest, and each one a release was made from;
//   - the first of each maker, and the first of theirs after each release, as whoever saved since the last published
//     release approves none (Contributors, CommitEmails), and any release may become that one;
//   - for each file of a revision that stays, one revision of each maker who had it: who saved a file that comes into a
//     later release, also by a Restore, is a maker of that release. For a file of a release it is also one up to that
//     release, for its own makers.
//
// So a release has the makers it has with every revision there is.
func toClear(ctx context.Context, q *db.Queries, id int64, newest int32) ([]int32, error) {
	saved, err := q.RevisionMakers(ctx, id)
	if err != nil {
		return nil, err
	}
	releases, err := q.ListReleases(ctx, id)
	if err != nil {
		return nil, err
	}
	rows, err := q.Holders(ctx, id)
	if err != nil {
		return nil, err
	}
	type by struct { // who saved it, and who had linked the repository it came from: both are makers
		person, linker     int64
		email, linkerEmail string
	}
	type held struct {
		by
		first, last int32
		kept        int32 // the oldest that stays and holds it; 0 is none yet
	}
	holders := map[string][]held{} // by the file's SHA-256
	for _, h := range rows {
		holders[h.Sha256] = append(holders[h.Sha256], held{by: by{h.Person, h.LinkedBy, h.Email, h.LinkedEmail}, first: h.First, last: h.Last})
	}
	released := map[int32]bool{}
	for _, r := range releases {
		released[r.Release.Revision] = true
	}

	files := map[int32][]string{} // of each revision that stays
	var stay []int32
	makers := map[int32]by{}
	keep := func(n int32) error {
		if _, ok := files[n]; ok {
			return nil
		}
		r, err := q.GetRevision(ctx, db.GetRevisionParams{ProjectID: id, Number: n})
		if err != nil {
			return err
		}
		tree, err := q.RevisionTree(ctx, r.ID)
		if err != nil {
			return err
		}
		stay, files[n] = append(stay, n), []string{}
		for _, f := range tree {
			files[n] = append(files[n], f.Sha256)
			for i := range holders[f.Sha256] {
				if h := &holders[f.Sha256][i]; h.by == makers[n] && (h.kept == 0 || n < h.kept) {
					h.kept = n
				}
			}
		}
		return nil
	}
	type maker struct {
		by
		commits string
	}
	seen := map[maker]bool{}
	for _, r := range saved {
		makers[r.Number] = by{r.Person, r.LinkedBy, r.Email, r.LinkedEmail}
		m := maker{makers[r.Number], r.CommitEmails}
		if !seen[m] || released[r.Number] || r.Number == newest {
			if err := keep(r.Number); err != nil {
				return nil, err
			}
		}
		seen[m] = true
		if released[r.Number] {
			clear(seen)
		}
	}
	for i := 0; i < len(stay); i++ { // which grows on the way
		for _, f := range files[stay[i]] {
			for j := range holders[f] {
				h := &holders[f][j]
				one := h.last // most likely to stay for its other files too
				switch {
				case released[stay[i]] && h.first <= stay[i]:
					if h.kept != 0 && h.kept <= stay[i] {
						continue
					}
					if one > stay[i] {
						one = h.first
					}
				case h.kept != 0:
					continue
				}
				if err := keep(one); err != nil {
					return nil, err
				}
			}
		}
	}
	var out []int32
	for _, r := range saved {
		if _, ok := files[r.Number]; !ok {
			out = append(out, r.Number)
		}
	}
	return out, nil
}

// Size is n bytes as a person reads it.
func Size(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", (n+1<<20-1)>>20)
}
