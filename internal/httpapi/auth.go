package httpapi

import (
	"net/http"

	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
	"github.com/11DingKing/youth-football-pathway/internal/service"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) createUser(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input service.CreateUserInput
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	user, err := a.identities.Create(r.Context(), principal, input)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var input loginRequest
	if err := decodeJSON(r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	result, err := a.auth.Login(r.Context(), input.Email, input.Password)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	principal, err := principal(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if err := a.auth.Logout(r.Context(), principal); err != nil {
		WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked", "request_id": requestctx.RequestID(r.Context())})
}
