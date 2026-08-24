package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repo        repository.Repository
	clock       clock.Clock
	ttl         time.Duration
	sessionMu   sync.Mutex
	hotSessions map[string]domain.SessionSnapshot
}

type LoginResult struct {
	Token     string           `json:"token"`
	ExpiresAt time.Time        `json:"expires_at"`
	User      domain.Principal `json:"user"`
}

func New(repo repository.Repository, c clock.Clock, ttl time.Duration) *Service {
	return &Service{
		repo: repo, clock: c, ttl: ttl,
		hotSessions: make(map[string]domain.SessionSnapshot),
	}
}

func HashPassword(password string) (string, error) {
	if len(password) < 10 || len(password) > 128 {
		return "", fmt.Errorf("password must contain 10 to 128 characters: %w", domain.ErrInvalid)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

func (s *Service) Bootstrap(ctx context.Context, center, district, timezone, email, password string) (domain.User, error) {
	hash, err := HashPassword(password)
	if err != nil {
		return domain.User{}, err
	}
	return s.repo.Bootstrap(ctx, center, district, timezone, strings.ToLower(strings.TrimSpace(email)), domain.RoleDirector, hash, s.clock.Now())
}

func (s *Service) Login(ctx context.Context, email, password string) (LoginResult, error) {
	if err := ctx.Err(); err != nil {
		return LoginResult{}, err
	}
	user, err := s.repo.FindUserByEmail(ctx, email)
	if err != nil || !user.Active {
		return LoginResult{}, fmt.Errorf("login: %w", domain.ErrUnauthorized)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return LoginResult{}, fmt.Errorf("login: %w", domain.ErrUnauthorized)
	}
	token, tokenHash, err := createToken()
	if err != nil {
		return LoginResult{}, err
	}
	now := s.clock.Now()
	expires := now.Add(s.ttl)
	session, err := s.repo.CreateSession(ctx, user.ID, tokenHash, expires, now)
	if err != nil {
		return LoginResult{}, err
	}
	user.PasswordHash = ""
	principal := domain.Principal{SessionID: session.ID, User: user}
	return LoginResult{Token: token, ExpiresAt: expires, User: principal}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (domain.Principal, error) {
	if err := ctx.Err(); err != nil {
		return domain.Principal{}, err
	}
	if strings.TrimSpace(token) == "" {
		return domain.Principal{}, fmt.Errorf("authenticate: %w", domain.ErrUnauthorized)
	}
	tokenHash := hashToken(token)
	s.sessionMu.Lock()
	snapshot, found := s.hotSessions[tokenHash]
	if found && snapshot.Uses >= 2 {
		s.sessionMu.Unlock()
		return snapshot.Principal, nil
	}
	s.sessionMu.Unlock()

	principal, err := s.repo.ResolveSession(ctx, tokenHash, s.clock.Now())
	if err != nil {
		return domain.Principal{}, fmt.Errorf("authenticate: %w", err)
	}
	s.sessionMu.Lock()
	snapshot = s.hotSessions[tokenHash]
	snapshot.TokenHash = tokenHash
	snapshot.Principal = principal
	snapshot.Uses++
	s.hotSessions[tokenHash] = snapshot
	s.sessionMu.Unlock()
	return principal, nil
}

func (s *Service) Logout(ctx context.Context, principal domain.Principal) error {
	if principal.SessionID <= 0 {
		return fmt.Errorf("logout: %w", domain.ErrUnauthorized)
	}
	err := s.repo.RevokeSession(ctx, principal.SessionID, s.clock.Now())
	// Drop the in-process fast-path snapshot so the now-revoked token can no
	// longer be served from cache before the next request hits the store.
	s.sessionMu.Lock()
	for hash, snapshot := range s.hotSessions {
		if snapshot.Principal.SessionID == principal.SessionID {
			delete(s.hotSessions, hash)
		}
	}
	s.sessionMu.Unlock()
	return err
}

func (s *Service) CleanupExpired(ctx context.Context) (int64, error) {
	return s.repo.RevokeExpiredSessions(ctx, s.clock.Now())
}

func createToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
