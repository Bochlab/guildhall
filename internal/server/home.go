package server

import (
	"net/http"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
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
	if s.progress(w, r, p, ptrs) {
		courses := make([]api.HomeCourse, 0, len(cs))
		open := map[string]*api.HomeCourse{}
		order := map[int64]int{}
		for i, w := range worked {
			if order[w.CourseID] == 0 {
				order[w.CourseID] = i + 1
			}
		}
		for _, c := range cs {
			if c.Style == "course" && !c.Retired && c.Progress != nil {
				item := api.HomeCourse{Banner: c.Banner, ID: c.ID, Slug: c.Slug, Title: c.Title, Status: c.Progress.Status}
				if item.Status == "in_progress" {
					item.Next = catalog.NextIn(&c, worked)
					item.Order = order[c.ID]
				}
				if c.Public && c.State == "open" {
					for _, tag := range c.Tags {
						if strings.HasPrefix(tag, "path:") {
							item.PathTags = append(item.PathTags, tag)
						}
					}
				}
				courses = append(courses, item)
				if c.Public && c.State == "open" {
					open[c.Slug] = &courses[len(courses)-1]
				}
			}
		}
		if err := s.cat.AddPaths(r.Context(), open); err != nil {
			s.internal(w, err)
			return
		}
		reply(w, http.StatusOK, api.Home{Courses: courses, Continue: catalog.Next(cs, worked, assigned), Assigned: assigned, Classes: classes, Today: v.Today, Cards: cards})
	}
}
