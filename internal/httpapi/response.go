package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
)

type errorBody struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	status, code, message := http.StatusInternalServerError, "internal_error", "internal server error"
	switch {
	case errors.Is(err, domain.ErrUnauthorized), errors.Is(err, domain.ErrExpired):
		status, code, message = http.StatusUnauthorized, "unauthorized", "authentication is required or expired"
	case errors.Is(err, domain.ErrForbidden):
		status, code, message = http.StatusForbidden, "forbidden", "the current role cannot perform this operation"
	case errors.Is(err, domain.ErrNotFound):
		status, code, message = http.StatusNotFound, "not_found", "the requested resource was not found"
	case errors.Is(err, domain.ErrInvalid), errors.Is(err, domain.ErrInvalidState):
		status, code, message = http.StatusUnprocessableEntity, "invalid_request", err.Error()
	case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrVersionConflict), errors.Is(err, domain.ErrCapacity):
		status, code, message = http.StatusConflict, "conflict", err.Error()
	case errors.Is(err, io.EOF):
		status, code, message = http.StatusBadRequest, "invalid_json", "request body is required"
	}
	writeJSON(w, status, errorBody{Error: apiError{Code: code, Message: message, RequestID: requestctx.RequestID(r.Context())}})
}

func decodeJSON(r *http.Request, destination any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		if errors.Is(err, io.EOF) {
			return err
		}
		return fmt.Errorf("decode request: %w: %v", domain.ErrInvalid, err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return domain.ErrInvalid
		}
		return fmt.Errorf("decode trailing request data: %w: %v", domain.ErrInvalid, err)
	}
	return nil
}
