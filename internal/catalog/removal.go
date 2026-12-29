package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

var ErrReviewRemoval = errors.New("Campaign assessment changed or was not reviewed. Cancel and open Remove Campaign again")

func (c *Catalog) RemovalImpact(ctx context.Context, id int64) (api.RemovalImpact, error) {
	var out api.RemovalImpact
	err := c.pool.Snapshot(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if _, err := q.GetAssignment(ctx, id); err != nil {
			return db.NoRow(err, ErrNoAssignment)
		}
		return removalImpact(ctx, q, id, &out)
	})
	return out, err
}

// An attached rubric is immutable. Every submission, draft, feedback change
// and release advances its portfolio revision, even when totals stay equal.
func removalImpact(ctx context.Context, q *db.Queries, id int64, out *api.RemovalImpact) error {
	rubric, err := readCampaignRubric(ctx, q, id)
	if err != nil || rubric == nil {
		return err
	}
	out.Rubric = true
	rows, err := q.RemovalPortfolios(ctx, id)
	if err != nil {
		return err
	}
	h := sha256.New()
	fmt.Fprintln(h, id)
	for _, row := range rows {
		fmt.Fprintln(h, row.PersonID, row.Revision)
		if row.Submitted {
			out.Submissions++
		}
		feedback := row.Shared
		for _, raw := range []string{row.Mark, row.PreviousMark} {
			var mark *api.CampaignMark
			if err := json.Unmarshal([]byte(raw), &mark); err != nil {
				return err
			}
			if mark == nil {
				continue
			}
			feedback = feedback || mark.Feedback != ""
			if mark.Released {
				out.Grades++
			} else {
				out.Drafts++
			}
		}
		if feedback {
			out.Feedback++
		}
	}
	out.Review = fmt.Sprintf("%x", h.Sum(nil))
	return nil
}
