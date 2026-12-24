package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// ErrNotCTF refuses a Scoreboard switch on a Course that is no CTF.
var ErrNotCTF = errors.New("only a CTF has a Scoreboard, and this Course is not one")

// SetCourseScoreboard switches the Scoreboard of the CTF a version of which is id, for every version, and returns its slug.
func (c *Catalog) SetCourseScoreboard(ctx context.Context, id int64, on bool) (string, error) {
	q := db.Or(ctx, c.pool)
	r, err := q.GetCourse(ctx, id)
	if err != nil {
		return "", db.NoRow(err, ErrNoCourse)
	}
	if r.Status != "candidate" && r.Status != "approved" {
		return r.Slug, ErrNotCurrent
	}
	if r.Style != "ctf" && on {
		return r.Slug, ErrNotCTF
	}
	return r.Slug, current(q.SetCourseScoreboard(ctx, db.SetCourseScoreboardParams{ID: id, Scoreboard: on}))
}

// Scoreboards returns the Scoreboards of the Course slug the person sees: of each Assignment of it that reaches them,
// or of every one to staff. None unless the Course is a CTF with its Scoreboard on. ErrNoCourse when one may not see it.
// Each ranks the release its Assignment gives, with today's members; staff may ask for one release (version non-zero).
// An Assignment moved to another release, and a Course retired, leaves its board as it was then: the window, Classes and
// members kept, ranked now over that release's Attempts, so a late grade counts and nothing done to the Assignment since
// changes it.
func (c *Catalog) Scoreboards(ctx context.Context, v Viewer, slug string, version int64) ([]api.Scoreboard, error) {
	co, err := c.LearnCourse(ctx, v, slug)
	out := []api.Scoreboard{}
	if err != nil || !co.Scoreboard {
		return out, err
	}
	q := db.Or(ctx, c.pool)
	if version == 0 {
		version = co.ID // the boards of the release this person is on, also those kept
		if v.Staff && !co.Retired {
			version = -1 // every live board
		}
	} else if old, err := q.GetCourse(ctx, version); version != co.ID && !v.Staff || errors.Is(err, sql.ErrNoRows) || err == nil && (old.Slug != slug || old.Style != "ctf") {
		return nil, ErrNoCourse
	} else if err != nil {
		return nil, err
	}
	boards, err := liveBoards(ctx, q, slug, version)
	if err != nil {
		return nil, err
	}
	if version > 0 {
		kept, err := keptBoards(ctx, q, version)
		if err != nil {
			return nil, err
		}
		boards = append(boards, kept...)
	}
	// Only Attempts on a board's own release count, at its Range Units, each worth at most its Checks' points.
	type release struct {
		worth  map[string]int
		total  int
		scores []db.ListVersionScoresRow
	}
	releases := map[int64]*release{}
	for _, x := range boards {
		if !v.Staff && !slices.ContainsFunc(x.members, func(p db.ListAssignmentPeopleRow) bool { return p.ID == v.ID }) {
			continue
		}
		a := x.asg
		on := releases[a.CourseID.Int64]
		if on == nil {
			on = &release{worth: map[string]int{}}
			releases[a.CourseID.Int64] = on
			r, err := q.GetCourse(ctx, a.CourseID.Int64)
			if err != nil {
				return nil, err
			}
			us, err := rangeUnits(r.Units)
			if err != nil {
				return nil, err
			}
			for _, u := range us {
				for _, k := range u.Checks {
					on.worth[u.Key] += k.Points
					on.total += k.Points
				}
			}
			if on.scores, err = q.ListVersionScores(ctx, r.ID); err != nil {
				return nil, err
			}
		}
		b := api.Scoreboard{AssignmentID: a.ID, Classes: x.classes, OpensOn: dayOf(a.OpensOn), ClosesOn: dayOf(a.ClosesOn), CreatedAt: a.CreatedAt.Time,
			Total: on.total, Entries: ranking(x.members, v.ID, during(on.scores, a), on.worth, v.Staff)}
		out = append(out, b)
	}
	return out, nil
}

// board is one Assignment's board before it is ranked: the Assignment's window and release, its Classes' names and its
// members.
type board struct {
	asg     db.Assignment
	classes []string
	members []db.ListAssignmentPeopleRow
}

// liveBoards are the boards of CTF slug's Assignments now, but those kept (archiveBoards), with whom they reach, less
// who plays on with another release: those giving release id alone, or all when it is -1.
func liveBoards(ctx context.Context, q *db.Queries, slug string, id int64) ([]board, error) {
	asgs, err := q.BoardsToArchive(ctx, db.BoardsToArchiveParams{Slug: slug})
	if err != nil {
		return nil, err
	}
	people, err := q.ListAssignmentPeople(ctx)
	if err != nil {
		return nil, err
	}
	classes, err := q.ListAssignmentClasses(ctx)
	if err != nil {
		return nil, err
	}
	started, err := q.ListStarted(ctx, slug)
	if err != nil {
		return nil, err
	}
	on := map[int64]int64{}
	for _, s := range started {
		on[s.PersonID] = s.CourseID
	}
	var out []board
	for _, a := range asgs {
		if id != -1 && a.CourseID.Int64 != id {
			continue
		}
		b := board{asg: a, classes: []string{}}
		for _, p := range people {
			if p.AssignmentID == a.ID && (on[p.ID] == 0 || on[p.ID] == a.CourseID.Int64) {
				b.members = append(b.members, p)
			}
		}
		for _, x := range classes {
			if x.AssignmentID == a.ID {
				b.classes = append(b.classes, x.Name)
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// archiveBoards keeps the boards of CTF slug's Assignments, or of Assignment id alone, as they stand, as it is retired or
// the Assignment gives another release: each Assignment with its window and Classes, and the members it reaches now. A
// board kept already keeps its first copy; a Course of another style has none.
func archiveBoards(ctx context.Context, q *db.Queries, slug string, id int64) error {
	boards, err := q.BoardsToArchive(ctx, db.BoardsToArchiveParams{Slug: slug, ID: id})
	if err != nil || len(boards) == 0 {
		return err
	}
	classes, err := q.ListAssignmentClasses(ctx)
	if err != nil {
		return err
	}
	for _, b := range boards {
		names := db.Strings{}
		for _, h := range classes {
			if h.AssignmentID == b.ID {
				names = append(names, h.Name)
			}
		}
		if err := q.AddBoardArchive(ctx, db.AddBoardArchiveParams{CourseID: b.CourseID.Int64, AssignmentID: b.ID, CreatedAt: b.CreatedAt, OpensOn: b.OpensOn, ClosesOn: b.ClosesOn, Classes: names}); err != nil {
			return err
		}
		if err := q.AddBoardArchiveMembers(ctx, db.AddBoardArchiveMembersParams{CourseID: b.CourseID.Int64, AssignmentID: b.ID}); err != nil {
			return err
		}
	}
	return nil
}

// keptBoards are the boards of CTF release id as they were kept (archiveBoards).
func keptBoards(ctx context.Context, q *db.Queries, id int64) ([]board, error) {
	kept, err := q.ListBoardArchives(ctx, id)
	if err != nil {
		return nil, err
	}
	members, err := q.ListBoardArchiveMembers(ctx, id)
	if err != nil {
		return nil, err
	}
	var out []board
	for _, k := range kept {
		b := board{asg: db.Assignment{ID: k.AssignmentID, Kind: "course", CourseID: sql.NullInt64{Int64: id, Valid: true}, OpensOn: k.OpensOn, ClosesOn: k.ClosesOn, CreatedAt: k.CreatedAt},
			classes: append([]string{}, k.Classes...)}
		for _, m := range members {
			if m.AssignmentID == k.AssignmentID {
				b.members = append(b.members, db.ListAssignmentPeopleRow{AssignmentID: m.AssignmentID, ID: m.ID, Email: m.Email, Avatar: m.Avatar})
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// during is the Attempts made while the Assignment a held: from its open day, or when it was made if it has none,
// to the end of its close day. Each event on a CTF ranks only what was done in it.
func during(scores []db.ListVersionScoresRow, a db.Assignment) []db.ListVersionScoresRow {
	from := a.CreatedAt.Time
	if a.OpensOn.Valid {
		y, m, d := a.OpensOn.Time.Date()
		from = time.Date(y, m, d, 0, 0, 0, 0, time.Local)
	}
	var out []db.ListVersionScoresRow
	for _, s := range scores {
		at := s.CreatedAt.Time
		if y, m, d := a.ClosesOn.Time.Date(); at.Before(from) || (a.ClosesOn.Valid && !at.Before(time.Date(y, m, d+1, 0, 0, 0, 0, time.Local))) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// ranking orders the members by the points of their best Attempt at each Range Unit worth something, oldest first
// on a tie; those with none share the last place.
// Staff also read each entry's address and sources.
func ranking(members []db.ListAssignmentPeopleRow, viewer int64, scores []db.ListVersionScoresRow, worth map[string]int, staff bool) []api.ScoreEntry {
	type score struct {
		points int
		at     time.Time
		id     int64
	}
	best := map[int64]map[string]score{} // by person and unit: the first Attempt that scored the most
	for _, s := range scores {           // oldest first, so a later equal score keeps the earlier time
		w, ok := worth[s.Unit]
		if !ok {
			continue
		}
		if best[s.PersonID] == nil {
			best[s.PersonID] = map[string]score{}
		}
		if p := min(int(s.Points), w); p > best[s.PersonID][s.Unit].points {
			best[s.PersonID][s.Unit] = score{p, s.CreatedAt.Time, s.ID}
		}
	}
	names := namesOf(members)
	out := []api.ScoreEntry{}
	members = slices.Clone(members) // by address, so what is left of a tie is in that order
	slices.SortFunc(members, func(x, y db.ListAssignmentPeopleRow) int { return cmp.Compare(x.Email, y.Email) })
	for _, p := range members {
		e := api.ScoreEntry{Name: names[p.ID], Avatar: avatarOf(p.Email, p.Avatar), You: p.ID == viewer}
		if staff {
			e.Email = p.Email
		}
		var last time.Time
		for unit, s := range best[p.ID] {
			e.Points += s.points
			if s.at.After(last) {
				last = s.at
			}
			if staff {
				e.Sources = append(e.Sources, api.ScoreSource{Unit: unit, AttemptID: s.id, Points: s.points})
			}
		}
		slices.SortFunc(e.Sources, func(x, y api.ScoreSource) int { return cmp.Compare(x.Unit, y.Unit) })
		if e.Points > 0 {
			e.At = &last
		}
		out = append(out, e)
	}
	slices.SortStableFunc(out, func(x, y api.ScoreEntry) int {
		if c := cmp.Compare(y.Points, x.Points); c != 0 || x.At == nil || y.At == nil {
			return c
		}
		return x.At.Compare(*y.At)
	})
	for i := range out {
		out[i].Rank = i + 1
		if i > 0 && out[i].Points == 0 && out[i-1].Points == 0 {
			out[i].Rank = out[i-1].Rank
		}
	}
	return out
}

// namesOf is what each member goes by on a board, by ID: their email before the @. Of several who go by one name, whoever
// has been here longest has it alone and the others a number after it, so that a learner tells them apart and reads no
// address.
func namesOf(members []db.ListAssignmentPeopleRow) map[int64]string {
	byID := slices.Clone(members)
	slices.SortFunc(byID, func(x, y db.ListAssignmentPeopleRow) int { return cmp.Compare(x.ID, y.ID) })
	out, seen := map[int64]string{}, map[string]int{}
	for _, m := range byID {
		name, _, _ := strings.Cut(m.Email, "@")
		if seen[name]++; seen[name] > 1 {
			out[m.ID] = fmt.Sprintf("%s (%d)", name, seen[name])
		} else {
			out[m.ID] = name
		}
	}
	return out
}

var defaultAvatars = []string{"vampire", "werewolf", "brawler", "wizard", "knight", "robot", "ninja", "ghost"}

// avatarOf is the picture a person shows, as the UI's avatarOf picks it where it has the address.
func avatarOf(email, avatar string) string {
	if avatar != "" {
		return avatar
	}
	var h uint32
	for _, c := range email {
		h = h*31 + uint32(utf16.AppendRune(nil, c)[0])
	}
	return defaultAvatars[h%uint32(len(defaultAvatars))]
}
