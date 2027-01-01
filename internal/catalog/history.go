package catalog

import (
	"context"
	"encoding/json"
	"math"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// History reads only the signed-in person's evidence. A detail read repeats the
// same permission checks, even for a link obtained before a withdrawal.
func (c *Catalog) History(ctx context.Context, args db.PersonalHistoryParams) (api.LearningHistory, error) {
	q := db.Or(ctx, c.pool)
	out := api.LearningHistory{Items: []api.LearningResult{}}
	rows, err := q.PersonalHistory(ctx, args)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out.Total, out.Found = int(r.Available), int(r.Found)
		if r.RecordKey == "" {
			continue
		}
		x := api.LearningResult{Key: r.RecordKey, Kind: r.Kind, Title: r.DisplayName, At: r.Happened.Time, Outcome: r.Outcome, Release: r.ReleaseID, Version: int(r.Edition), Activity: r.Activity, Attempt: r.Evidence, XP: int(r.Xp), Style: r.Style, Banner: r.Banner}
		if args.Record != "" {
			x.Feedback = r.ExamNote
		}
		if x.Kind == "portfolio" {
			var mark api.CampaignMark
			if err := json.Unmarshal([]byte(r.ReleasedMark), &mark); err != nil {
				return out, err
			}
			if !mark.Released {
				continue
			}
			if args.Record != "" {
				x.Feedback = mark.Feedback
			}
			x.Grade = &mark.Total
			switch {
			case !mark.Complete:
				x.Outcome = "pending"
			case mark.Passed:
				x.Outcome = "passed"
			default:
				x.Outcome = "unsuccessful"
			}
		}
		if r.Evidence > 0 {
			x.Counted, x.Latest = r.Counted, r.Latest
			switch {
			case r.Returned:
				x.Outcome = "returned"
			case !r.GradedAt.Valid:
				x.Outcome = "pending"
			default:
				x.Points, x.Total = int(r.Points), int(r.Total)
				x.Outcome = "unsuccessful"
				var checks []struct{ Reason string }
				if err := json.Unmarshal([]byte(r.Checks), &checks); err != nil {
					return out, err
				}
				for _, check := range checks {
					if check.Reason != "" && check.Reason != "No answer was given." {
						x.Outcome = "technical"
						x.Points, x.Total = 0, 0
					}
				}
				if r.Passed && (x.Activity == 0 || x.Outcome != "technical") {
					x.Outcome = "passed"
				}
			}
		}
		if x.Kind == "quiz" {
			x.Points, x.Total = int(math.Round(100*r.Scaled)), 100
		}
		if x.Kind == "campaign" && args.Record != "" {
			versions, err := q.PersonalReceipt(ctx, db.PersonalReceiptParams{Person: args.Person, Activity: r.Activity})
			if err != nil {
				return out, err
			}
			for _, v := range versions {
				x.Versions = append(x.Versions, int(v))
			}
		}
		out.Items = append(out.Items, x)
	}
	return out, nil
}
