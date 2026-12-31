package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/org"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// invite makes invite links for a list of people, who start as Trainees, or only says what that would do. Guildhall sends
// no email.
func (s *Server) invite(w http.ResponseWriter, r *http.Request, actor identity.Person, req api.InviteRequest) {
	s.inviteTo(w, r, actor, req, s.staffActing(r), 0)
}

// staffActing reads the login of r as staff, each time it is called: a right that is gone invites and moves nobody more.
func (s *Server) staffActing(r *http.Request) catalog.Acting {
	return func(ctx context.Context) (catalog.Actor, error) {
		p, err := s.id.Person(ctx, loginToken(r))
		if err == nil && !staff(p) {
			err = catalog.ErrNotYours
		}
		return catalog.Actor{Person: p}, err
	}
}

// inviteTo invites the people of a list as who, into a Class and the Organization, 0 for none.
func (s *Server) inviteTo(w http.ResponseWriter, r *http.Request, actor identity.Person, req api.InviteRequest, who catalog.Acting, organization int64) {
	emails, wrong := identity.Emails(req.List)
	if len(emails) > maxInvites {
		fail(w, http.StatusBadRequest, fmt.Sprintf("a list has at most %d people: this one has %d", maxInvites, len(emails)))
		return
	}
	if req.Days = cmp.Or(req.Days, identity.InviteDays); req.Days < 1 || req.Days > identity.MaxInviteDays {
		fail(w, http.StatusBadRequest, fmt.Sprintf("an invite works for 1 to %d days", identity.MaxInviteDays))
		return
	}
	out := api.InviteList{People: []api.Invited{}, Wrong: []api.WrongLine{}}
	for _, l := range wrong {
		out.Wrong = append(out.Wrong, api.WrongLine{Line: l.Line, Text: l.Text, Why: l.Why})
	}
	link := func(ctx context.Context, email string) (string, identity.Person, error) {
		token, p, err := s.id.Invite(ctx, actor, email, req.Days)
		if err == nil {
			out.ExpiresAt = &p.InviteExpiresAt.Time
		}
		// The token rides in the fragment, so it never reaches a proxy's access log.
		return strings.TrimSuffix(s.url, "/") + "/invite#" + token, p, err
	}
	if req.Check {
		link = nil
	}
	people, err := s.cat.Invite(r.Context(), who, emails, catalog.Invitation{ClassID: req.ClassID, OrganizationID: organization, Renew: req.Renew, Seen: req.Seen}, link)
	if err != nil && len(people) > 0 && !req.Check { // some are done, and their links show only now
		s.log.Error("invite stopped", "request", requestID(r), "err", diagnosticKind(err))
	} else if errors.Is(err, catalog.ErrNotYours) {
		s.forbid(w, r, actor, err.Error())
		return
	} else if errors.Is(err, catalog.ErrNotYourOrganization) {
		fail(w, http.StatusNotFound, org.ErrNotFound.Error())
		return
	} else if !s.classErr(w, err) {
		return
	}
	out.People = append(out.People, people...)
	if req.Check {
		reply(w, http.StatusOK, out)
		return
	}
	for _, p := range people {
		if p.Failed {
			continue
		}
		if p.Link {
			s.audit(r, "person.invite", actor.Email, "person", p.Email)
		}
		if p.Enters {
			s.audit(r, "organization.add_person", actor.Email, "person", p.Email, "reason", fmt.Sprintf("organization:%d", organization))
		}
		if p.Joins {
			s.audit(r, "class.add_learner", actor.Email, "person", p.Email, "reason", fmt.Sprintf("class:%d", req.ClassID))
		}
	}
	reply(w, http.StatusCreated, out)
}

// maxInvites is how many people one list may name.
const maxInvites = 200

// takeBackInvite removes someone who has not used their invite, once the work that deletes a person is done.
func (s *Server) takeBackInvite(w http.ResponseWriter, r *http.Request, actor identity.Person, id int64) {
	p, err := s.ranges.TakeBackInvite(r.Context(), actor, id, ranges.Cause{Principal: bounded(actor.Email), Correlation: requestID(r)})
	switch {
	case errors.Is(err, ranges.ErrNoPerson):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ranges.ErrNotYourInvite):
		s.forbid(w, r, actor, err.Error())
	case errors.Is(err, ranges.ErrInviteUsed), errors.Is(err, ranges.ErrRecordsRetained):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.take_back_invite", actor.Email, "person", p.Email)
		w.WriteHeader(http.StatusAccepted)
	}
}

// resetLink makes a link with which a person sets a new password. The Admin hands it over, as an invite.
func (s *Server) resetLink(w http.ResponseWriter, r *http.Request, actor identity.Person, id int64) {
	token, p, err := s.id.ResetLink(r.Context(), actor, id)
	switch {
	case errors.Is(err, identity.ErrNoPerson):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, identity.ErrResetSelf), errors.Is(err, identity.ErrResetSSO), errors.Is(err, identity.ErrResetInvited), errors.Is(err, identity.ErrOfLMS),
		errors.Is(err, identity.ErrDisabled), errors.Is(err, identity.ErrDeleting):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, identity.ErrNotAdmin):
		s.forbid(w, r, actor, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.reset_link", actor.Email, "person", p.Email)
		reply(w, http.StatusCreated, api.Invite{Email: p.Email, URL: identity.ResetURL(s.url, token), ExpiresAt: p.ResetExpiresAt.Time})
	}
}

// acceptInvite and resetPassword set the password of whoever has the link, and sign them in.
func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request) {
	s.useLink(w, r, s.id.AcceptInvite, "person.accept_invite")
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	s.useLink(w, r, s.id.ResetPassword, "person.reset_password")
}

func (s *Server) useLink(w http.ResponseWriter, r *http.Request, use func(ctx context.Context, client, token, password string) (string, identity.Person, error), action string) {
	var req api.AcceptInviteRequest
	if !decode(w, r, &req) {
		return
	}
	token, p, err := use(r.Context(), client(r), req.Token, req.Password)
	switch {
	case errors.Is(err, identity.ErrBadPassword):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, identity.ErrBadInvite), errors.Is(err, identity.ErrBadReset):
		s.audit(r, action+"_refused", "")
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, identity.ErrBusy):
		busy(w, err)
	case err != nil:
		s.internal(w, err)
	default:
		setCookie(w, token, int(identity.SessionTTL/time.Second))
		s.audit(r, action, p.Email)
		reply(w, http.StatusOK, me(p))
	}
}

// people lists everyone, for what staff choose people from.
func (s *Server) people(r *http.Request, viewer identity.Person) (any, error) {
	return s.everyone(r.Context(), viewer)
}

// onePerson is a person as the People page lists them.
func (s *Server) onePerson(w http.ResponseWriter, r *http.Request, viewer identity.Person, id int64) {
	list, err := s.everyone(r.Context(), viewer)
	if !s.readErr(w, err) {
		return
	}
	i := slices.IndexFunc(list, func(p api.Person) bool { return p.ID == id })
	if i < 0 {
		fail(w, http.StatusNotFound, identity.ErrNoPerson.Error())
		return
	}
	reply(w, http.StatusOK, list[i])
}

// everyone is every person as viewer, who is staff, sees them.
func (s *Server) everyone(ctx context.Context, viewer identity.Person) ([]api.Person, error) {
	list, err := s.id.People(ctx)
	if err != nil {
		return nil, err
	}
	xp, err := s.ranges.XP(ctx, 0)
	if err != nil {
		return nil, err
	}
	receipts, err := s.ranges.Receipts(ctx)
	if err != nil {
		return nil, err
	}
	classes, err := s.cat.ClassIDs(ctx)
	if err != nil {
		return nil, err
	}
	emails := make(map[int64]string, len(list))
	for _, p := range list {
		emails[p.ID] = p.Email
	}
	out := make([]api.Person, 0, len(list))
	for _, p := range list {
		ap := s.personOf(p, classes[p.ID])
		ap.XP, ap.InvitedBy = xp[p.ID], emails[p.InvitedBy.Int64]
		ap.YourInvite = ap.Invited && !p.Deleting && catalog.InviteOf(viewer, p)
		if rc, ok := receipts[p.ID]; ok {
			ap.WindowsGrader = &rc
		}
		out = append(out, ap)
	}
	return out, nil
}

func (s *Server) updatePerson(w http.ResponseWriter, r *http.Request, actor identity.Person, id int64) {
	var req api.PersonUpdate
	if !decode(w, r, &req) {
		return
	}
	p, err := s.id.Update(r.Context(), actor, id, identity.Roles{Admin: req.IsAdmin, Instructor: req.IsInstructor, Author: req.IsAuthor}, req.Disabled)
	switch {
	case errors.Is(err, identity.ErrSelf), errors.Is(err, identity.ErrInvited), errors.Is(err, identity.ErrOfLMS), errors.Is(err, identity.ErrDeleting):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, identity.ErrNoPerson):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, identity.ErrNotAdmin):
		s.forbid(w, r, actor, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		if !catalog.Author(p) || p.Disabled {
			s.previews.Forget(p.ID) // their Previews end with the role, so a role given back opens none of them again
		}
		s.audit(r, "person.update", actor.Email, "person", p.Email, "admin", p.IsAdmin, "instructor", p.IsInstructor, "author", p.IsAuthor, "disabled", p.Disabled)
		s.replyPerson(w, r, p)
	}
}

// ssoLink lets a person's next verified single sign-on link them, or stops it.
func (s *Server) ssoLink(w http.ResponseWriter, r *http.Request, actor identity.Person, id int64) {
	var req api.SSOLink
	if !decode(w, r, &req) {
		return
	}
	p, err := s.id.SetSSOLink(r.Context(), id, req.Open)
	switch {
	case errors.Is(err, identity.ErrNoPerson), errors.Is(err, identity.ErrNoOIDC):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, identity.ErrDeleting), errors.Is(err, identity.ErrOfLMS):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.sso_link", actor.Email, "person", p.Email, "open", req.Open)
		s.replyPerson(w, r, p)
	}
}

func (s *Server) linkLudusUser(w http.ResponseWriter, r *http.Request, actor identity.Person, id int64) {
	var req api.LinkRequest
	if !decode(w, r, &req) {
		return
	}
	req.LudusUserID = strings.TrimSpace(req.LudusUserID)
	err := s.ranges.Link(r.Context(), id, req.LudusUserID)
	switch {
	case errors.Is(err, ranges.ErrNoPerson), errors.Is(err, ranges.ErrNoLudusUser):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ranges.ErrHasLudusUser), errors.Is(err, ranges.ErrLudusTaken), errors.Is(err, ranges.ErrPersonGoing), errors.Is(err, ranges.ErrLudusAdmin), errors.Is(err, ranges.ErrOurLudusUser):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.link_ludus_user", actor.Email, "person_id", id, "user_id", req.LudusUserID)
		w.WriteHeader(http.StatusNoContent)
	}
}

// deleteLudusUser destroys a disabled person's Ranges, then deletes their Ludus user, in the background.
func (s *Server) deleteLudusUser(w http.ResponseWriter, r *http.Request, actor identity.Person, id int64) {
	p, err := s.ranges.DeletePerson(r.Context(), id, false, ranges.Cause{Principal: bounded(actor.Email), Correlation: requestID(r)})
	switch {
	case errors.Is(err, ranges.ErrNoPerson):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ranges.ErrNotDisabled):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.delete_ludus_user", actor.Email, "person_id", id, "person", p.Email)
		w.WriteHeader(http.StatusAccepted)
	}
}

// deletePerson removes a disabled or invited person for good, once a job has destroyed their Ranges and
// deleted their Ludus user (or unlinked a linked one). Their email can be invited again.
func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request, actor identity.Person, id int64) {
	p, err := s.ranges.DeletePerson(r.Context(), id, true, ranges.Cause{Principal: bounded(actor.Email), Correlation: requestID(r)})
	switch {
	case errors.Is(err, ranges.ErrNoPerson):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ranges.ErrNotDisabled), errors.Is(err, ranges.ErrInviteUsed):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ranges.ErrRecordsRetained):
		s.audit(r, "person.delete_refused", actor.Email, "person_id", id)
		reply(w, http.StatusConflict, api.Error{Error: err.Error(), Code: "records_retained"})
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.delete", actor.Email, "person_id", id, "person", p.Email)
		w.WriteHeader(http.StatusAccepted)
	}
}

// erasePerson removes a disabled person with their records, and their email from all that stays. The audit names them by
// their ID alone.
func (s *Server) erasePerson(w http.ResponseWriter, r *http.Request, actor identity.Person, id int64) {
	var req api.EraseRequest
	if !decode(w, r, &req) {
		return
	}
	switch err := s.ranges.ErasePerson(r.Context(), id, req.Email); {
	case errors.Is(err, ranges.ErrNoPerson):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ranges.ErrNotTheirEmail):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ranges.ErrNotDisabled), errors.Is(err, ranges.ErrErasingRange), errors.Is(err, ranges.ErrErasingSubmit):
		s.audit(r, "person.erase_refused", actor.Email, "person_id", id)
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.erase", actor.Email, "person_id", id)
		w.WriteHeader(http.StatusAccepted)
	}
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, p identity.Person, req api.PasswordRequest) {
	c, _ := r.Cookie(sessionCookie) // present: person() found the session
	err := s.id.ChangePassword(r.Context(), p, c.Value, req.Current, req.Password)
	switch {
	case errors.Is(err, identity.ErrBadLogin):
		s.audit(r, "person.change_password_refused", p.Email)
		fail(w, http.StatusForbidden, "the current password is wrong")
	case errors.Is(err, identity.ErrBadPassword):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, identity.ErrBusy):
		busy(w, err)
	case errors.Is(err, identity.ErrStale):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.change_password", p.Email)
		w.WriteHeader(http.StatusNoContent)
	}
}

// setOwnName records how the person asks to be shown, and setName how an Admin has them shown.
func (s *Server) setOwnName(w http.ResponseWriter, r *http.Request, p identity.Person, req api.NameRequest) {
	s.rename(w, r, p, p.ID, req)
}

func (s *Server) setName(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	var req api.NameRequest
	if decode(w, r, &req) {
		s.rename(w, r, p, id, req)
	}
}

func (s *Server) rename(w http.ResponseWriter, r *http.Request, by identity.Person, id int64, req api.NameRequest) {
	switch p, err := s.id.SetName(r.Context(), id, req.Name); {
	case errors.Is(err, identity.ErrBadName):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, identity.ErrNoPerson):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.name", by.Email, "person", p.Email)
		w.WriteHeader(http.StatusNoContent)
	}
}

// names are the names of the people whose emails whoever asks meets on their pages.
func (s *Server) names(w http.ResponseWriter, r *http.Request, p identity.Person) {
	list, err := s.id.Names(r.Context(), p)
	if s.readErr(w, err) {
		reply(w, http.StatusOK, list)
	}
}

// setAvatar records the avatar the person picked for themself.
func (s *Server) setAvatar(w http.ResponseWriter, r *http.Request, p identity.Person, req api.AvatarRequest) {
	switch err := s.id.SetAvatar(r.Context(), p, req.Avatar); {
	case errors.Is(err, identity.ErrBadAvatar):
		fail(w, http.StatusBadRequest, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ludusKey resets the staff member's own Ludus user key and shows it once. Guildhall keeps no copy.
func (s *Server) ludusKey(w http.ResponseWriter, r *http.Request, p identity.Person) {
	userID, key, err := s.ranges.LudusKey(r.Context(), p)
	switch {
	case errors.Is(err, ranges.ErrLudusAdmin), errors.Is(err, ranges.ErrLinkedKey), errors.Is(err, ranges.ErrExamKey), errors.Is(err, ranges.ErrLudusUserChanged), errors.Is(err, ranges.ErrLudusUserMaking):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ranges.ErrNoKey):
		s.forbid(w, r, p, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "person.show_ludus_key", p.Email, "user_id", userID)
		w.Header().Set("Cache-Control", "no-store")
		reply(w, http.StatusOK, api.LudusKey{URL: s.ludus.URL(), UserID: userID, APIKey: key})
	}
}

// replyPerson answers with a person who was changed.
func (s *Server) replyPerson(w http.ResponseWriter, r *http.Request, p identity.Person) {
	classes, err := s.cat.ClassesOf(r.Context(), p.ID)
	if s.readErr(w, err) {
		reply(w, http.StatusOK, s.personOf(p, classes))
	}
}

// personOf is the person, who learns in classes, as staff see them.
func (s *Server) personOf(p identity.Person, classes []int64) api.Person {
	return api.Person{ID: p.ID, Email: p.Email, Name: p.Name, IsAdmin: p.IsAdmin, IsInstructor: p.IsInstructor, IsAuthor: p.IsAuthor, Disabled: p.Disabled, Avatar: p.Avatar,
		Invited: p.InviteHash != nil, SSOLinked: s.id.SSOLinked(p), SSOLinkOpen: s.id.SSOLinkOpen(p), LudusUserID: p.LudusUserID.String, LudusUserLinked: p.LudusUserLinked,
		LudusUserUnsure: !p.LudusUserID.Valid && p.LudusUserMarker != "", Deleting: p.Deleting, Erasing: p.Erasing, ClassIDs: append([]int64{}, classes...),
		LMS: p.LmsID.Int64, Actor: p.LmsName.String}
}
