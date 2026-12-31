package server

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

// The long lists come in pages: GET /api/<list>/page sends the first rows that ?search= finds among those ?only= names,
// as many as ?limit= says. To see more, a page asks for more of them, so what it shows is always one answer, which the
// event stream can follow.

// pageSize is how many rows a page has that names no limit.
const pageSize = 50

// pageOf is the page of all that r asks for. texts are what a row is found by; in says whether it is among those that a
// name in filters picks, each of which is counted; a list without filters has none.
func pageOf[T any](r *http.Request, all []T, texts func(T) []string, filters []string, in func(T, string) bool) api.Page[T] {
	search, only := strings.ToLower(strings.TrimSpace(r.FormValue("search"))), r.FormValue("only")
	limit, err := strconv.Atoi(r.FormValue("limit"))
	if err != nil || limit < 0 {
		limit = pageSize
	}
	out := api.Page[T]{Items: []T{}, Total: len(all), Counts: map[string]int{}}
	for _, name := range filters {
		out.Counts[name] = 0
	}
	for _, x := range all {
		for _, name := range filters {
			if in(x, name) {
				out.Counts[name]++
			}
		}
		if only != "" && in != nil && !in(x, only) {
			continue
		}
		if search != "" && !slices.ContainsFunc(texts(x), func(t string) bool { return strings.Contains(strings.ToLower(t), search) }) {
			continue
		}
		if out.Found++; len(out.Items) < limit {
			out.Items = append(out.Items, x)
		}
	}
	return out
}

// peoplePage is a page of everyone on this install.
func (s *Server) peoplePage(r *http.Request, viewer identity.Person) (any, error) {
	list, err := s.everyone(r.Context(), viewer)
	if err != nil {
		return nil, err
	}
	class, err := s.cat.ClassNames(r.Context())
	if err != nil {
		return nil, err
	}
	return pageOf(r, list, func(p api.Person) []string {
		texts := []string{p.Email, p.Name, p.Actor, roleOf(p)}
		for _, id := range p.ClassIDs {
			texts = append(texts, class[id])
		}
		return texts
	}, nil, nil), nil
}

// roleOf names a person's role as the pages do.
func roleOf(p api.Person) string {
	switch {
	case p.LMS != 0:
		return "From another LMS"
	case p.IsAdmin:
		return "Admin"
	case p.IsInstructor && p.IsAuthor:
		return "Instructor and Author"
	case p.IsInstructor:
		return "Instructor"
	case p.IsAuthor:
		return "Author"
	}
	return "Learner"
}

// assignmentsPage is a page of the Assignments with how far their people are. The closed ones, whose last day is over,
// have a filter of their own.
func (s *Server) assignmentsPage(r *http.Request, p identity.Person) (any, error) {
	heads, err := s.cat.AssignmentHeads(r.Context(), strings.TrimSpace(r.FormValue("search")) != "")
	if err != nil {
		return nil, err
	}
	today := s.viewer(p).Today
	found := pageOf(r, heads, func(a catalog.AssignmentHead) []string {
		kind := map[string]string{"blueprint": "Range design", "campaign": "Campaign"}[a.Kind]
		texts := append([]string{a.Title, a.Slug, kind, a.Style, a.MadeBy}, a.People...)
		for _, c := range a.Classes {
			texts = append(texts, c.Name)
		}
		return texts
	}, []string{"current", "closed"}, func(a catalog.AssignmentHead, name string) bool {
		closed := a.ClosesOn != "" && a.ClosesOn < today
		return closed && name == "closed" || !closed && name == "current"
	})
	var ids []int64
	for _, a := range found.Items {
		ids = append(ids, a.ID)
	}
	rows, err := s.cat.AssignmentRows(r.Context(), p, today, ids)
	return api.Page[api.AssignmentRow]{Items: rows, Total: found.Total, Found: found.Found, Counts: found.Counts}, err
}

// statusName is a version's status as the pages name it.
func statusName(status string) string {
	if status == "candidate" {
		return "In review"
	}
	return status
}

// coursesPage is a page of the Courses that have a release, each once; with ?published=1 those that are or were live.
func (s *Server) coursesPage(r *http.Request, _ identity.Person) (any, error) {
	published := r.FormValue("published") != ""
	rows, err := s.cat.CourseRows(r.Context(), published)
	if err != nil {
		return nil, err
	}
	return pageOf(r, rows, func(c api.CourseRow) []string {
		texts := []string{c.Shown.Title, c.Shown.Slug, c.Shown.Style, statusName(c.Shown.Status), c.Shown.SubmittedBy}
		if c.Newer != nil { // a pending version is part of its Course
			texts = append(texts, c.Newer.Title, c.Newer.SubmittedBy, "new release coming")
		}
		return texts
	}, nil, nil), nil
}

// designsPage is a page of the Range designs that have a release, each once.
func (s *Server) designsPage(r *http.Request, _ identity.Person) (any, error) {
	rows, err := s.cat.DesignRows(r.Context())
	if err != nil {
		return nil, err
	}
	return pageOf(r, rows, func(b api.DesignRow) []string {
		return append([]string{b.Shown.Name, b.Shown.Slug, b.Shown.Description}, b.Shown.Tags...)
	}, []string{"candidate", "approved", "retired"}, func(b api.DesignRow, status string) bool {
		return b.Shown.Status == status || status == "candidate" && b.Waits
	}), nil
}

// rangesPage is a page of everyone's Ranges, for an Admin.
func (s *Server) rangesPage(r *http.Request, p identity.Person) (any, error) {
	list, err := s.ranges.Everyones(r.Context())
	if err != nil {
		return nil, err
	}
	out := api.RangesPage{}
	for _, x := range list {
		if x.EndsAt != nil && (out.NextEnd == nil || x.EndsAt.Before(*out.NextEnd)) {
			out.NextEnd = x.EndsAt
		}
	}
	states := []string{"queued", "launching", "deploying", "deployed", "failed", "destroying"}
	out.Ranges = pageOf(r, list, func(x api.Range) []string {
		return []string{x.Owner, x.Blueprint, x.Course, x.CourseTitle, x.UnitTitle, x.State, strconv.Itoa(int(x.Number))}
	}, states, func(x api.Range, state string) bool { return x.State == state })
	if err := s.addWhy(r.Context(), p, out.Ranges.Items); err != nil {
		return nil, err
	}
	return out, s.cat.ClosedTo(r.Context(), s.viewer(p), out.Ranges.Items)
}

func (s *Server) simulationsPage(r *http.Request, _ identity.Person) (any, error) {
	l, err := s.session(r)
	if err != nil {
		return nil, err
	}
	rows, err := s.cat.SimulationDirectory(r.Context(), l)
	if err != nil {
		return nil, err
	}
	group := func(x api.SimulationRow) string {
		switch x.State {
		case "ended":
			return "history"
		case "live":
			return "live"
		}
		return "upcoming"
	}
	priority := func(x api.SimulationRow) int {
		if x.State == "live" {
			if x.Issues > 0 {
				return 0
			}
			return 1
		}
		if x.Issues > 0 {
			return 2
		}
		if x.State == "ended" {
			return 4
		}
		return 3
	}
	slices.SortStableFunc(rows, func(a, b api.SimulationRow) int {
		if d := priority(a) - priority(b); d != 0 {
			return d
		}
		if a.State == "ended" && b.State != "ended" {
			return 1
		}
		if b.State == "ended" && a.State != "ended" {
			return -1
		}
		if a.State == "ended" {
			return b.StartsAt.Compare(a.StartsAt)
		}
		return a.StartsAt.Compare(b.StartsAt)
	})
	return pageOf(r, rows, func(x api.SimulationRow) []string { return []string{x.Name} }, []string{"live", "upcoming", "history", "attention"}, func(x api.SimulationRow, filter string) bool {
		switch filter {
		case "attention":
			return x.Issues > 0
		case "home":
			return x.State != "ended" || x.Issues > 0
		}
		return group(x) == filter
	}), nil
}
