package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// The retained records: what removing a person would take, and the Admin's exports. Every export page is
// audited, the identity map under its own action.

// personImpact is what removing a person would take with it, for the Admin to read before a Delete, and what erasing them
// would leave.
func (s *Server) personImpact(w http.ResponseWriter, r *http.Request, _ identity.Person, id int64) {
	n, held, err := s.ranges.Impact(r.Context(), id)
	var made db.PersonMadeRow
	var waits string
	if err == nil {
		made, waits, err = s.ranges.EraseLeaves(r.Context(), id)
	}
	if errors.Is(err, ranges.ErrNoPerson) {
		fail(w, http.StatusNotFound, err.Error())
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	reply(w, http.StatusOK, api.PersonImpact{Attempts: int(n.Attempts), ExamRecords: int(n.ExamRecords), Reviews: int(n.Reviews),
		Registrations: int(n.Registrations), Launches: int(n.Launches), Actor: n.Actor, Held: append([]string{}, held...), Retained: len(held) > 0,
		Revisions: int(made.Revisions), Releases: int(made.Releases), Assignments: int(made.Assignments), SignOffs: int(made.SignOffs), EraseWaits: waits})
}

// recordFilters reads an export's filters: person and version are IDs, course a slug, since and until RFC 3339 times
// with since before until. limit is at most max.
func recordFilters(r *http.Request, max int) (api.RecordFilters, int, error) {
	var f api.RecordFilters
	q := r.URL.Query()
	for k := range q {
		switch k {
		case "person", "course", "version", "since", "until", "limit", "after":
		default:
			return f, 0, fmt.Errorf("%s is not a filter of this export", k)
		}
		if len(q[k]) != 1 || len(q.Get(k)) > maxFilter {
			return f, 0, fmt.Errorf("give %s once, at most %d bytes", k, maxFilter)
		}
	}
	id := func(name string) (int64, error) {
		v := q.Get(name)
		if v == "" {
			return 0, nil
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("%s is an ID", name)
		}
		return n, nil
	}
	var err error
	if f.Person, err = id("person"); err != nil {
		return f, 0, err
	}
	if f.Version, err = id("version"); err != nil {
		return f, 0, err
	}
	f.Course = q.Get("course")
	for name, t := range map[string]**time.Time{"since": &f.Since, "until": &f.Until} {
		if v := q.Get(name); v != "" {
			at, err := time.Parse(time.RFC3339Nano, v)
			if err != nil {
				return f, 0, fmt.Errorf("%s is an RFC 3339 time", name)
			}
			at = at.UTC()
			*t = &at
		}
	}
	if f.Since != nil && f.Until != nil && !f.Since.Before(*f.Until) {
		return f, 0, errors.New("since is before until")
	}
	limit := 0
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > max {
			return f, 0, fmt.Errorf("limit is 1 to %d", max)
		}
	}
	return f, limit, nil
}

// exportErr answers a failed export.
func (s *Server) exportErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, catalog.ErrBadExport):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, catalog.ErrNoExport):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, catalog.ErrNoMember):
		fail(w, http.StatusNotFound, "no such person")
	case errors.Is(err, catalog.ErrNoCourse):
		fail(w, http.StatusNotFound, "no such Course version")
	default:
		s.internal(w, err)
	}
}

// startExport starts a results or statements export, for Admins: every item it gives is fixed now.
func (s *Server) startExport(w http.ResponseWriter, r *http.Request, p identity.Person) {
	var in api.RecordExportRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "give an export as {kind, filters: {person, course, version, since, until}}")
		return
	}
	f := in.Filters
	var err error
	switch {
	case in.Kind != "results" && in.Kind != "statements":
		err = errors.New("an export is of results or statements")
	case f.Person < 0 || f.Version < 0:
		err = errors.New("person and version are IDs")
	case len(f.Course) > maxFilter:
		err = fmt.Errorf("course is at most %d bytes", maxFilter)
	case f.Since != nil && f.Until != nil && !f.Since.Before(*f.Until):
		err = errors.New("since is before until")
	case in.Kind == "statements" && f.Course != "":
		err = errors.New("name a version, not a Course, in a statements export")
	case in.Kind == "statements" && f.Person == 0:
		err = errors.New("a statements export is of one person: give person")
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, t := range []**time.Time{&f.Since, &f.Until} {
		if *t != nil {
			u := (*t).UTC()
			*t = &u
		}
	}
	out, err := s.cat.StartExport(r.Context(), in.Kind, f)
	s.audit(r, "records.export_"+in.Kind, p.Email, "person_id", exportTarget(f.Person), "version", f.Version, "export", out.ID, "outcome", exportOutcome(err))
	if err != nil {
		s.exportErr(w, err)
		return
	}
	reply(w, http.StatusCreated, out)
}

// exportPage is a page of an export an Admin started, the same page every time it is asked.
func (s *Server) exportPage(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusNotFound, catalog.ErrNoExport.Error())
		return
	}
	q := r.URL.Query()
	for k := range q {
		if (k != "after" && k != "limit") || len(q[k]) != 1 {
			fail(w, http.StatusBadRequest, "a page takes after and limit, once each")
			return
		}
	}
	after, limit := 0, 0
	if v := q.Get("after"); v != "" {
		if after, err = strconv.Atoi(v); err != nil || after < 0 {
			fail(w, http.StatusBadRequest, "after is the next of an earlier page")
			return
		}
	}
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > catalog.MaxExportRows {
			fail(w, http.StatusBadRequest, fmt.Sprintf("limit is 1 to %d", catalog.MaxExportRows))
			return
		}
	}
	out, err := s.cat.ExportPage(r.Context(), id, after, limit)
	s.audit(r, "records.export_read", p.Email, "export", id, "after", after, "outcome", exportOutcome(err))
	if err != nil {
		s.exportErr(w, err)
		return
	}
	reply(w, http.StatusOK, out)
}

// exports are the exports an Admin can still read.
func (s *Server) exports(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.Exports(r.Context())
}

// exportFile is a whole export as one file, an item to a line. What fails halfway breaks the answer off, so that a browser
// says so and keeps no half a file.
func (s *Server) exportFile(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	begun := false
	err := s.cat.ExportFile(r.Context(), id, func(x api.RecordExport) {
		s.audit(r, "records.export_read", p.Email, "export", id)
		begun = true
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="guildhall-%s-%d.jsonl"`, x.Kind, x.ID))
		w.Header().Set("Cache-Control", "no-store")
	}, func(lines string) error {
		_, err := io.WriteString(w, lines)
		return err
	})
	switch {
	case err == nil:
	case begun:
		s.log.Warn("an export's download stopped", "export", id, "err", diagnosticKind(err))
		panic(http.ErrAbortHandler)
	default:
		s.audit(r, "records.export_read", p.Email, "export", id, "outcome", exportOutcome(err))
		s.exportErr(w, err)
	}
}

// exportActors is a page of the identity map, for Admins, under its own audit action.
func (s *Server) exportActors(w http.ResponseWriter, r *http.Request, p identity.Person) {
	f, limit, err := recordFilters(r, catalog.MaxExportPeople)
	if err == nil && (f.Course != "" || f.Version != 0 || f.Since != nil || f.Until != nil) {
		err = errors.New("the identity map takes person, limit and after only")
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := s.cat.ActorMap(r.Context(), f.Person, limit, r.URL.Query().Get("after"))
	s.audit(r, "records.export_actors", p.Email, "person_id", exportTarget(f.Person), "outcome", exportOutcome(err))
	if err != nil {
		s.exportErr(w, err)
		return
	}
	reply(w, http.StatusOK, out)
}

func exportOutcome(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, catalog.ErrBadExport), errors.Is(err, catalog.ErrNoMember), errors.Is(err, catalog.ErrNoCourse), errors.Is(err, catalog.ErrNoExport):
		return "denied"
	}
	return "failed"
}

// exportTarget is the person an export is of, for its audit line: all when it names none.
func exportTarget(person int64) string {
	if person == 0 {
		return "all"
	}
	return strconv.FormatInt(person, 10)
}
