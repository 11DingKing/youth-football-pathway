package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
)

func principal(r *http.Request) (domain.Principal, error) {
	value, ok := requestctx.Principal(r.Context())
	if !ok {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	principal, ok := value.(domain.Principal)
	if !ok {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	return principal, nil
}

func pathID(r *http.Request, name string) (int64, error) {
	value := r.PathValue(name)
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer: %w", name, domain.ErrInvalid)
	}
	return id, nil
}

func queryInt(r *http.Request, name string, fallback int) (int, error) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return fallback, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", name, domain.ErrInvalid)
	}
	return number, nil
}
