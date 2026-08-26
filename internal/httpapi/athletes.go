package httpapi

import (
	"net/http"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
	"github.com/11DingKing/youth-football-pathway/internal/service"
)

func (a *API) createAthlete(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input service.RegisterAthleteInput
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	athlete, err := a.athletes.Register(r.Context(), principal, input, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, athlete)
}

func (a *API) getAthlete(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "athleteID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	athlete, err := a.athletes.Get(r.Context(), principal, id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athlete)
}

func (a *API) listAthletes(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	limit, err := queryInt(r, "limit", 25)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	offset, err := queryInt(r, "offset", 0)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	page, err := a.athletes.List(r.Context(), principal, domain.AthleteStatus(r.URL.Query().Get("status")), r.URL.Query().Get("search"), limit, offset)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) reviewEducation(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "athleteID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input service.EducationReviewInput
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	review, err := a.athletes.ReviewEducation(r.Context(), principal, id, input, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, review)
}

type athleteTransitionRequest struct {
	Status  domain.AthleteStatus `json:"status"`
	Version int64                `json:"version"`
}

func (a *API) transitionAthlete(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "athleteID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input athleteTransitionRequest
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	athlete, err := a.athletes.Transition(r.Context(), principal, id, input.Status, input.Version, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athlete)
}
