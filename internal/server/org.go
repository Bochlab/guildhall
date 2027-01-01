package server

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/clock"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/org"
)

// asker reads the login of r whenever a write asks who does it.
func (s *Server) asker(r *http.Request) org.Asker {
	if k, ok := keyed(r); ok {
		return func(ctx context.Context) (identity.Login, error) {
			l, _, err := s.id.ByKey(ctx, k.key)
			return l, err
		}
	}
	return func(ctx context.Context) (identity.Login, error) { return s.id.Session(ctx, loginToken(r)) }
}

// reach is what whoever asks may do in the Organizations now, or writes the error reply.
func (s *Server) reach(w http.ResponseWriter, r *http.Request) (org.Reach, bool) {
	l, err := s.session(r)
	if err == nil {
		var reach org.Reach
		if reach, err = s.orgs.Reach(r.Context(), l); err == nil {
			return reach, true
		}
	}
	s.orgErr(w, r, l.Person, err)
	return org.Reach{}, false
}

// onReach is a handler that only reads, of what whoever asks may see of the Organizations.
func (s *Server) onReach(get func(*http.Request, org.Reach) (any, error)) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		reach, ok := s.reach(w, r)
		if !ok {
			return
		}
		v, err := get(r, reach)
		if s.orgErr(w, r, p, err) {
			reply(w, http.StatusOK, v)
		}
	}
}

// orgErr writes the reply for what cannot be done in an Organization and reports whether err was nil.
func (s *Server) orgErr(w http.ResponseWriter, r *http.Request, p identity.Person, err error) bool {
	var bad *org.TextError
	switch {
	case err == nil:
		return true
	case errors.Is(err, identity.ErrNoSession), errors.Is(err, identity.ErrNoKey):
		fail(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, org.ErrNotFound), errors.Is(err, org.ErrNoMember):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, org.ErrOwnersOnly), errors.Is(err, org.ErrYourself), errors.Is(err, org.ErrTrainersOnly), errors.Is(err, org.ErrCertify), errors.Is(err, org.ErrEditor):
		s.forbid(w, r, p, err.Error())
	case errors.Is(err, org.ErrLastOwner), errors.Is(err, org.ErrChanged), errors.Is(err, org.ErrNotYet), errors.Is(err, org.ErrTaken), errors.Is(err, org.ErrNotEmpty), errors.Is(err, org.ErrLevelUsed), errors.Is(err, org.ErrNotOpen), errors.Is(err, org.ErrNotSigning), errors.Is(err, org.ErrUnsigned), errors.Is(err, org.ErrNoBook):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &bad), errors.Is(err, org.ErrReason), errors.Is(err, catalog.ErrTooManyChosen), errors.Is(err, catalog.ErrPipeline):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		return s.classErr(w, err)
	}
	return false
}

func (s *Server) orgSite(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Site(r.Context(), reach)
}

func (s *Server) orgChart(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Chart(r.Context(), reach)
}

// orgProfile is somebody of an Organization whoever asks belongs to.
func (s *Server) orgProfile(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Profile(r.Context(), reach, pathID(r))
}

// roleRuns are the Simulations of the Work Roles whoever asks answers for, with who may run each.
func (s *Server) roleRuns(r *http.Request, reach org.Reach) (any, error) {
	return s.cat.RoleRuns(r.Context(), reach.Login, reach.Runs)
}

func (s *Server) orgPage(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Page(r.Context(), reach, pathID(r))
}

// roleHolders is who has a qualification, for everybody in its Organization. ?only= is level:ID, team:ID or both, with a
// comma between them.
func (s *Server) roleHolders(r *http.Request, reach org.Reach) (any, error) {
	out, people, err := s.orgs.Holders(r.Context(), reach, pathID(r))
	if err != nil {
		return nil, err
	}
	out.People = pageOf(r, people, func(p api.Holder) []string {
		texts := []string{p.Email, p.Name, p.Role.Level}
		for _, t := range p.Teams {
			texts = append(texts, t.Name)
		}
		for _, w := range p.Others {
			texts = append(texts, w.Name)
		}
		return texts
	}, nil, func(p api.Holder, only string) bool {
		for name := range strings.SplitSeq(only, ",") {
			kind, target, _ := strings.Cut(name, ":")
			id, _ := strconv.ParseInt(target, 10, 64)
			switch {
			case kind == "level" && p.Role.ID == id:
			case kind == "team" && slices.ContainsFunc(out.Teams, func(t api.HolderTeam) bool { return t.ID == id && slices.Contains(t.Has, p.ID) }):
			default:
				return false
			}
		}
		return true
	})
	return out, nil
}

// orgPeople is a page of the people of an Organization. ?only= is owners, trainers, asking, here, person:ID, team:ID, role:ID or class:ID, and nobody
// who only learns in one of its Classes shows but for that Class.
func (s *Server) orgPeople(r *http.Request, reach org.Reach) (any, error) {
	list, err := s.orgs.People(r.Context(), reach, pathID(r))
	if err != nil {
		return nil, err
	}
	kind, target, _ := strings.Cut(r.FormValue("only"), ":")
	id, _ := strconv.ParseInt(target, 10, 64)
	if kind != "class" {
		list = slices.DeleteFunc(list, func(p api.OrgPerson) bool { return !p.Member })
	}
	return pageOf(r, list, func(p api.OrgPerson) []string {
		texts := []string{p.Email, p.Name}
		for _, x := range p.Teams {
			texts = append(texts, x.Name)
		}
		for _, w := range p.Roles {
			texts = append(texts, w.Name)
		}
		for _, w := range p.Trains {
			texts = append(texts, w.Name)
		}
		for _, c := range p.Classes {
			texts = append(texts, c.Name)
		}
		return texts
	}, []string{"owners", "trainers", "asking", "here"}, func(p api.OrgPerson, name string) bool {
		switch {
		case name == "owners":
			return p.Owner
		case name == "here": // and in no team of it
			return p.Member && len(p.Teams) == 0
		case name == "trainers":
			return len(p.Trains) > 0
		case name == "asking":
			return slices.ContainsFunc(p.Roles, func(w api.PersonRole) bool { return w.State == "requested" })
		case kind == "person":
			return p.ID == id
		case kind == "team":
			return slices.ContainsFunc(p.Teams, func(x api.RoleName) bool { return x.ID == id })
		case kind == "role":
			return slices.ContainsFunc(p.Roles, func(w api.PersonRole) bool { return w.ID == id && w.State == "active" })
		case kind == "class":
			return slices.ContainsFunc(p.Classes, func(c api.OrgClass) bool { return c.ID == id })
		}
		return false
	}), nil
}

// orgInvite invites people into an Organization. An Owner's link makes an account without any role.
func (s *Server) orgInvite(w http.ResponseWriter, r *http.Request, p identity.Person, req api.InviteRequest) {
	s.inviteTo(w, r, p, req, s.orgs.Acting(s.asker(r)), pathID(r))
}

// orgAccounts is whom an Owner finds to add, by name.
func (s *Server) orgAccounts(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Accounts(r.Context(), reach, pathID(r))
}

// changeOrgPeople changes several people of an Organization, or only says what that would do.
func (s *Server) changeOrgPeople(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ChangeRequest) {
	if byKey(r) && (req.Do == "own" || req.Do == "disown") {
		s.forbid(w, r, p, "an API key names no Owner and removes none: sign in to Guildhall")
		return
	}
	out, err := s.orgs.Several(r.Context(), s.asker(r), pathID(r), req)
	s.changed(w, r, p, req, pathID(r), out, err)
}

// changed answers for a change of several people, with an audit line for each one it did change.
func (s *Server) changed(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ChangeRequest, organization int64, out []api.Change, err error) {
	action, why := map[string]string{"learn": "class.add_learner", "unlearn": "class.remove_learner", "assign": "role.assign",
		"add": "organization.add_person", "join": "organization.add_person", "move": "organization.move_person", "own": "organization.add_owner", "disown": "organization.remove_owner", "remove": "organization.remove_person"}[req.Do], fmt.Sprintf("organization:%d", organization)
	switch req.Do {
	case "learn", "unlearn":
		why = fmt.Sprintf("class:%d", req.TargetID)
	case "join", "move":
		why = fmt.Sprintf("organization:%d", req.TargetID)
	case "assign":
		why = fmt.Sprintf("role:%d", req.TargetID)
	}
	some := false
	for _, x := range out {
		if x.Done {
			some = true
			s.audit(r, action, p.Email, "person", x.Email, "reason", why)
		}
	}
	switch {
	case some && err != nil: // the lines say who was not reached
		s.log.Error("a change of several people stopped", "action", action, "request", requestID(r), "err", diagnosticKind(err))
	case errors.Is(err, catalog.ErrNotYours):
		s.forbid(w, r, p, err.Error())
		return
	case !s.orgErr(w, r, p, err):
		return
	}
	reply(w, http.StatusOK, out)
}

func (s *Server) createRole(w http.ResponseWriter, r *http.Request, p identity.Person, req api.WorkRoleRequest) {
	id, err := s.orgs.CreateRole(r.Context(), s.asker(r), pathID(r), req)
	if s.orgErr(w, r, p, err) {
		s.audit(r, "role.create", p.Email, "role", id, "reason", fmt.Sprintf("organization:%d", pathID(r)))
		reply(w, http.StatusCreated, api.Created{ID: id})
	}
}

func (s *Server) workRole(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Role(r.Context(), reach, pathID(r))
}

func (s *Server) roleChoices(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Choices(r.Context(), reach, pathID(r))
}

func pathPerson(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("person"), 10, 64)
	return id
}

func (s *Server) roleHistory(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.History(r.Context(), reach, pathID(r), pathPerson(r))
}

func (s *Server) changeRole(w http.ResponseWriter, r *http.Request, p identity.Person, req api.WorkRoleRequest) {
	turned, err := s.orgs.ChangeRole(r.Context(), s.asker(r), pathID(r), req)
	if !s.orgErr(w, r, p, err) {
		return
	}
	action := "role.change"
	if turned {
		action = map[bool]string{true: "role.archive", false: "role.bring_back"}[req.Archived]
	}
	s.audit(r, action, p.Email, "role", pathID(r))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setTrainer(w http.ResponseWriter, r *http.Request, p identity.Person, req api.TrainerRequest) {
	who, changed, err := s.orgs.SetTrainer(r.Context(), s.asker(r), pathID(r), req)
	if !s.orgErr(w, r, p, err) {
		return
	}
	if changed {
		s.audit(r, map[bool]string{true: "role.add_trainer", false: "role.remove_trainer"}[req.Trains], p.Email, "person", who.Email, "reason", fmt.Sprintf("role:%d", pathID(r)))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) decideRole(w http.ResponseWriter, r *http.Request, p identity.Person, req api.RoleDecision) {
	decision := r.PathValue("decision")
	who, err := s.orgs.Decide(r.Context(), s.asker(r), pathID(r), pathPerson(r), decision, req)
	if s.orgErr(w, r, p, err) {
		s.audit(r, "role."+decision, p.Email, "person", who.Email, "reason", fmt.Sprintf("role:%d", pathID(r)))
		w.WriteHeader(http.StatusNoContent)
	}
}

// roleWay is one person's way through a Work Role, for whoever decides in it.
func (s *Server) roleWay(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Way(r.Context(), reach, pathID(r), pathPerson(r))
}

// signItems signs line items of somebody's Skillbook.
func (s *Server) signItems(w http.ResponseWriter, r *http.Request, p identity.Person, req api.SignRequest) {
	n, who, err := s.orgs.Sign(r.Context(), s.asker(r), pathID(r), pathPerson(r), req)
	if !s.orgErr(w, r, p, err) {
		return
	}
	if n > 0 {
		s.audit(r, "skillbook.sign", p.Email, "person", who.Email, "reason", fmt.Sprintf("role:%d, %d line items", pathID(r), n))
	}
	reply(w, http.StatusOK, api.SignReply{Signed: n})
}

// withdrawSignature takes back a signature given by mistake.
func (s *Server) withdrawSignature(w http.ResponseWriter, r *http.Request, p identity.Person, req api.WithdrawRequest) {
	id, _ := strconv.ParseInt(r.PathValue("signature"), 10, 64)
	who, err := s.orgs.Withdraw(r.Context(), s.asker(r), pathID(r), pathPerson(r), id, req)
	if s.orgErr(w, r, p, err) {
		s.audit(r, "skillbook.withdraw_signature", p.Email, "person", who.Email, "reason", fmt.Sprintf("role:%d, signature:%d", pathID(r), id))
		w.WriteHeader(http.StatusNoContent)
	}
}

// readiness is what an Organization has and needs, in sums.
func (s *Server) readiness(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Readiness(r.Context(), reach, pathID(r))
}

func (s *Server) setTarget(w http.ResponseWriter, r *http.Request, p identity.Person, req api.TargetRequest) {
	if s.orgErr(w, r, p, s.orgs.SetTarget(r.Context(), s.asker(r), pathID(r), req)) {
		s.audit(r, "organization.target", p.Email, "organization", pathID(r), "reason", fmt.Sprintf("role:%d, needs %d", req.RoleID, req.Needs))
		w.WriteHeader(http.StatusNoContent)
	}
}

// standings is a page of who is how far. ?only= is stage:NAME, role:ID, team:ID, quiet:DAYS or several with a comma.
func (s *Server) standings(r *http.Request, reach org.Reach) (any, error) {
	all, err := s.orgs.Standings(r.Context(), reach, pathID(r))
	if err != nil {
		return nil, err
	}
	return standingsPage(r, all), nil
}

func standingsPage(r *http.Request, all []api.PersonStanding) api.Page[api.PersonStanding] {
	return pageOf(r, all, func(p api.PersonStanding) []string {
		texts := []string{p.Email, p.Name, p.Role.Name, p.Role.Level}
		for _, t := range p.Teams {
			texts = append(texts, t.Name)
		}
		return texts
	}, []string{"stage:role", "stage:training", "stage:qualified", "stage:signing", "stage:submitted", "stage:certified"}, func(p api.PersonStanding, only string) bool {
		for name := range strings.SplitSeq(only, ",") {
			kind, target, _ := strings.Cut(name, ":")
			id, _ := strconv.ParseInt(target, 10, 64)
			switch {
			case kind == "stage" && p.Standing.Stage == target:
			case kind == "role" && p.Role.ID == id:
			case kind == "team" && slices.ContainsFunc(p.Teams, func(t api.RoleName) bool { return t.ID == id }):
			case kind == "quiet" && id > 0 && p.Standing.Stage != "certified" && clock.Now().Sub(p.Since) > time.Duration(id)*24*time.Hour:
			default:
				return false
			}
		}
		return true
	})
}

// standingsFile is the same as a CSV file, with everybody that the filters leave. Each one is audited.
func (s *Server) standingsFile(w http.ResponseWriter, r *http.Request, p identity.Person) {
	reach, ok := s.reach(w, r)
	if !ok {
		return
	}
	all, err := s.orgs.Standings(r.Context(), reach, pathID(r))
	if !s.orgErr(w, r, p, err) {
		return
	}
	every := r.Clone(r.Context())
	every.Form = url.Values{"search": {r.FormValue("search")}, "only": {r.FormValue("only")}, "limit": {strconv.Itoa(len(all))}}
	s.audit(r, "organization.export", p.Email, "organization", pathID(r))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="readiness.csv"`)
	w.Header().Set("Cache-Control", "private, no-store")
	out := csv.NewWriter(w)
	_ = out.Write([]string{"Name", "Email", "Work Role", "Level", "Stage", "Steps done", "Steps", "Signed", "Line items", "Skillbook version", "Last change", "Qualified", "Certified"})
	day := func(t *time.Time) string {
		if t == nil || t.IsZero() {
			return ""
		}
		return t.Format(time.DateOnly)
	}
	for _, x := range standingsPage(every, all).Items {
		st := x.Standing
		_ = out.Write([]string{cell(x.Name), cell(x.Email), cell(x.Role.Name), cell(x.Role.Level), st.Stage, strconv.Itoa(st.Done), strconv.Itoa(st.Steps), strconv.Itoa(st.Signed), strconv.Itoa(st.Items), strconv.Itoa(st.Version), day(&x.Since), day(st.QualifiedAt), day(st.CertifiedAt)})
	}
	out.Flush()
}

// cell is text that a spreadsheet does not take for a formula.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// runItems are the line items that participants of a Simulation can have signed on it.
func (s *Server) runItems(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.RunItems(r.Context(), reach, pathID(r))
}

func (s *Server) pipelineChoices(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.PipelineChoices(r.Context(), reach)
}

func (s *Server) setPipeline(w http.ResponseWriter, r *http.Request, p identity.Person, req api.PipelineRequest) {
	if s.orgErr(w, r, p, s.orgs.Pipeline(r.Context(), s.asker(r), pathID(r), req)) {
		s.audit(r, "role.pipeline", p.Email, "role", pathID(r))
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) skillbook(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Skillbook(r.Context(), reach, pathID(r))
}

func (s *Server) skillbookVersion(r *http.Request, reach org.Reach) (any, error) {
	n, _ := strconv.Atoi(r.PathValue("number"))
	return s.orgs.BookVersion(r.Context(), reach, pathID(r), n)
}

// changeSkillbook suggests changes, which gather in the version being prepared.
func (s *Server) changeSkillbook(w http.ResponseWriter, r *http.Request, p identity.Person, req api.BookChanges) {
	if s.orgErr(w, r, p, s.orgs.ChangeBook(r.Context(), s.asker(r), pathID(r), req)) {
		s.audit(r, "skillbook.change", p.Email, "role", pathID(r), "reason", fmt.Sprintf("%d changes", len(req.Changes)))
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) decideSkillbook(w http.ResponseWriter, r *http.Request, p identity.Person, req api.BookDecision) {
	decision := r.PathValue("decision")
	number, err := s.orgs.DecideBook(r.Context(), s.asker(r), pathID(r), decision, req)
	if s.orgErr(w, r, p, err) {
		s.audit(r, "skillbook."+decision, p.Email, "role", pathID(r), "reason", fmt.Sprintf("version %d", number))
		w.WriteHeader(http.StatusNoContent)
	}
}

// learnRole is the way of the person through one Work Role.
func (s *Server) learnRole(w http.ResponseWriter, r *http.Request, p identity.Person) {
	v, err := s.orgs.LearnWay(r.Context(), p, pathID(r))
	if s.orgErr(w, r, p, err) {
		reply(w, http.StatusOK, v)
	}
}

func (s *Server) learnRoles(r *http.Request, p identity.Person) (any, error) {
	return s.orgs.Learn(r.Context(), p)
}

// askRole has the person ask for a Work Role, or take that back.
func (s *Server) askRole(w http.ResponseWriter, r *http.Request, p identity.Person, req api.RoleDecision) {
	step := r.PathValue("step")
	changed, err := s.orgs.Ask(r.Context(), s.asker(r), pathID(r), step, req)
	if !s.orgErr(w, r, p, err) {
		return
	}
	if changed {
		s.audit(r, "role."+step, p.Email, "role", pathID(r))
	}
	w.WriteHeader(http.StatusNoContent)
}

// organizations lists every Organization, for an Admin.
func (s *Server) organizations(r *http.Request, _ identity.Person) (any, error) {
	return s.orgs.List(r.Context())
}

func (s *Server) createOrganization(w http.ResponseWriter, r *http.Request, p identity.Person, req api.OrganizationRequest) {
	s.newOrganization(w, r, p, 0, req)
}

// setLevels gives an Organization its proficiency levels.
func (s *Server) setLevels(w http.ResponseWriter, r *http.Request, p identity.Person, req api.LevelsRequest) {
	if s.orgErr(w, r, p, s.orgs.SetLevels(r.Context(), s.asker(r), pathID(r), req)) {
		s.audit(r, "organization.levels", p.Email, "organization", pathID(r))
		w.WriteHeader(http.StatusNoContent)
	}
}

// examples are the teams that come with Guildhall, and which of them an Organization has.
func (s *Server) examples(r *http.Request, reach org.Reach) (any, error) {
	return s.orgs.Examples(r.Context(), reach, pathID(r))
}

func (s *Server) addExamples(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ExamplesRequest) {
	out, err := s.orgs.AddExamples(r.Context(), s.asker(r), pathID(r), req)
	if !s.orgErr(w, r, p, err) {
		return
	}
	for _, x := range out {
		s.audit(r, "organization.add_example", p.Email, "organization", x.TeamID, "reason", "example:"+x.Key)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeExamples(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ExamplesRequest) {
	out, err := s.orgs.RemoveExamples(r.Context(), s.asker(r), pathID(r), req)
	if !s.orgErr(w, r, p, err) {
		return
	}
	for _, name := range out.Removed {
		s.audit(r, "organization.remove_example", p.Email, "organization", pathID(r), "reason", "example:"+name)
	}
	reply(w, http.StatusOK, out)
}

// createTeam makes a team in an Organization, or in another team.
func (s *Server) createTeam(w http.ResponseWriter, r *http.Request, p identity.Person, req api.OrganizationRequest) {
	s.newOrganization(w, r, p, pathID(r), req)
}

func (s *Server) newOrganization(w http.ResponseWriter, r *http.Request, p identity.Person, parent int64, req api.OrganizationRequest) {
	id, err := s.orgs.Create(r.Context(), s.asker(r), parent, req)
	if s.orgErr(w, r, p, err) {
		s.audit(r, "organization.create", p.Email, "organization", id)
		reply(w, http.StatusCreated, api.Created{ID: id})
	}
}

// changeOrganization renames or retires an Organization, by an Admin, or a team, by whoever runs what it is in.
func (s *Server) changeOrganization(w http.ResponseWriter, r *http.Request, p identity.Person, req api.OrganizationRequest) {
	turned, err := s.orgs.Change(r.Context(), s.asker(r), pathID(r), req)
	if !s.orgErr(w, r, p, err) {
		return
	}
	action := "organization.change"
	if turned {
		action = map[bool]string{true: "organization.retire", false: "organization.bring_back"}[req.Retired]
	}
	s.audit(r, action, p.Email, "organization", pathID(r))
	w.WriteHeader(http.StatusNoContent)
}

// setOwner has an Admin name an Owner, or take that away: also the first and the last.
func (s *Server) setOwner(w http.ResponseWriter, r *http.Request, p identity.Person, req api.OwnerRequest) {
	who, changed, err := s.orgs.SetOwner(r.Context(), s.asker(r), pathID(r), req.PersonID, req.Owner)
	if !s.orgErr(w, r, p, err) {
		return
	}
	if changed {
		s.audit(r, map[bool]string{true: "organization.add_owner", false: "organization.remove_owner"}[req.Owner], p.Email, "person", who.Email, "reason", fmt.Sprintf("organization:%d", pathID(r)))
	}
	w.WriteHeader(http.StatusNoContent)
}
