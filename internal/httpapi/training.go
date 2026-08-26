package httpapi

import (
	"net/http"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
	"github.com/11DingKing/youth-football-pathway/internal/service"
)

func (a *API) createTrainingPlan(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input service.CreateTrainingPlanInput
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	plan, err := a.training.Create(r.Context(), principal, input, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (a *API) getTrainingPlan(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "planID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	plan, err := a.training.Get(r.Context(), principal, id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

type trainingTransitionRequest struct {
	Status  domain.PlanStatus `json:"status"`
	Version int64             `json:"version"`
}

func (a *API) transitionTrainingPlan(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "planID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input trainingTransitionRequest
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	plan, err := a.training.Transition(r.Context(), principal, id, input.Status, input.Version, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

type assignmentRequest struct {
	AthleteID int64 `json:"athlete_id"`
}

func (a *API) assignAthlete(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "planID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input assignmentRequest
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	assignment, err := a.training.Assign(r.Context(), principal, id, input.AthleteID, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, assignment)
}
