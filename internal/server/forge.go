package server

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"time"

	guildhall "github.com/Bochlab/guildhall"
	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
	"github.com/Bochlab/guildhall/internal/source"
)

// keyRoutes are the only routes an API key for the Forge opens, whatever its person may do: work on drafts, their Check,
// the test run of a release nobody approved yet, and Scenarios. Everything else takes a signed-in person or a key of another kind. A
// route added later is on one of these lists, or on that of rights_test.go which says why no program needs it.
var keyRoutes = []string{
	"/mcp", // whose tools send their requests through here again, one route each (mcp.go)
	"GET /api/me",
	"GET /api/forge",
	"GET /api/forge/instructions",
	"GET /api/forge/skills",
	"GET /api/forge/skills/{name}",
	"POST /api/forge/projects",
	"POST /api/forge/archives",
	"GET /api/forge/projects/{id}",
	"GET /api/forge/projects/{id}/revisions",
	"GET /api/forge/projects/{id}/files/{revision}/{path...}",
	"GET /api/forge/projects/{id}/compare",
	"POST /api/forge/projects/{id}/save",
	"POST /api/forge/projects/{id}/restore",
	"POST /api/forge/projects/{id}/release",
	"GET /api/forge/releases/{id}",
	"GET /api/forge/projects/{id}/progress",
	"POST /api/forge/releases/{id}/test",
	"POST /api/forge/tests/{id}/solved",
	"POST /api/forge/ranges/{id}/destroy",
	"GET /api/forge/scenarios",
	"GET /api/forge/scenarios/choices",
	"POST /api/forge/scenarios",
}

// orgLookRoutes are what a key of somebody who only belongs to an Organization opens: what everybody in it reads.
// orgKeyRoutes are what a key for the Organizations its person runs opens besides, and orgEditRoutes what one that may change them opens
// besides. A person alone says who holds power and lets people in: Owners, trainers, answers to requests, signatures, certifications, an approved Skillbook, invitations.
var (
	orgLookRoutes = []string{
		"/mcp",
		"GET /api/me",
		"GET /api/org/chart",
		"GET /api/org/people/{id}/profile",
		"GET /api/work-roles/{id}/holders/page",
		"GET /api/work-roles/{id}/skillbook",
		"GET /api/work-roles/{id}/skillbook/{number}",
		"GET /api/org/{id}/readiness",
	}
	orgKeyRoutes = []string{
		"GET /api/org",
		"GET /api/org/{id}",
		"GET /api/org/{id}/people/page",
		"GET /api/work-roles/{id}",
		"GET /api/work-roles/{id}/people/{person}",
		"GET /api/work-roles/{id}/people/{person}/way",
		"GET /api/org/choices",
		"GET /api/org/{id}/standings/page",
		"GET /api/org/{id}/standings/file",
	}
	orgEditRoutes = []string{
		"GET /api/org/{id}/accounts",
		"POST /api/org/{id}",
		"POST /api/org/{id}/teams",
		"POST /api/org/{id}/levels",
		"POST /api/org/{id}/roles",
		"POST /api/org/{id}/people",
		"POST /api/work-roles/{id}",
		"POST /api/work-roles/{id}/pipeline",
		"POST /api/work-roles/{id}/skillbook/changes",
		"POST /api/org/{id}/targets",
	}
)

// settingsRoutes are what a key for Guildhall's settings opens, which an Admin has: to read them all, and to change what is
// no limit of the server and no right of anybody.
var settingsRoutes = []string{
	"/mcp",
	"GET /api/me",
	"GET /api/settings",
	"POST /api/settings/watchers",
}

// opened reports whether a key that opens what reaches the route.
func opened(what, route string) bool {
	switch what {
	case identity.OpensForge:
		return slices.Contains(keyRoutes, route)
	case identity.OpensOrgEdit:
		return slices.Contains(orgEditRoutes, route) || opened(identity.OpensOrg, route)
	case identity.OpensOrg:
		return slices.Contains(orgKeyRoutes, route) || opened(identity.OpensOrgLook, route)
	case identity.OpensOrgLook:
		return slices.Contains(orgLookRoutes, route)
	case identity.OpensSettings:
		return slices.Contains(settingsRoutes, route)
	}
	return false
}

type keyLogin struct{}

// byKeyNow is the login of a request with an API key, and what the key opens.
type byKeyNow struct {
	identity.Login
	key, opens string
}

// routes is a handler that says which route a request takes.
type routes interface {
	http.Handler
	Handler(*http.Request) (http.Handler, string)
}

// withKeys lets a request with an API key through to the routes it opens, as the key's person.
func (s *Server) withKeys(mux routes) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !strings.HasPrefix(key, identity.KeyPrefix) {
			mux.ServeHTTP(w, r)
			return
		}
		l, opens, err := s.id.ByKey(r.Context(), key)
		if errors.Is(err, identity.ErrNoKey) {
			fail(w, http.StatusUnauthorized, err.Error())
			return
		} else if err != nil {
			s.internal(w, err)
			return
		}
		if _, pattern := mux.Handler(r); !opened(opens, pattern) {
			s.audit(r, "access.denied", l.Email+" (API key)", "route", pattern)
			fail(w, http.StatusForbidden, "an API key cannot do this: sign in to Guildhall")
			return
		}
		r.Header.Del("Cookie") // the key says who asks, and nothing else does
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyLogin{}, byKeyNow{l, key, opens})))
	})
}

func keyed(r *http.Request) (byKeyNow, bool) {
	k, ok := r.Context().Value(keyLogin{}).(byKeyNow)
	return k, ok
}

func byKey(r *http.Request) bool {
	_, ok := keyed(r)
	return ok
}

// maker is how every audit line of request r names actor: with a key, that too.
func maker(r *http.Request, actor string) string {
	if byKey(r) && actor != "" {
		return actor + " (API key)"
	}
	return actor
}

// releaseForKey is forKey for a release. It leaves out who may approve it too: that is for the page.
func releaseForKey(r *http.Request, x *api.Release) {
	forKey(r, x.Tests)
	if byKey(r) {
		x.Approvers = []string{}
	}
}

// forKey takes from test runs the secrets Guildhall wrote on their Ranges, when a key asks: they are for whoever reads
// them there. The person sees them on the page.
func forKey(r *http.Request, tests []api.TestRun) {
	if !byKey(r) {
		return
	}
	for _, t := range tests {
		for _, results := range [][]api.CheckResult{t.Untouched, t.Solved} {
			for i := range results {
				results[i].Expected = ""
			}
		}
	}
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func number(s string) int32 {
	n, _ := strconv.ParseInt(s, 10, 32)
	return int32(n)
}

// forgeErr writes the reply for a failed Forge action and reports whether err was nil.
func (s *Server) forgeErr(w http.ResponseWriter, r *http.Request, p identity.Person, err error) bool {
	var no *catalog.RefusedError
	var key *source.HostKeyError
	var moved *catalog.MovedError
	var code *catalog.HostCodeError
	switch {
	case err == nil:
		return true
	case errors.As(err, &key):
		reply(w, http.StatusConflict, map[string]string{"error": sentence(err), "code": "host_key", "hostKey": key.Fingerprint})
	case errors.As(err, &code):
		reply(w, http.StatusConflict, api.HostCode{Error: err.Error(), Code: "host_code", Digest: code.Digest, Installs: code.Installs})
	case errors.As(err, &moved):
		reply(w, http.StatusConflict, api.Error{Error: err.Error(), Code: "moved", Moved: moved.Over})
	case errors.As(err, &no) && no.Forbidden, errors.Is(err, ranges.ErrOthersTest):
		s.forbid(w, r, p, sentence(err))
	case errors.As(err, &no), errors.Is(err, catalog.ErrLinked), errors.Is(err, catalog.ErrOtherDigest), errors.Is(err, ranges.ErrNoTestRun):
		fail(w, http.StatusConflict, sentence(err))
	case errors.Is(err, catalog.ErrNoProject), errors.Is(err, catalog.ErrNoRevision), errors.Is(err, catalog.ErrNoRelease), errors.Is(err, catalog.ErrNoSource), errors.Is(err, catalog.ErrNoUnit):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, catalog.ErrNote), errors.Is(err, catalog.ErrComment):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		return s.catalogErr(w, err)
	}
	return false
}

func (s *Server) forge(w http.ResponseWriter, r *http.Request, p identity.Person) {
	ps, err1 := s.projects(r.Context(), p)
	src, err2 := s.cat.Sources(r.Context())
	st, err3 := s.ranges.Settings(r.Context())
	if s.forgeErr(w, r, p, errors.Join(err1, err2, err3)) {
		reply(w, http.StatusOK, api.Forge{Projects: ps, Sources: src, SecondPerson: *st.SecondPerson})
	}
}

// projects lists every project for p.
func (s *Server) projects(ctx context.Context, p identity.Person) ([]api.Project, error) {
	set, err := s.ranges.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return s.cat.Projects(ctx, p, *set.SecondPerson)
}

// wrongAnswers is what people answered wrongly to a Course's questions, without who, for its Author.
func (s *Server) wrongAnswers(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.WrongAnswers(r.Context(), pathID(r))
}

// learnerReports is what learners reported on a Course, without who, for its Author.
func (s *Server) learnerReports(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.Reports(r.Context(), pathID(r))
}

func (s *Server) closeReport(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ReportClose) {
	report, _ := strconv.ParseInt(r.PathValue("report"), 10, 64)
	err := s.cat.CloseReport(r.Context(), p.Email, pathID(r), report, req.Reason)
	switch {
	case errors.Is(err, catalog.ErrReportReason):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, catalog.ErrNoReport):
		fail(w, http.StatusConflict, err.Error())
	case s.forgeErr(w, r, p, err):
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) answerComment(w http.ResponseWriter, r *http.Request, p identity.Person, req api.CommentAnswer) {
	comment, _ := strconv.ParseInt(r.PathValue("comment"), 10, 64)
	if s.forgeErr(w, r, p, s.cat.AnswerComment(r.Context(), p.Email, pathID(r), comment, req)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// forgeInstructions is what an AI agent reads before it writes content for this Guildhall.
func (s *Server) forgeInstructions(w http.ResponseWriter, r *http.Request, p identity.Person) {
	text, err := s.cat.Instructions(r.Context(), s.ranges.Reserved())
	if s.forgeErr(w, r, p, err) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		io.WriteString(w, text)
	}
}

// forgeSkills are the skills as a ZIP, to unpack where an agent looks for its own.
func (s *Server) forgeSkills(w http.ResponseWriter, r *http.Request, p identity.Person) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	err := z.AddFS(skills)
	if s.forgeErr(w, r, p, cmp.Or(err, z.Close())) {
		attachment(w, "application/zip", "guildhall-skills.zip")
		w.Write(buf.Bytes())
	}
}

// forgeSkill is the text of one skill.
func (s *Server) forgeSkill(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	b, err := fs.ReadFile(skills, r.PathValue("name")+"/SKILL.md")
	if err != nil {
		fail(w, http.StatusNotFound, "no such skill")
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Write(b)
}

// skills holds a folder for each skill.
var skills = func() fs.FS {
	dir, err := fs.Sub(guildhall.Skills, "starter/.agents/skills")
	if err != nil {
		panic(err) // it is part of the program
	}
	return dir
}()

func (s *Server) createProject(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ProjectCreate) {
	out, err := s.cat.Create(r.Context(), p, req, byKey(r))
	if s.forgeErr(w, r, p, err) {
		s.audit(r, "forge.save", p.Email, "project", out.ProjectID, "revision", out.Revision)
		reply(w, http.StatusCreated, out)
	}
}

// smallBody is what a request may hold without a slot for imports.
const smallBody = 1 << 20

// importSlot takes one of the slots for what holds many files in memory, or answers that all are taken.
func (s *Server) importSlot(w http.ResponseWriter) (release func(), ok bool) {
	return slot(w, s.imports)
}

// slot takes one of slots, or answers that all are taken. A client that sends its body slowly gives it back after five
// minutes.
func slot(w http.ResponseWriter, slots chan struct{}) (release func(), ok bool) {
	select {
	case slots <- struct{}{}:
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(5 * time.Minute))
		before := allocated()
		return func() {
			<-slots
			if allocated()-before >= largeUse {
				go debug.FreeOSMemory() // Go would keep hundreds of MB for later
			}
		}, true
	default:
		tryAgain(w, "Guildhall is busy reading other files. Try again in a minute.")
		return nil, false
	}
}

// largeUse is how much is allocated while a slot is taken before its memory is given back at once. Doing so reads all
// memory in use, which was half of the work of the server's tests when each small save did it.
const largeUse = 32 << 20

// allocated counts the bytes that Guildhall ever took for its objects.
func allocated() uint64 {
	m := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}}
	metrics.Read(m)
	return m[0].Value.Uint64()
}

// importArchive saves the projects in the archive that is the request's body, each on top of the revision the query
// names for its folder (base=courses/<name>@<revision>, once for each project that is here already).
func (s *Server) importArchive(w http.ResponseWriter, r *http.Request, p identity.Person) {
	base := map[string]int32{}
	for _, b := range r.URL.Query()["base"] {
		folder, n, ok := strings.Cut(b, "@")
		if base[folder] = number(n); !ok || base[folder] < 1 {
			fail(w, http.StatusBadRequest, "base is <folder>@<revision>, such as courses/first-steps@3")
			return
		}
	}
	release, ok := s.importSlot(w)
	if !ok {
		return
	}
	defer release()
	var raw bytes.Buffer
	if n := r.ContentLength; n > 0 && n <= source.MaxPacked { // the size is known, so it does not grow in steps
		raw.Grow(int(n) + bytes.MinRead)
	}
	if _, err := raw.ReadFrom(http.MaxBytesReader(w, r.Body, source.MaxPacked)); errors.As(err, new(*http.MaxBytesError)) {
		fail(w, http.StatusRequestEntityTooLarge, "an archive may be at most "+strconv.Itoa(source.MaxPacked>>20)+" MB")
		return
	} else if err != nil {
		fail(w, http.StatusRequestTimeout, "the archive did not arrive whole: upload it again")
		return
	}
	files, left, err := source.Archive(raw.Bytes())
	raw = bytes.Buffer{} // its memory is needed for what comes next
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, sentence(err))
		return
	}
	out, err := s.cat.Import(r.Context(), p, files, "Uploaded an archive", left, base, byKey(r))
	if s.forgeErr(w, r, p, err) {
		s.auditImport(r, p, out)
		reply(w, http.StatusOK, out)
	}
}

// readyMade is the content that comes with this version of Guildhall, and where it stands here.
func (s *Server) readyMade(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.ReadyMade(r.Context())
}

func (s *Server) readyBanner(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	slug := r.PathValue("slug")
	if strings.ContainsAny(slug, "/.") {
		http.NotFound(w, r)
		return
	}
	data, err := guildhall.Starter.ReadFile("starter/courses/" + slug + "/banner.png")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(data)
}

func (s *Server) publishReadyCourses(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ReadySelection) {
	if len(req.Courses) == 0 {
		fail(w, http.StatusConflict, "Choose at least one Course.")
		return
	}
	s.publishPlan(w, r, p, req)
}

// publishReadyMade publishes what is ready of it. It takes no content from the page, only the digest of what that showed.
func (s *Server) publishReadyMade(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ReadyPublish) {
	s.publishPlan(w, r, p, api.ReadySelection{Digest: req.Digest})
}

func (s *Server) publishPlan(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ReadySelection) {
	pressed := false
	err := s.cat.PublishReadyMade(r.Context(), p, req.Digest, req.Courses, func(step, slug string, rel db.Release, done []catalog.Installation) {
		if !pressed {
			pressed = true
			s.audit(r, "forge.ready_made", p.Email, "digest", req.Digest)
		}
		for _, d := range done {
			s.auditInstall(r, p, d)
		}
		switch step {
		case "save":
			s.audit(r, "forge.save", p.Email, "project", rel.ProjectID, "revision", rel.Revision)
		case "public":
			s.audit(r, "catalog.course_visibility", p.Email, "slug", slug, "public", true)
		default:
			s.auditRelease(r, p, step, rel)
		}
	})
	if s.forgeErr(w, r, p, err) {
		s.replyReadyMade(w, r, p)
	}
}

// buildReadyMade has Ludus build the templates that content waits for.
func (s *Server) buildReadyMade(w http.ResponseWriter, r *http.Request, p identity.Person) {
	started, err := s.cat.BuildReadyMade(r.Context())
	for _, name := range started {
		s.audit(r, "catalog.build_ready_made", p.Email, "name", name)
	}
	if s.forgeErr(w, r, p, err) {
		s.replyReadyMade(w, r, p)
	}
}

func (s *Server) replyReadyMade(w http.ResponseWriter, r *http.Request, p identity.Person) {
	out, err := s.cat.ReadyMade(r.Context())
	if s.forgeErr(w, r, p, err) {
		reply(w, http.StatusOK, out)
	}
}

// auditRelease writes the audit lines of one step of a release.
func (s *Server) auditRelease(r *http.Request, p identity.Person, step string, rel db.Release) {
	s.audit(r, "forge."+step, p.Email, "release", rel.ID, "project", rel.ProjectID, "number", rel.Number, "digest", rel.Digest)
	if step == "approve" && rel.Reason != "" {
		s.audit(r, "forge.approve_untested", p.Email, "release", rel.ID, "reason", rel.Reason)
	}
}

func (s *Server) auditImport(r *http.Request, p identity.Person, out []api.Imported) {
	for _, x := range out {
		if x.New {
			s.audit(r, "forge.save", p.Email, "project", x.ProjectID, "revision", x.Revision)
		}
	}
}

func (s *Server) project(w http.ResponseWriter, r *http.Request, p identity.Person) {
	out, err := s.cat.Project(r.Context(), p, pathID(r))
	if s.forgeErr(w, r, p, err) {
		for i := range out.Releases {
			releaseForKey(r, &out.Releases[i])
		}
		if byKey(r) {
			out.Approvers = []string{}
		}
		reply(w, http.StatusOK, out)
	}
}

func (s *Server) revisions(w http.ResponseWriter, r *http.Request, p identity.Person) {
	out, err := s.cat.Revisions(r.Context(), pathID(r), number(r.URL.Query().Get("below")))
	if s.forgeErr(w, r, p, err) {
		reply(w, http.StatusOK, out)
	}
}

// templates names what a Range design may use for its VMs.
func (s *Server) templates(w http.ResponseWriter, r *http.Request, p identity.Person) {
	out, err := s.cat.Templates(r.Context())
	if s.forgeErr(w, r, p, err) {
		reply(w, http.StatusOK, map[string][]api.LudusTemplate{"templates": out})
	}
}

// configSchema is what the editor of a range config marks mistakes by.
func (s *Server) configSchema(w http.ResponseWriter, r *http.Request, p identity.Person) {
	out, err := s.cat.ConfigSchema(r.Context())
	if s.forgeErr(w, r, p, err) {
		reply(w, http.StatusOK, out)
	}
}

// projectFile serves a file of a revision, never to be run: an image as one, anything else as plain bytes.
func (s *Server) projectFile(w http.ResponseWriter, r *http.Request, p identity.Person) {
	b, err := s.cat.ProjectFile(r.Context(), pathID(r), number(r.PathValue("revision")), r.PathValue("path"))
	if s.forgeErr(w, r, p, err) {
		ct, _, _ := strings.Cut(http.DetectContentType(b), ";")
		if !slices.Contains(catalog.ImageTypes, ct) {
			ct = "application/octet-stream"
		}
		serveInert(w, r, ct, b)
	}
}

func (s *Server) compareProject(w http.ResponseWriter, r *http.Request, p identity.Person) {
	q := r.URL.Query()
	out, err := s.cat.Compare(r.Context(), pathID(r), number(q.Get("from")), number(q.Get("to")))
	if s.forgeErr(w, r, p, err) {
		reply(w, http.StatusOK, out)
	}
}

func (s *Server) saveProject(w http.ResponseWriter, r *http.Request, p identity.Person) {
	limit := int64(smallBody)
	if r.ContentLength < 0 || r.ContentLength > smallBody {
		release, ok := s.importSlot(w)
		if !ok {
			return
		}
		defer release()
		limit = 2 * source.MaxFile // base64 grows a file by a third
	}
	var req api.ProjectSave
	if !decodeUpTo(w, r, &req, limit) {
		return
	}
	n, err := s.cat.Save(r.Context(), p, pathID(r), req, byKey(r))
	if s.forgeErr(w, r, p, err) {
		s.audit(r, "forge.save", p.Email, "project", pathID(r), "revision", n)
		reply(w, http.StatusOK, api.ProjectRevision{Revision: n})
	}
}

func (s *Server) restoreProject(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ProjectRevision) {
	n, err := s.cat.Restore(r.Context(), p, pathID(r), req.Revision, req.Base, byKey(r))
	if s.forgeErr(w, r, p, err) {
		s.audit(r, "forge.save", p.Email, "project", pathID(r), "revision", n, "restored", req.Revision)
		reply(w, http.StatusOK, api.ProjectRevision{Revision: n})
	}
}

// clearRevisions deletes the revisions before the newest that nothing needs any more.
func (s *Server) clearRevisions(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ProjectRevision) {
	out, err := s.cat.ClearRevisions(r.Context(), pathID(r), req.Base)
	if out.Revisions > 0 { // also when it stopped on the way
		s.audit(r, "forge.clear", p.Email, "project", pathID(r), "revisions", out.Revisions, "bytes", out.Bytes)
	}
	if s.forgeErr(w, r, p, err) {
		reply(w, http.StatusOK, out)
	}
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request, p identity.Person) {
	if s.forgeErr(w, r, p, s.cat.DeleteProject(r.Context(), p, pathID(r))) {
		s.audit(r, "forge.delete", p.Email, "project", pathID(r))
		w.WriteHeader(http.StatusNoContent)
	}
}

// makeRelease fixes the newest revision as a release, to test it and to send it to review.
func (s *Server) makeRelease(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ProjectRevision) {
	rel, err := s.cat.Freeze(r.Context(), p, pathID(r), req.Base, byKey(r))
	if s.forgeErr(w, r, p, err) {
		s.auditRelease(r, p, "release", rel)
		s.replyRelease(w, r, p, rel.ID)
	}
}

func (s *Server) replyRelease(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	out, err := s.cat.Release(r.Context(), p, id)
	if s.forgeErr(w, r, p, err) {
		releaseForKey(r, &out)
		reply(w, http.StatusOK, out)
	}
}

func (s *Server) release(w http.ResponseWriter, r *http.Request, p identity.Person) {
	s.replyRelease(w, r, p, pathID(r))
}

func (s *Server) projectProgress(w http.ResponseWriter, r *http.Request, p identity.Person) {
	out, err := s.cat.Progress(r.Context(), p, pathID(r))
	if s.forgeErr(w, r, p, err) {
		forKey(r, out.Tests)
		reply(w, http.StatusOK, out)
	}
}

// testRelease launches a test run on a real Range, as a Range of the person asking.
func (s *Server) testRelease(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ReleaseTest) {
	id := pathID(r)
	b, u, err := s.cat.TestOf(r.Context(), id, req.Unit)
	if !s.forgeErr(w, r, p, err) {
		return
	}
	done, err := s.cat.TestTemplates(r.Context(), id)
	for _, d := range done {
		s.auditInstall(r, p, d)
	}
	if !s.forgeErr(w, r, p, err) {
		return
	}
	rg, err := s.ranges.Launch(r.Context(), p, b, req.Workstation, ranges.Unit{Release: id, Key: u.Key, Checks: u.Checks,
		Recheck: func(ctx context.Context) error { _, _, err := s.cat.TestOf(ctx, id, req.Unit); return err }})
	if errors.As(err, new(*catalog.RefusedError)) {
		s.forgeErr(w, r, p, err)
	} else if s.launchErr(w, err) {
		s.audit(r, "forge.test", p.Email, "release", id, "unit", req.Unit, "range", rg.ID)
		reply(w, http.StatusAccepted, rg)
	}
}

// destroyTestRange is destroyRange for the Ranges of the person's own test runs and no other, so a key may ask too.
func (s *Server) destroyTestRange(w http.ResponseWriter, r *http.Request, p identity.Person) {
	if mine, err := s.ranges.OwnTest(r.Context(), p, pathID(r)); err != nil {
		s.internal(w, err)
	} else if !mine {
		s.audit(r, "range.destroy_refused", p.Email, "range", pathID(r))
		fail(w, http.StatusNotFound, ranges.ErrNotFound.Error())
	} else {
		s.destroyRange(w, r, p)
	}
}

func (s *Server) testSolved(w http.ResponseWriter, r *http.Request, p identity.Person, req api.SubmitRequest) {
	if s.forgeErr(w, r, p, s.ranges.Solved(r.Context(), p, pathID(r), req.Answers)) {
		s.audit(r, "forge.solved", p.Email, "test", pathID(r))
		w.WriteHeader(http.StatusAccepted)
	}
}

// reviewRelease runs one step of a release's review: submit, return, code, approve, or publish, which goes on with an
// approved one.
func (s *Server) reviewRelease(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id, step := pathID(r), r.PathValue("step")
	var note api.ReleaseNote
	var req api.ReleaseApprove
	body := any(&req)
	if step == "submit" || step == "return" {
		body = &note
	}
	if !decode(w, r, body) {
		return
	}
	var rel db.Release
	var done []catalog.Installation
	var err error
	switch step {
	case "submit":
		rel, err = s.cat.Submit(r.Context(), p, id, note)
	case "return":
		rel, err = s.cat.Return(r.Context(), p.Email, id, note)
	case "code":
		rel, done, err = s.cat.LetCode(r.Context(), p, id, req.Digest)
	case "approve":
		rel, done, err = s.cat.Approve(r.Context(), p, id, req)
	case "publish":
		rel, done, err = s.cat.Publish(r.Context(), id)
	default:
		fail(w, http.StatusNotFound, "not found")
		return
	}
	for _, d := range done { // also what was installed before a later one failed
		s.auditInstall(r, p, d)
	}
	now, nerr := s.cat.Release(r.Context(), p, id)
	if err == nil || step == "approve" && rel.ID != 0 { // approved also when it cannot go live yet
		s.auditRelease(r, p, step, rel)
		if err == nil && step == "approve" && req.Public != nil && rel.CourseID.Valid && rel.State == "published" {
			s.audit(r, "catalog.course_visibility", p.Email, "slug", now.Slug, "public", *req.Public)
		}
	}
	if s.forgeErr(w, r, p, errors.Join(err, nerr)) {
		reply(w, http.StatusOK, now)
	}
}

func (s *Server) linkSource(w http.ResponseWriter, r *http.Request, p identity.Person, req api.SourceLink) {
	release, ok := s.importSlot(w)
	if !ok {
		return
	}
	defer release()
	id, out, err := s.cat.Link(r.Context(), p, req)
	if s.forgeErr(w, r, p, err) {
		s.audit(r, "forge.link", p.Email, "source", id)
		s.auditImport(r, p, out)
		reply(w, http.StatusCreated, out)
	}
}

func (s *Server) pullSource(w http.ResponseWriter, r *http.Request, p identity.Person) {
	release, ok := s.importSlot(w)
	if !ok {
		return
	}
	defer release()
	out, err := s.cat.Pull(r.Context(), p, pathID(r))
	if s.forgeErr(w, r, p, err) {
		s.audit(r, "forge.pull", p.Email, "source", pathID(r))
		s.auditImport(r, p, out)
		reply(w, http.StatusOK, out)
	}
}

func (s *Server) unlinkSource(w http.ResponseWriter, r *http.Request, p identity.Person) {
	src, err := s.cat.Unlink(r.Context(), pathID(r))
	if s.forgeErr(w, r, p, err) {
		s.audit(r, "forge.unlink", p.Email, "source", src.ID)
		w.WriteHeader(http.StatusNoContent)
	}
}

func keyOf(k db.ApiKey) api.Key {
	out := api.Key{ID: k.ID, Name: k.Name, Opens: k.Opens, CreatedAt: k.CreatedAt.Time, ExpiresAt: k.ExpiresAt.Time}
	if k.UsedAt.Valid {
		out.UsedAt = &k.UsedAt.Time
	}
	return out
}

func (s *Server) keys(w http.ResponseWriter, r *http.Request, p identity.Person) {
	ks, err := s.id.Keys(r.Context(), p.ID)
	if s.forgeErr(w, r, p, err) {
		out := make([]api.Key, 0, len(ks))
		for _, k := range ks {
			out = append(out, keyOf(k))
		}
		reply(w, http.StatusOK, out)
	}
}

func (s *Server) createKey(w http.ResponseWriter, r *http.Request, p identity.Person, req api.KeyCreate) {
	l, ok := s.asking(w, r)
	if !ok {
		return
	}
	opens := cmp.Or(req.Opens, identity.OpensForge)
	who := map[string]*guard{identity.OpensForge: author, identity.OpensSettings: admin, identity.OpensOrgLook: member}[opens]
	if who == nil {
		who = owner // of any other, NewKey says that there is no such key
	}
	if !who.lets(l) {
		s.forbid(w, r, p, who.refusal)
		return
	}
	key, row, err := s.id.NewKey(r.Context(), p.ID, req.Name, opens, req.Days)
	if errors.Is(err, identity.ErrBadKey) {
		fail(w, http.StatusBadRequest, err.Error())
	} else if s.forgeErr(w, r, p, err) {
		s.audit(r, "key.create", p.Email, "key", row.ID, "opens", row.Opens, "expires", row.ExpiresAt.Time.Format(time.DateOnly))
		out := keyOf(row)
		out.Key = key
		w.Header().Set("Cache-Control", "no-store")
		reply(w, http.StatusCreated, out)
	}
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request, p identity.Person) {
	err := s.id.EndKey(r.Context(), p.ID, pathID(r))
	if errors.Is(err, identity.ErrNoKey) {
		fail(w, http.StatusNotFound, "no such API key")
	} else if s.forgeErr(w, r, p, err) {
		s.audit(r, "key.delete", p.Email, "key", pathID(r))
		w.WriteHeader(http.StatusNoContent)
	}
}

// auditInstall writes the audit lines of one install on Ludus.
func (s *Server) auditInstall(r *http.Request, p identity.Person, done catalog.Installation) {
	d := done.Dependency
	if old := done.Removed; old != nil && !done.Installed { // Ludus deleted the working template, then the install failed
		s.audit(r, "catalog.remove_template", p.Email, "dependency", old.ID, "name", old.Name, "version", old.Version, "affects", done.Affects, "replaced_by", d.ID)
	}
	if done.Installed { // also when the template's build then failed: the server changed
		s.audit(r, "catalog.install_dependency", p.Email, "dependency", d.ID, "kind", d.Kind, "name", d.Name, "version", d.Version, "affects", done.Affects, "adopted", done.Adopted)
	}
}
