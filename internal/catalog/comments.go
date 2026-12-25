package catalog

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

const (
	maxComments = 100  // sent with one return
	maxComment  = 2000 // characters of one, or of its answer
	maxAbout    = 500  // bytes kept of the line it is about
)

// ErrComment refuses a comment or an answer that says nothing, too much, or something of nothing in the release.
var ErrComment = errors.New("A comment has up to 2000 characters, on a unit, a file or a line of this release, and one return takes up to 100")

func commentText(s string) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	return s, utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxComment && !strings.ContainsRune(s, 0)
}

// short is the start of a line, whole characters only.
func short(s string) string {
	s = strings.TrimSuffix(s, "\r")
	if len(s) > maxAbout {
		s = s[:maxAbout]
		for !utf8.ValidString(s) && len(s) > maxAbout-utf8.UTFMax {
			s = s[:len(s)-1]
		}
	}
	return s
}

// comment keeps what by said of release r with its return. The text of a line comes from the release itself.
func comment(ctx context.Context, q *db.Queries, by string, r db.Release, list []api.ReviewRemark) error {
	if len(list) == 0 {
		return nil
	}
	if len(list) > maxComments || r.State == stateTesting {
		return ErrComment
	}
	rev, err := q.GetRevision(ctx, db.GetRevisionParams{ProjectID: r.ProjectID, Number: r.Revision})
	if err != nil {
		return db.NoRow(err, ErrNoRevision)
	}
	files, err := content(ctx, q, rev.ID)
	if err != nil {
		return err
	}
	units, err := unitsOfRelease(ctx, q, r)
	if err != nil {
		return err
	}
	for _, x := range list {
		body, ok := commentText(x.Body)
		row := db.AddCommentParams{ReleaseID: r.ID, Unit: x.Unit, Path: x.Path, Line: x.Line, Body: body, Email: by}
		if !ok || body == "" || x.Unit != "" && x.Path != "" || x.Path == "" && x.Line != 0 || x.Line < 0 {
			return ErrComment
		}
		if x.Unit != "" {
			i := slices.IndexFunc(units, func(u api.ReviewUnit) bool { return u.Key == x.Unit })
			if i < 0 {
				return ErrComment
			}
			row.Title = units[i].Title
		}
		if x.Path != "" {
			data, ok := files[x.Path]
			lines := strings.Split(string(data), "\n")
			if !ok || int(x.Line) > len(lines) || x.Line > 0 && !utf8.Valid(data) {
				return ErrComment
			}
			if x.Line > 0 {
				row.About = short(lines[x.Line-1])
			}
		}
		if x.Line == 0 && utf8.ValidString(x.About) && !strings.ContainsAny(x.About, "\n\x00") {
			row.About = short(x.About)
		}
		if err := q.AddComment(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

func unitsOfRelease(ctx context.Context, q *db.Queries, r db.Release) ([]api.ReviewUnit, error) {
	out := []api.ReviewUnit{}
	if !r.CourseID.Valid {
		return out, nil
	}
	co, err := q.GetCourse(ctx, r.CourseID.Int64)
	if err != nil {
		return out, err
	}
	us, err := Units(co.Units)
	for _, u := range us {
		out = append(out, api.ReviewUnit{Key: u.Key, Title: u.Title})
	}
	return out, err
}

// reviewUnits are the units of the release that is on its way, the newest of rels.
func reviewUnits(ctx context.Context, q *db.Queries, rels []db.ListReleasesRow) ([]api.ReviewUnit, error) {
	if len(rels) == 0 || !slices.Contains([]string{stateReview, stateApproved}, rels[0].Release.State) {
		return []api.ReviewUnit{}, nil
	}
	return unitsOfRelease(ctx, q, rels[0].Release)
}

func comments(ctx context.Context, q *db.Queries, project int64) ([]api.ReviewComment, error) {
	rows, err := q.ListComments(ctx, project)
	out := make([]api.ReviewComment, 0, len(rows))
	for _, r := range rows {
		x := r.ReviewComment
		out = append(out, api.ReviewComment{ID: x.ID, Revision: r.Revision, Unit: x.Unit, Title: x.Title, Path: x.Path, Line: x.Line, About: x.About, Body: x.Body,
			By: x.Email, At: x.CreatedAt.Time, Answer: x.Answer, AnswerBy: x.AnsweredBy, DoneBy: x.DoneBy, Changes: x.Changes})
	}
	return out, err
}

// AnswerComment sets the answer to a comment on a release of project id and whether it is done, unless someone else did
// something to it since by read it.
func (c *Catalog) AnswerComment(ctx context.Context, by string, id, comment int64, req api.CommentAnswer) error {
	answer, ok := commentText(req.Answer)
	if !ok {
		return ErrComment
	}
	q := db.Or(ctx, c.pool)
	if _, _, err := projectOf(ctx, q, id); err != nil {
		return err
	}
	n, err := q.AnswerComment(ctx, db.AnswerCommentParams{ID: comment, ProjectID: id, Changes: req.Changes, Answer: answer, By: by, Done: req.Done})
	if err == nil && n == 0 {
		err = refused("someone else answered this comment or marked it meanwhile: read it again")
	}
	return err
}
