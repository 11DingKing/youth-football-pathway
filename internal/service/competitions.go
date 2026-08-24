package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/audit"
	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
)

type CompetitionService struct {
	repo  repository.Repository
	clock clock.Clock
}

type CreateCompetitionInput struct {
	Name                 string    `json:"name"`
	AgeGroup             string    `json:"age_group"`
	RegistrationDeadline time.Time `json:"registration_deadline"`
	StartsAt             time.Time `json:"starts_at"`
	TeamCapacity         int       `json:"team_capacity"`
}

func NewCompetitionService(repo repository.Repository, c clock.Clock) *CompetitionService {
	return &CompetitionService{repo: repo, clock: c}
}

func (s *CompetitionService) Create(ctx context.Context, principal domain.Principal, input CreateCompetitionInput, requestID string) (domain.Competition, error) {
	if err := requireRole(principal, domain.RoleDirector); err != nil {
		return domain.Competition{}, err
	}
	now := s.clock.Now()
	competition := domain.Competition{
		HostCenterID:   principal.CenterID,
		Name:           strings.TrimSpace(input.Name),
		AgeGroup:       strings.ToUpper(strings.TrimSpace(input.AgeGroup)),
		RegistrationAt: input.RegistrationDeadline,
		StartsAt:       input.StartsAt,
		TeamCapacity:   input.TeamCapacity,
		Status:         domain.CompetitionDraft,
		Version:        1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := competition.Validate(now); err != nil {
		return domain.Competition{}, err
	}
	event := audit.Event(principal, "competition.create", "competition", requestID, map[string]any{"name": competition.Name}, now)
	return s.repo.CreateCompetition(ctx, competition, event)
}

func (s *CompetitionService) Transition(ctx context.Context, principal domain.Principal, competitionID int64, next domain.CompetitionStatus, version int64, requestID string) (domain.Competition, error) {
	if err := requireRole(principal, domain.RoleDirector); err != nil {
		return domain.Competition{}, err
	}
	now := s.clock.Now()
	event := audit.Event(principal, "competition.transition", "competition", requestID, map[string]any{"next": next}, now)
	return s.repo.TransitionCompetition(ctx, competitionID, next, version, now, event)
}

func (s *CompetitionService) Register(ctx context.Context, principal domain.Principal, competitionID int64, idempotencyKey, requestID string) (domain.Registration, error) {
	if err := requireRole(principal, domain.RoleDirector); err != nil {
		return domain.Registration{}, err
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if len(idempotencyKey) < 8 || len(idempotencyKey) > 128 {
		return domain.Registration{}, fmt.Errorf("register center: %w: idempotency key must contain 8 to 128 characters", domain.ErrInvalid)
	}
	now := s.clock.Now()
	event := audit.Event(principal, "competition.register", "registration", requestID, map[string]any{"competition_id": competitionID}, now)
	return s.repo.RegisterCenter(ctx, competitionID, principal.CenterID, idempotencyKey, principal.ID, now, event)
}

func (s *CompetitionService) Get(ctx context.Context, principal domain.Principal, competitionID int64) (domain.Competition, error) {
	if err := requireRole(principal, domain.RoleDirector, domain.RoleCoach, domain.RoleDisciplineOfficer); err != nil {
		return domain.Competition{}, err
	}
	return s.repo.GetCompetition(ctx, competitionID)
}
