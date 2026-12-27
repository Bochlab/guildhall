package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

func (s *Server) campaignRubric(r *http.Request, p identity.Person) (any, error) {
	return s.cat.CampaignRubric(r.Context(), p, pathID(r))
}

func (s *Server) attachCampaignRubric(w http.ResponseWriter, r *http.Request, p identity.Person, rubric api.CampaignRubric) {
	const action = "campaign.rubric_attach"
	id := pathID(r)
	details := []any{"assignment", id}
	err := s.cat.AttachCampaignRubric(r.Context(), p, id, rubric, s.portfolioAudit(r, p, action, details))
	if s.portfolioErr(w, err) {
		s.logAudit(r, action, p.Email, details...)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) staffPortfolio(r *http.Request, p identity.Person) (any, error) {
	person, _ := strconv.ParseInt(r.PathValue("person"), 10, 64)
	return s.cat.CampaignPortfolio(r.Context(), p, pathID(r), person, true)
}

func (s *Server) learnerPortfolio(r *http.Request, p identity.Person) (any, error) {
	return s.cat.CampaignPortfolio(r.Context(), p, pathID(r), p.ID, false)
}

// The wire requests distinguish an omitted revision from revision zero on the first save.
type portfolioSubmission struct {
	api.PortfolioRequest
	Revision *int `json:"revision"`
}

type portfolioMarking struct {
	api.MarkingRequest
	Revision *int `json:"revision"`
}

func (s *Server) submitCampaignPortfolio(w http.ResponseWriter, r *http.Request, p identity.Person, req portfolioSubmission) {
	if req.Revision == nil {
		fail(w, http.StatusBadRequest, "portfolio revision is required")
		return
	}
	req.PortfolioRequest.Revision = *req.Revision
	if s.portfolioErr(w, s.cat.SubmitCampaignPortfolio(r.Context(), pathID(r), p.ID, req.PortfolioRequest)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) markCampaignPortfolio(w http.ResponseWriter, r *http.Request, p identity.Person, req portfolioMarking) {
	if req.Revision == nil {
		fail(w, http.StatusBadRequest, "portfolio revision is required")
		return
	}
	req.MarkingRequest.Revision = *req.Revision
	id := pathID(r)
	person, _ := strconv.ParseInt(r.PathValue("person"), 10, 64)
	action := "campaign.portfolio_draft"
	if req.ShareFeedback {
		action = "campaign.portfolio_feedback"
	} else if req.Release {
		action = "campaign.portfolio_release"
	}
	details := []any{"portfolio", fmt.Sprintf("%d/person:%d", id, person)}
	err := s.cat.MarkCampaignPortfolio(r.Context(), p, id, person, req.MarkingRequest, s.portfolioAudit(r, p, action, details))
	if s.portfolioErr(w, err) {
		s.logAudit(r, action, p.Email, details...)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) portfolioAudit(r *http.Request, p identity.Person, action string, details []any) func(context.Context, *db.Queries) error {
	e, _ := event(r, action, p.Email, details...)
	return func(ctx context.Context, q *db.Queries) error {
		return s.audits.RecordIn(ctx, q, e)
	}
}

func (s *Server) portfolioErr(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, catalog.ErrCampaignReviewer):
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, catalog.ErrPortfolioMoved):
		reply(w, http.StatusConflict, api.Error{Error: err.Error(), Code: "moved"})
	case errors.Is(err, catalog.ErrNoCampaignRubric):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, catalog.ErrCampaignRubricSet), errors.Is(err, catalog.ErrPortfolioClosed),
		errors.Is(err, catalog.ErrPortfolioReleased), errors.Is(err, catalog.ErrPortfolioEmpty):
		fail(w, http.StatusConflict, err.Error())
	default:
		return s.assignmentErr(w, err)
	}
	return false
}
