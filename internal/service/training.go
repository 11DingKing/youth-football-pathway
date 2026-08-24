package service

import (
	"context"
	"strings"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/audit"
	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
)

type TrainingService struct {
	repo  repository.Repository
	clock clock.Clock
}

type CreateTrainingPlanInput struct {
	Title    string    `json:"title"`
	AgeGroup string    `json:"age_group"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Capacity int       `json:"capacity"`
}

func NewTrainingService(repo repository.Repository, c clock.Clock) *TrainingService {
	return &TrainingService{repo: repo, clock: c}
}

func (s *TrainingService) Create(ctx context.Context, principal domain.Principal, input CreateTrainingPlanInput, requestID string) (domain.TrainingPlan, error) {
	if err := requireRole(principal, domain.RoleCoach); err != nil {
		return domain.TrainingPlan{}, err
	}
	now := s.clock.Now()
	plan := domain.TrainingPlan{
		CenterID:  principal.CenterID,
		CoachID:   principal.ID,
		Title:     strings.TrimSpace(input.Title),
		AgeGroup:  strings.ToUpper(strings.TrimSpace(input.AgeGroup)),
		Venue:     strings.TrimSpace(input.Venue),
		StartsAt:  input.StartsAt,
		EndsAt:    input.EndsAt,
		Capacity:  input.Capacity,
		Status:    domain.PlanDraft,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := plan.Validate(now); err != nil {
		return domain.TrainingPlan{}, err
	}
	event := audit.Event(principal, "training.create", "training_plan", requestID, map[string]any{"venue": plan.Venue}, now)
	return s.repo.CreateTrainingPlan(ctx, plan, event)
}

func (s *TrainingService) Transition(ctx context.Context, principal domain.Principal, planID int64, next domain.PlanStatus, version int64, requestID string) (domain.TrainingPlan, error) {
	if err := requireRole(principal, domain.RoleCoach, domain.RoleDirector); err != nil {
		return domain.TrainingPlan{}, err
	}
	now := s.clock.Now()
	event := audit.Event(principal, "training.transition", "training_plan", requestID, map[string]any{"next": next}, now)
	return s.repo.TransitionTrainingPlan(ctx, planID, principal.CenterID, next, version, now, event)
}

func (s *TrainingService) Assign(ctx context.Context, principal domain.Principal, planID, athleteID int64, requestID string) (domain.PlanAssignment, error) {
	if err := requireRole(principal, domain.RoleCoach); err != nil {
		return domain.PlanAssignment{}, err
	}
	now := s.clock.Now()
	event := audit.Event(principal, "training.assign", "plan_assignment", requestID, map[string]any{"plan_id": planID, "athlete_id": athleteID}, now)
	return s.repo.AssignAthlete(ctx, planID, athleteID, principal.CenterID, now, event)
}

func (s *TrainingService) Get(ctx context.Context, principal domain.Principal, planID int64) (domain.TrainingPlan, error) {
	if err := requireRole(principal, domain.RoleDirector, domain.RoleCoach); err != nil {
		return domain.TrainingPlan{}, err
	}
	plan, err := s.repo.GetTrainingPlan(ctx, planID)
	if err != nil {
		return domain.TrainingPlan{}, err
	}
	if plan.CenterID != principal.CenterID {
		return domain.TrainingPlan{}, domain.ErrForbidden
	}
	return plan, nil
}
