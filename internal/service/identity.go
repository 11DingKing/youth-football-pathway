package service

import (
	"context"
	"strings"

	"github.com/11DingKing/youth-football-pathway/internal/auth"
	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
)

type IdentityService struct {
	repo  repository.Repository
	clock clock.Clock
}

type CreateUserInput struct {
	Email       string      `json:"email"`
	DisplayName string      `json:"display_name"`
	Role        domain.Role `json:"role"`
	Password    string      `json:"password"`
}

func NewIdentityService(repo repository.Repository, c clock.Clock) *IdentityService {
	return &IdentityService{repo: repo, clock: c}
}

func (s *IdentityService) Create(ctx context.Context, principal domain.Principal, input CreateUserInput) (domain.User, error) {
	if err := requireRole(principal, domain.RoleDirector); err != nil {
		return domain.User{}, err
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		return domain.User{}, err
	}
	now := s.clock.Now()
	user := domain.User{
		CenterID:     principal.CenterID,
		Email:        strings.ToLower(strings.TrimSpace(input.Email)),
		DisplayName:  strings.TrimSpace(input.DisplayName),
		Role:         input.Role,
		PasswordHash: hash,
		Active:       true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := user.Validate(); err != nil {
		return domain.User{}, err
	}
	return s.repo.CreateUser(ctx, user)
}
