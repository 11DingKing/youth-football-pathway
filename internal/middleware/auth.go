package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/11DingKing/youth-football-pathway/internal/auth"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
)

type ErrorWriter func(http.ResponseWriter, *http.Request, error)

func RequireAuth(service *auth.Service, writeError ErrorWriter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			writeError(w, r, domain.ErrUnauthorized)
			return
		}
		principal, err := service.Authenticate(r.Context(), parts[1])
		if err != nil {
			if !errors.Is(err, domain.ErrExpired) {
				err = domain.ErrUnauthorized
			}
			writeError(w, r, err)
			return
		}
		ctx := requestctx.WithPrincipal(r.Context(), principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
