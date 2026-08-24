package httpapi

import (
	"net/http"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
	"github.com/11DingKing/youth-football-pathway/internal/service"
)

func (a *API) createCompetition(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input service.CreateCompetitionInput
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	competition, err := a.competitions.Create(r.Context(), principal, input, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, competition)
}

func (a *API) getCompetition(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "competitionID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	competition, err := a.competitions.Get(r.Context(), principal, id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, competition)
}

type competitionTransitionRequest struct {
	Status  domain.CompetitionStatus `json:"status"`
	Version int64                    `json:"version"`
}

func (a *API) transitionCompetition(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "competitionID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input competitionTransitionRequest
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	competition, err := a.competitions.Transition(r.Context(), principal, id, input.Status, input.Version, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, competition)
}

type registrationRequest struct {
	IdempotencyKey string `json:"idempotency_key"`
}

func (a *API) registerCompetition(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "competitionID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input registrationRequest
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	registration, err := a.competitions.Register(r.Context(), principal, id, input.IdempotencyKey, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, registration)
}
