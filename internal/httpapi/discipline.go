package httpapi

import (
	"net/http"

	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
	"github.com/11DingKing/youth-football-pathway/internal/service"
)

func (a *API) openDisciplineCase(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input service.OpenCaseInput
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	item, err := a.discipline.Open(r.Context(), principal, input, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (a *API) getDisciplineCase(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "caseID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	item, err := a.discipline.Get(r.Context(), principal, id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (a *API) transitionDisciplineCase(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	id, err := pathID(r, "caseID")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input service.TransitionCaseInput
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	item, err := a.discipline.Transition(r.Context(), principal, id, input, requestctx.RequestID(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (a *API) listAuditEvents(w http.ResponseWriter, r *http.Request) {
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
	events, err := a.audit.List(r.Context(), principal, limit, offset)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": events, "limit": limit, "offset": offset})
}
