package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
)

func Recover(logger *slog.Logger, writeError ErrorWriter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic recovered", "request_id", requestctx.RequestID(r.Context()), "panic", fmt.Sprint(recovered))
				writeError(w, r, fmt.Errorf("internal panic"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func AccessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		logger.InfoContext(r.Context(), "http request", "method", r.Method, "path", r.URL.Path,
			"request_id", requestctx.RequestID(r.Context()), "duration_ms", time.Since(started).Milliseconds())
	})
}
