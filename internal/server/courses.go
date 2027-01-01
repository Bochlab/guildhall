package server

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// coursePackage returns what a Course version froze at Submit, for staff and Authors to read: inert JSON, never a ZIP.
func (s *Server) coursePackage(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.CoursePackageDetail(r.Context(), pathID(r))
}

// courseReach counts who an Approval or a retirement of a Course version reaches, for staff review.
func (s *Server) courseReach(r *http.Request, p identity.Person) (any, error) {
	return s.cat.CourseReach(r.Context(), pathID(r), s.viewer(p).Today)
}

// coursePackageFile downloads a Course version's frozen effective ZIP, or its original cmi5.zip as delivered: for
// staff and Authors only, as an attachment the browser never opens or runs.
func (s *Server) coursePackageFile(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	id := pathID(r)
	which := r.PathValue("which")
	if which != "original" && which != "effective" {
		fail(w, http.StatusNotFound, "no such package file: original or effective")
		return
	}
	b, c, err := s.cat.CoursePackageFile(r.Context(), id, which == "original")
	if errors.Is(err, catalog.ErrNoPackage) {
		fail(w, http.StatusNotFound, err.Error())
		return
	} else if !s.catalogErr(w, err) {
		return
	}
	attachment(w, "application/zip", fmt.Sprintf("%s-v%d-%s.zip", c.Slug, c.Version, which))
	w.Header().Set("Cache-Control", "no-store") // not for Trainees: never reused from a cache after logout
	w.Write(b)
}

// bringBack makes a retired release live again, for whoever may retire it.
func (s *Server) bringBack(course bool) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		var req api.BringBack
		if !decode(w, r, &req) {
			return
		}
		rel, done, err := s.cat.BringBack(r.Context(), p, course, pathID(r), req.Digest)
		for _, d := range done {
			s.auditInstall(r, p, d)
		}
		if s.forgeErr(w, r, p, err) {
			s.audit(r, "forge.bring_back", p.Email, "release", rel.ID, "project", rel.ProjectID, "number", rel.Number)
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// attachment sets the headers of a file the browser saves and never renders: inert even if opened.
func attachment(w http.ResponseWriter, contentType, name string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

// courses lists every Course version for staff and Authors: it holds the expected answers and commands.
func (s *Server) courses(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.Courses(r.Context())
}

func (s *Server) retireCourse(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	c, err := s.cat.RetireCourse(r.Context(), id)
	if s.catalogErr(w, err) {
		s.audit(r, "catalog.retire_course", p.Email, "course", id, "slug", c.Slug, "version", c.Version)
		w.WriteHeader(http.StatusNoContent)
	}
}

// courseFiles returns a Course version's files for staff and Authors: they hold the expected answers and commands.
func (s *Server) courseFiles(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.CourseFiles(r.Context(), pathID(r))
}

// courseTrainees lists everyone taking a Course and how far each is: its Trainees tab, for staff.
func (s *Server) courseTrainees(r *http.Request, p identity.Person) (any, error) {
	return s.cat.CourseTrainees(r.Context(), pathID(r), s.viewer(p).Today)
}

// traineeAttempts returns one person's Attempts in a Course with what each Check expected and found: for staff only,
// as it holds the answers, seeded flags, and commands. A Trainee sees their own Attempts on the Course page.
func (s *Server) traineeAttempts(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	person, _ := strconv.ParseInt(r.PathValue("person"), 10, 64)
	at, err := s.cat.TraineeAttempts(r.Context(), id, person, s.viewer(p).Today)
	if errors.Is(err, catalog.ErrNoMember) {
		fail(w, http.StatusNotFound, "no such person")
	} else if s.catalogErr(w, err) {
		reply(w, http.StatusOK, at)
	}
}

// courseMisses is what the people on a Course version get wrong, or those of the Class asked for.
func (s *Server) courseMisses(r *http.Request, _ identity.Person) (any, error) {
	class, _ := strconv.ParseInt(r.URL.Query().Get("class"), 10, 64)
	return s.cat.CourseMisses(r.Context(), pathID(r), class)
}

// courseReport is the evidence behind a Course version's standing, for staff.
func (s *Server) courseReport(r *http.Request, p identity.Person) (any, error) {
	return s.cat.CourseReport(r.Context(), pathID(r), s.viewer(p).Today)
}

// timeline is one person's events in a Course version, a page at a time, for staff.
func (s *Server) timeline(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	person, _ := strconv.ParseInt(r.PathValue("person"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	t, err := s.cat.Timeline(r.Context(), id, person, s.viewer(p).Today, limit, r.URL.Query().Get("before"))
	switch {
	case errors.Is(err, catalog.ErrNoMember):
		fail(w, http.StatusNotFound, "no such person")
	case errors.Is(err, catalog.ErrBadCursor):
		fail(w, http.StatusBadRequest, err.Error())
	case s.catalogErr(w, err):
		reply(w, http.StatusOK, t)
	}
}

// courseFile serves one stored file of a Course version, such as an image a page shows: any file to staff and Authors,
// and only an image of the version a person taking the Course sees to anyone else.
func (s *Server) courseFile(w http.ResponseWriter, r *http.Request, who identity.Person) {
	id := pathID(r)
	p := r.PathValue("path")
	// The file is untrusted until approved: only a raster image type is named, and the browser runs nothing in it;
	// anything else (an SVG too) is a download.
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(p)))
	image := slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, ct)
	var b []byte
	var err error
	switch {
	case content.may(who):
		b, err = s.cat.CourseFile(r.Context(), id, p)
	case image: // course.yml holds the answers and commands, so nothing but images
		b, err = s.cat.LearnCourseFile(r.Context(), s.viewer(who), id, p)
	default:
		err = catalog.ErrNoCourseFile
	}
	if !s.catalogErr(w, err) {
		return
	}
	if !image {
		attachment(w, "application/octet-stream", filepath.Base(p))
		w.Write(b)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, no-store") // access can end even though this version never changes
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(b)
}

func staff(p identity.Person) bool { return p.IsAdmin || p.IsInstructor }

// viewer is p as the access rule sees them, on Guildhall's local day.
func (s *Server) viewer(p identity.Person) catalog.Viewer {
	return catalog.Viewer{ID: p.ID, Staff: staff(p), LMS: p.LmsID.Valid, Today: s.ranges.Now().Local().Format(time.DateOnly)}
}

// setCourseVisibility makes a Course Public or Private, every version of it.
func (s *Server) setCourseVisibility(w http.ResponseWriter, r *http.Request, p identity.Person, req api.Visibility) {
	id := pathID(r)
	slug, err := s.cat.SetCourseVisibility(r.Context(), id, req.Public)
	if s.catalogErr(w, err) {
		s.audit(r, "catalog.course_visibility", p.Email, "slug", slug, "public", req.Public)
		w.WriteHeader(http.StatusNoContent)
	}
}

// setCourseScoreboard switches a CTF's scoreboard on or off, every version of it.
func (s *Server) setCourseScoreboard(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ScoreboardSwitch) {
	id := pathID(r)
	slug, err := s.cat.SetCourseScoreboard(r.Context(), id, req.On)
	if errors.Is(err, catalog.ErrNotCTF) {
		fail(w, http.StatusConflict, err.Error())
	} else if s.catalogErr(w, err) {
		s.audit(r, "catalog.course_scoreboard", p.Email, "slug", slug, "on", req.On)
		w.WriteHeader(http.StatusNoContent)
	}
}

// scoreboards returns a CTF's scoreboards the person may see: of the Assignments they are on, or all to staff.
func (s *Server) scoreboards(r *http.Request, p identity.Person) (any, error) {
	version, _ := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
	return s.cat.Scoreboards(r.Context(), s.viewer(p), r.PathValue("slug"), version)
}

// learnCourses lists the Courses the person may start, as a person taking them sees them: those of the styles the query
// names (style=ctf is the Arena's list), or all.
func (s *Server) learnCourses(w http.ResponseWriter, r *http.Request, p identity.Person) {
	cs, err := s.cat.LearnCourses(r.Context(), s.viewer(p))
	if err != nil {
		s.internal(w, err)
		return
	}
	if styles := r.URL.Query()["style"]; len(styles) > 0 {
		cs = slices.DeleteFunc(cs, func(c api.LearnCourse) bool { return !slices.Contains(styles, c.Style) })
	}
	ptrs := make([]*api.LearnCourse, len(cs))
	for i := range cs {
		ptrs[i] = &cs[i]
	}
	if s.progress(w, r, p, ptrs) {
		reply(w, http.StatusOK, cs)
	}
}

// learnCourse returns one Course the person may see, with each Range Unit's Range of theirs.
func (s *Server) learnCourse(w http.ResponseWriter, r *http.Request, p identity.Person) {
	slug := r.PathValue("slug")
	c, err := s.cat.LearnCourse(r.Context(), s.viewer(p), slug)
	if !s.catalogErr(w, err) {
		return
	}
	list, err := s.ranges.List(r.Context(), p)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !s.progress(w, r, p, []*api.LearnCourse{&c}) {
		return
	}
	if err := s.addAttempts(r, p, &c); err != nil {
		s.internal(w, err)
		return
	}
	for i, u := range c.Units {
		if u.Kind != catalog.KindRange {
			continue // only a Range Unit has a Range and Attempts
		}
		for _, rg := range list {
			if !rg.Simulation && rg.Course == slug && rg.Unit == u.Key {
				c.Units[i].Range = &rg
			}
		}
	}
	// What Continue offers here, as Home picks it.
	worked, err := s.cat.WorkedOn(r.Context(), p.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	c.Next = catalog.NextIn(&c, worked)
	catalog.MarkStarted(&c, worked)
	if in := launched(r); in != nil { // that Range Unit, and nothing of the rest
		c.Units = slices.DeleteFunc(c.Units, func(u api.LearnUnit) bool { return u.Kind != catalog.KindRange || u.Key != in.Unit })
		for i, u := range c.Units {
			if u.Blueprint != nil { // its picture has a route of its own, which they cannot ask: they get the drawn one
				b := *u.Blueprint
				b.Banner, c.Units[i].Blueprint = false, &b
			}
		}
		c.Next = nil
	}
	reply(w, http.StatusOK, c)
}

// addAttempts adds p's Attempts to the Range Units of c, and what opens after one: hints and the debrief.
func (s *Server) addAttempts(r *http.Request, p identity.Person, c *api.LearnCourse) error {
	// A Trainee in an Exam sees only the Attempts of the sitting they are on; staff see every one.
	var sitting int64
	if c.Exam != nil {
		sitting = c.Exam.AssignmentID
	}
	attempts, err := s.ranges.Attempts(r.Context(), p.ID, c.Slug, staff(p), sitting)
	if err != nil {
		return err
	}
	for i, u := range c.Units {
		if u.Kind != catalog.KindRange {
			continue // only a Range Unit has a Range and Attempts
		}
		// The version shown has its own Attempts: another version's, at the same unit and Check keys, are history and
		// never mark its Checks or hold its Submit.
		for _, at := range attempts[u.Key] {
			if c.Exam != nil {
				at = received(at)
			}
			if at.CourseID == c.ID {
				c.Units[i].Attempts = append(c.Units[i].Attempts, at)
			} else {
				c.Units[i].EarlierAttempts = append(c.Units[i].EarlierAttempts, at)
			}
		}
	}
	return s.cat.AddHints(r.Context(), p.ID, c)
}

// openHint opens the next hint of a Check the person's last Submit did not pass.
func (s *Server) openHint(w http.ResponseWriter, r *http.Request, p identity.Person, req api.HintRequest) {
	c, err := s.cat.LearnCourse(r.Context(), s.viewer(p), r.PathValue("slug"))
	if err == nil && req.Version != c.ID {
		err = catalog.ChangedError{}
	}
	if err == nil {
		err = s.addAttempts(r, p, &c)
	}
	var now api.OpenedHints
	if err == nil {
		now, err = s.cat.OpenHint(r.Context(), p.ID, &c, r.PathValue("key"), req.Check, req.Shown)
	}
	switch {
	case errors.Is(err, catalog.ErrNoUnit):
		fail(w, http.StatusNotFound, "no such Check in this Course")
	case errors.Is(err, catalog.ErrNoHint), errors.Is(err, catalog.ErrExamHint):
		fail(w, http.StatusConflict, err.Error())
	case s.catalogErr(w, err):
		reply(w, http.StatusOK, now)
	}
}

// reportUnit takes a person's report on a unit of a Course they may take.
func (s *Server) reportUnit(w http.ResponseWriter, r *http.Request, p identity.Person, req api.UnitReport) {
	c, err := s.cat.LearnCourse(r.Context(), s.viewer(p), r.PathValue("slug"))
	if err == nil {
		err = s.cat.Report(r.Context(), p.ID, c, r.PathValue("key"), req)
	}
	switch {
	case errors.Is(err, catalog.ErrNoUnit):
		fail(w, http.StatusNotFound, "no such unit in this Course")
	case errors.Is(err, catalog.ErrReport):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, catalog.ErrReportsFull), errors.Is(err, catalog.ErrExamReport):
		fail(w, http.StatusConflict, err.Error())
	case s.catalogErr(w, err):
		w.WriteHeader(http.StatusNoContent)
	}
}

// received is an Attempt at an Exam as the Trainee sees it until sign-off: that it was received, not how it did.
func received(at api.Attempt) api.Attempt {
	return api.Attempt{ID: at.ID, CreatedAt: at.CreatedAt, CourseID: at.CourseID, Results: []api.CheckResult{}, Note: at.Note, GivenBack: at.GivenBack}
}

// progress fills in the XP each Range Unit of the Courses earned p: XP is earned once per unit, whatever the version.
// A unit p earned XP for shows that XP once satisfied on this version, and none while not, as it can earn no more.
// Whether and when a unit and the Course are passed is the catalog's one standing.
func (s *Server) progress(w http.ResponseWriter, r *http.Request, p identity.Person, cs []*api.LearnCourse) bool {
	passes, err := s.ranges.Passes(r.Context(), p.ID)
	if err != nil {
		s.internal(w, err)
		return false
	}
	for _, c := range cs {
		for i, u := range c.Units {
			xp, ok := passes[c.Slug][u.Key]
			if u.Kind != catalog.KindRange || u.MoveOn == catalog.MoveOnNotApplicable || !ok {
				continue
			}
			earned := 0
			if u.PassedAt != nil {
				earned = xp
			}
			c.XP += earned - u.XP
			c.Units[i].XP = earned
		}
	}
	return true
}

// auOutcomes is what the person's publisher AUs of a Course reported, read as they ask.
func (s *Server) auOutcomes(r *http.Request, p identity.Person) (any, error) {
	return s.cat.Outcomes(r.Context(), s.viewer(p), r.PathValue("slug"))
}

// launchUnit launches a Range Unit's Range: its Blueprint's Approved version, through the one launch path.
func (s *Server) launchUnit(w http.ResponseWriter, r *http.Request, p identity.Person) {
	slug, key := r.PathValue("slug"), r.PathValue("key")
	c, err := s.cat.LearnCourse(r.Context(), s.viewer(p), slug)
	if !s.catalogErr(w, err) {
		return
	}
	// The Course and Blueprint versions the page previewed: a launch of another is refused before any Range is asked
	// for, as an AU's is. The launch below takes the Blueprint by that ID, so what launches is what was compared.
	var req api.RangeUnitLaunchRequest
	if !decode(w, r, &req) {
		return
	}
	switch {
	case req.Version == 0:
		fail(w, http.StatusBadRequest, "version is the Course version the page shows")
		return
	case req.Version != c.ID:
		s.catalogErr(w, catalog.ChangedError{})
		return
	}
	i := slices.IndexFunc(c.Units, func(u api.LearnUnit) bool { return u.Kind == catalog.KindRange && u.Key == key })
	if i >= 0 && c.Units[i].Blueprint != nil {
		switch req.Blueprint {
		case 0:
			fail(w, http.StatusBadRequest, "blueprint is the Range design version the page shows")
			return
		case c.Units[i].Blueprint.ID:
		default:
			s.catalogErr(w, catalog.ChangedError{})
			return
		}
	}
	switch {
	case c.Exam != nil && c.Exam.Blocked != "":
		fail(w, http.StatusConflict, c.Exam.Blocked)
		return
	case i < 0:
		fail(w, http.StatusNotFound, "no such Range Unit in this Course")
		return
	case c.Units[i].Blocked != "":
		fail(w, http.StatusConflict, c.Units[i].Blocked)
		return
	}
	unit, err := s.cat.RangeUnit(r.Context(), c.ID, key)
	if err != nil {
		s.internal(w, err)
		return
	}
	// Membership, the window or the version may have changed while the launch checked Ludus or waited for limits.
	recheck := func(ctx context.Context) error {
		v, err := s.who(r)(ctx)
		if err != nil {
			return err
		}
		now, err := s.cat.LearnCourse(ctx, v, slug)
		if err != nil {
			return err
		}
		if now.ID != c.ID || catalog.SittingOf(&now) != catalog.SittingOf(&c) || i >= len(now.Units) || now.Units[i].Key != key {
			return catalog.ChangedError{}
		}
		u := now.Units[i]
		if u.Blocked != "" {
			return ranges.UnitError(u.Blocked)
		}
		if u.Blueprint == nil || u.Blueprint.ID != req.Blueprint {
			return catalog.ChangedError{}
		}
		if p.LmsID.Valid {
			if err := s.lms.Room(ctx, p); err != nil {
				return ranges.UnitError(err.Error())
			}
		}
		return nil
	}
	rg, err := s.ranges.Launch(r.Context(), p, req.Blueprint, "", ranges.Unit{Course: slug, Key: key, CourseID: c.ID,
		Sitting: catalog.SittingOf(&c), Checks: unit.Checks, Exam: c.Style == "exam", Recheck: recheck})
	if s.launchErr(w, err) {
		s.audit(r, "range.launch", p.Email, "range", rg.ID, "blueprint", rg.Blueprint, "version", rg.BlueprintVersion, "course", slug, "unit", key, "course_version", c.Version)
		reply(w, http.StatusAccepted, rg)
	}
}
