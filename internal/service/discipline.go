package service

import (
	"context"
	"strings"

	"github.com/11DingKing/youth-football-pathway/internal/audit"
	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
)

type DisciplineService struct {
	repo  repository.Repository
	clock clock.Clock
}

type OpenCaseInput struct {
	AthleteID     int64  `json:"athlete_id"`
	CompetitionID *int64 `json:"competition_id,omitempty"`
	Reason        string `json:"reason"`
}

type TransitionCaseInput struct {
	Status     domain.CaseStatus `json:"status"`
	Resolution string            `json:"resolution"`
	Version    int64             `json:"version"`
}

func NewDisciplineService(repo repository.Repository, c clock.Clock) *DisciplineService {
	return &DisciplineService{repo: repo, clock: c}
}

func (s *DisciplineService) Open(ctx context.Context, principal domain.Principal, input OpenCaseInput, requestID string) (domain.DisciplineCase, error) {
	if err := requireRole(principal, domain.RoleDisciplineOfficer); err != nil {
		return domain.DisciplineCase{}, err
	}
	now := s.clock.Now()
	item := domain.DisciplineCase{
		CenterID:      principal.CenterID,
		AthleteID:     input.AthleteID,
		CompetitionID: input.CompetitionID,
		Reason:        strings.TrimSpace(input.Reason),
		Status:        domain.CaseOpen,
		OpenedBy:      principal.ID,
		Version:       1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := item.Validate(); err != nil {
		return domain.DisciplineCase{}, err
	}
	event := audit.Event(principal, "discipline.open", "discipline_case", requestID, map[string]any{"athlete_id": input.AthleteID}, now)
	return s.repo.OpenDisciplineCase(ctx, item, now, event)
}

func (s *DisciplineService) Transition(ctx context.Context, principal domain.Principal, caseID int64, input TransitionCaseInput, requestID string) (domain.DisciplineCase, error) {
	if err := requireRole(principal, domain.RoleDisciplineOfficer); err != nil {
		return domain.DisciplineCase{}, err
	}
	now := s.clock.Now()
	event := audit.Event(principal, "discipline.transition", "discipline_case", requestID, map[string]any{"next": input.Status}, now)
	return s.repo.TransitionDisciplineCase(ctx, caseID, input.Status, strings.TrimSpace(input.Resolution), input.Version, principal.ID, now, event)
}

func (s *DisciplineService) Get(ctx context.Context, principal domain.Principal, caseID int64) (domain.DisciplineCase, error) {
	if err := requireRole(principal, domain.RoleDirector, domain.RoleDisciplineOfficer); err != nil {
		return domain.DisciplineCase{}, err
	}
	item, err := s.repo.GetDisciplineCase(ctx, caseID)
	if err != nil {
		return domain.DisciplineCase{}, err
	}
	if item.CenterID != principal.CenterID {
		return domain.DisciplineCase{}, domain.ErrForbidden
	}
	return item, nil
}
