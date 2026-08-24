package auth_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/auth"
	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/storage/sqlite"
)

func setupAuth(t *testing.T, ttl time.Duration) (*auth.Service, *clock.Manual, func()) {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	now := time.Date(2026, 8, 24, 8, 0, 0, 0, time.UTC)
	manual := clock.NewManual(now)
	service := auth.New(store, manual, ttl)
	if _, err := service.Bootstrap(ctx, "Center", "Haidian", "Asia/Shanghai", "director@example.test", "correct-password"); err != nil {
		store.Close()
		t.Fatalf("bootstrap: %v", err)
	}
	return service, manual, func() { _ = store.Close() }
}

func TestLoginAuthenticateAndLogout(t *testing.T) {
	service, _, cleanup := setupAuth(t, 2*time.Hour)
	defer cleanup()
	ctx := context.Background()
	result, err := service.Login(ctx, "DIRECTOR@example.test", "correct-password")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if result.Token == "" {
		t.Fatal("empty token")
	}
	if result.User.Role != domain.RoleDirector {
		t.Fatalf("role = %q", result.User.Role)
	}
	if result.User.PasswordHash != "" {
		t.Fatal("password hash leaked in login result")
	}
	principal, err := service.Authenticate(ctx, result.Token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if principal.ID != result.User.ID || principal.SessionID == 0 {
		t.Fatalf("principal mismatch: %#v", principal)
	}
	if err := service.Logout(ctx, principal); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := service.Authenticate(ctx, result.Token); !errors.Is(err, domain.ErrExpired) {
		t.Fatalf("revoked token error = %v, want expired", err)
	}
}

func TestLogoutInvalidatesHotSessionCache(t *testing.T) {
	service, _, cleanup := setupAuth(t, 2*time.Hour)
	defer cleanup()
	ctx := context.Background()
	result, err := service.Login(ctx, "director@example.test", "correct-password")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	// Prime the in-process fast path by authenticating repeatedly, mirroring a
	// director browsing audit records before signing out.
	for i := 0; i < 3; i++ {
		if _, err := service.Authenticate(ctx, result.Token); err != nil {
			t.Fatalf("authenticate #%d: %v", i+1, err)
		}
	}
	principal, err := service.Authenticate(ctx, result.Token)
	if err != nil {
		t.Fatalf("authenticate before logout: %v", err)
	}
	if err := service.Logout(ctx, principal); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := service.Authenticate(ctx, result.Token); !errors.Is(err, domain.ErrExpired) {
		t.Fatalf("after logout error = %v, want ErrExpired", err)
	}
}

func TestSessionExpiresAtBoundary(t *testing.T) {
	service, manual, cleanup := setupAuth(t, 30*time.Minute)
	defer cleanup()
	ctx := context.Background()
	result, err := service.Login(ctx, "director@example.test", "correct-password")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	manual.Advance(29*time.Minute + 59*time.Second)
	if _, err := service.Authenticate(ctx, result.Token); err != nil {
		t.Fatalf("token expired early: %v", err)
	}
	manual.Advance(time.Second)
	if _, err := service.Authenticate(ctx, result.Token); !errors.Is(err, domain.ErrExpired) {
		t.Fatalf("expiry error = %v, want ErrExpired", err)
	}
	count, err := service.CleanupExpired(ctx)
	if err != nil {
		t.Fatalf("cleanup expired: %v", err)
	}
	if count != 1 {
		t.Fatalf("cleanup count = %d, want 1", count)
	}
}

func TestLoginRejectsInvalidCredentials(t *testing.T) {
	service, _, cleanup := setupAuth(t, time.Hour)
	defer cleanup()
	tests := []struct {
		name     string
		email    string
		password string
	}{
		{"unknown user", "missing@example.test", "correct-password"},
		{"wrong password", "director@example.test", "incorrect-password"},
		{"empty password", "director@example.test", ""},
		{"empty email", "", "correct-password"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Login(context.Background(), test.email, test.password)
			if !errors.Is(err, domain.ErrUnauthorized) {
				t.Fatalf("error = %v, want ErrUnauthorized", err)
			}
		})
	}
}

func TestAuthenticateRejectsMalformedTokens(t *testing.T) {
	service, _, cleanup := setupAuth(t, time.Hour)
	defer cleanup()
	for _, token := range []string{"", " ", "not-a-session", "another.invalid.token"} {
		if _, err := service.Authenticate(context.Background(), token); err == nil {
			t.Fatalf("token %q unexpectedly authenticated", token)
		}
	}
}

func TestBootstrapIsIdempotentWithoutPasswordOverwrite(t *testing.T) {
	service, _, cleanup := setupAuth(t, time.Hour)
	defer cleanup()
	ctx := context.Background()
	first, err := service.Login(ctx, "director@example.test", "correct-password")
	if err != nil {
		t.Fatalf("first login: %v", err)
	}
	if _, err := service.Bootstrap(ctx, "Center", "Haidian", "Asia/Shanghai", "director@example.test", "replacement-password"); err != nil {
		t.Fatalf("second bootstrap: %v", err)
	}
	if _, err := service.Login(ctx, "director@example.test", "replacement-password"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("replacement password error = %v", err)
	}
	second, err := service.Login(ctx, "director@example.test", "correct-password")
	if err != nil {
		t.Fatalf("original password no longer works: %v", err)
	}
	if first.User.ID != second.User.ID {
		t.Fatalf("bootstrap created duplicate users: %d and %d", first.User.ID, second.User.ID)
	}
}

func TestHashPasswordPolicy(t *testing.T) {
	for _, password := range []string{"", "short", "123456789"} {
		if _, err := auth.HashPassword(password); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("password %q error = %v", password, err)
		}
	}
	hash, err := auth.HashPassword("long-enough-password")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if hash == "long-enough-password" || len(hash) < 40 {
		t.Fatalf("unexpected password hash %q", hash)
	}
}

func TestAuthenticationHonorsCanceledContext(t *testing.T) {
	service, _, cleanup := setupAuth(t, time.Hour)
	defer cleanup()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Login(ctx, "director@example.test", "correct-password"); !errors.Is(err, context.Canceled) {
		t.Fatalf("login cancellation error = %v", err)
	}
	if _, err := service.Authenticate(ctx, "anything"); err == nil {
		t.Fatal("authentication ignored canceled context")
	}
}
