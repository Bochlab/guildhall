package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

// home returns the person's own Home: the next activity to Continue and what is assigned to them.
func (s *Server) home(w http.ResponseWriter, r *http.Request, p identity.Person) {
	v := s.viewer(p)
	assigned, err := s.cat.MyAssignments(r.Context(), v)
	if err != nil {
		s.internal(w, err)
		return
	}
	classes, err := s.cat.LearnerClassNames(r.Context(), p.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	worked, err := s.cat.WorkedOn(r.Context(), p.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	cs, err := s.cat.LearnCourses(r.Context(), v)
	if err != nil {
		s.internal(w, err)
		return
	}
	ptrs := make([]*api.LearnCourse, len(cs))
	for i := range cs {
		ptrs[i] = &cs[i]
	}
	cards, err := s.cat.DueCards(r.Context(), p.ID, cs)
	if err != nil {
		s.internal(w, err)
		return
	}
	started, err := s.cat.PersonalStarts(r.Context(), p.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	if s.progress(w, r, p, ptrs) {
		courses := make([]api.HomeCourse, 0, len(cs))
		open := map[string]*api.HomeCourse{}
		order := map[int64]int{}
		for i, w := range worked {
			if order[w.CourseID] == 0 {
				order[w.CourseID] = i + 1
			}
		}
		byRelease := map[int64]*api.LearnCourse{}
		for i := range cs {
			byRelease[cs[i].ID] = &cs[i]
		}
		steps := map[string]bool{}
		for i := range assigned {
			a := &assigned[i]
			for _, step := range a.Steps {
				if !step.Locked && a.Open {
					steps[step.Slug] = true
				}
			}
			if c := byRelease[a.Release]; c != nil && a.Open && !c.Retired && (a.Style != "exam" || a.ExamState == "open" && catalog.SittingOf(c) == a.ID) {
				a.Next = catalog.NextIn(c, worked)
			}
		}
		for _, c := range cs {
			if (c.Style == "course" || c.Style == "ctf" && order[c.ID] > 0) && !c.Retired && c.Progress != nil {
				item := api.HomeCourse{Open: c.State == "open", Public: c.Public, Style: c.Style, Version: c.Version, Independent: started[c.ID], Banner: c.Banner, ID: c.ID, Slug: c.Slug, Title: c.Title, Status: c.Progress.Status}
				if item.Status != "passed" {
					item.Next = catalog.NextIn(&c, worked)
					item.Order = order[c.ID]
					if item.Order == 0 && !item.Independent {
						item.Next = nil
					}
				}
				if c.Style == "course" && c.Public && c.State == "open" {
					for _, tag := range c.Tags {
						if strings.HasPrefix(tag, "path:") {
							item.PathTags = append(item.PathTags, tag)
						}
					}
				}
				courses = append(courses, item)
				if c.Style == "course" && c.Public && c.State == "open" {
					open[c.Slug] = &courses[len(courses)-1]
				}
			}
		}
		if err := s.cat.AddPaths(r.Context(), open); err != nil {
			s.internal(w, err)
			return
		}
		for i := range courses {
			item := &courses[i]
			if item.Open && (len(item.PathTags) != 0 || steps[item.Slug]) {
				pathFacts(item, byRelease[item.ID])
			}
		}
		reply(w, http.StatusOK, api.Home{Courses: courses, Continue: catalog.Next(cs, worked, assigned), Assigned: assigned, Classes: classes, Today: v.Today, Cards: cards})
	}
}

func (s *Server) history(w http.ResponseWriter, r *http.Request, p identity.Person) {
	query := r.URL.Query()
	limit, _ := strconv.ParseInt(query.Get("limit"), 10, 32)
	if limit < 1 {
		limit = pageSize
	}
	skip, _ := strconv.ParseInt(query.Get("offset"), 10, 32)
	record := query.Get("record")
	page, err := s.cat.History(r.Context(), db.PersonalHistoryParams{
		Person: p.ID, Take: int32(min(limit, pageSize)), Skip: int32(max(0, skip)), Record: record,
		Kind: query.Get("only"), Search: strings.TrimSpace(query.Get("search")), Earned: query.Get("earned") == "true",
	})
	if err != nil {
		s.internal(w, err)
		return
	}
	if record != "" && len(page.Items) == 0 {
		fail(w, http.StatusNotFound, "record unavailable")
		return
	}
	reply(w, http.StatusOK, page)
}

// Use the already authorized outline. A Path preview never fetches other
// versions, closed steps or a separate Course for each stop.
func pathFacts(item *api.HomeCourse, c *api.LearnCourse) {
	item.Minutes, item.Equipment = c.Minutes, "none"
	if len(c.Objectives) > 0 {
		item.Goal = c.Objectives[0]
	} else {
		item.Goal, _, _ = strings.Cut(c.Description, "\n")
	}
	if text := []rune(item.Goal); len(text) > 160 {
		item.Goal = string(text[:159]) + "…"
	}
	for _, tag := range c.Tags {
		if !strings.HasPrefix(tag, "path:") {
			item.Topics = append(item.Topics, tag)
		}
	}
	for _, u := range c.Units {
		if u.Kind == catalog.KindRange {
			if u.MoveOn != catalog.MoveOnNotApplicable {
				item.Equipment = "required"
				break
			}
			item.Equipment = "optional"
		}
	}
}
