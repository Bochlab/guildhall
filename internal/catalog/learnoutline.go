package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// publisherAU is one publisher's AU of a frozen package as a learner sees it in the Course outline: its
// title as text, the blocks it sits in, and the rule it was written with.
type publisherAU struct {
	index         int
	id, title     string
	block, moveOn string
	blockID       string // the IDs of the blocks it sits in, outermost first, joined by spaces: which block, not its title
}

// publisherAUs is the publisher's AUs of Course version id, in outline order; none for a version with no package or
// no publisher AU. A frozen package never changes, so each version's is read from its ZIP once per process.
func (c *Catalog) publisherAUs(ctx context.Context, q *db.Queries, id int64) ([]publisherAU, error) {
	if v, ok := c.outlines.Load(id); ok {
		return v.([]publisherAU), nil
	}
	out := []publisherAU{}
	p, err := q.GetCoursePackage(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		c.outlines.Store(id, out)
		return out, nil
	} else if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(p.Manifest, &m); err != nil {
		return nil, err
	}
	any := false
	for _, au := range m.AUs {
		any = any || au.Kind == "publisher"
	}
	if any {
		z, err := q.GetCoursePackageZip(ctx, id)
		if err != nil {
			return nil, err
		}
		items, err := composedOutline(z, m)
		if err != nil {
			return nil, err
		}
		var blocks, ids []string // the titles and IDs of the blocks around the item, outermost first
		for _, it := range items {
			blocks, ids = blocks[:min(it.Depth, len(blocks))], ids[:min(it.Depth, len(ids))]
			if it.Kind == "block" {
				blocks, ids = append(blocks, it.Title), append(ids, it.ID)
				continue
			}
			if it.Kind == "publisher" && it.AU != nil {
				out = append(out, publisherAU{index: *it.AU, id: it.ID, title: it.Title, block: strings.Join(blocks, " / "), blockID: strings.Join(ids, " "), moveOn: it.MoveOn})
			}
		}
	}
	c.outlines.Store(id, out)
	return out, nil
}

// publisherUnit is a publisher's AU as a unit of the learner's outline: launched from the Course page into a window
// of its own on the publisher site, never from Guildhall's origin.
func publisherUnit(au publisherAU) api.LearnUnit {
	i := au.index
	return api.LearnUnit{Kind: "publisher", Key: au.id, Title: au.title, AU: &i, MoveOn: au.moveOn, Block: au.block, BlockID: au.blockID}
}
