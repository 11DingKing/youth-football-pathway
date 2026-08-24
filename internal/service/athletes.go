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
	"github.com/11DingKing/youth-football-pathway/internal/requestctx"
)

type AthleteService struct {
	repo  repository.Repository
	clock clock.Clock
}

type RegisterAthleteInput struct {
	RegistrationNo string    `json:"registration_no"`
	FullName       string    `json:"full_name"`
	BirthDate      time.Time `json:"birth_date"`
	SchoolName     string    `json:"school_name"`
	GuardianName   string    `json:"guardian_name"`
	Term           string    `json:"term"`
	Attendance     int       `json:"attendance_percent"`
}

type EducationReviewInput struct {
	Term       string                       `json:"term"`
	Attendance int                          `json:"attendance_percent"`
	Status     domain.EducationReviewStatus `json:"status"`
	Notes      string                       `json:"notes"`
}

func NewAthleteService(repo repository.Repository, c clock.Clock) *AthleteService {
	return &AthleteService{repo: repo, clock: c}
}

func (s *AthleteService) Register(ctx context.Context, principal domain.Principal, input RegisterAthleteInput, requestID string) (domain.Athlete, error) {
	if err := requireRole(principal, domain.RoleDirector, domain.RoleCoach); err != nil {
		return domain.Athlete{}, err
	}
	now := s.clock.Now()
	athlete := domain.Athlete{
		CenterID:       principal.CenterID,
		RegistrationNo: strings.ToUpper(strings.TrimSpace(input.RegistrationNo)),
		FullName:       strings.TrimSpace(input.FullName),
		BirthDate:      input.BirthDate,
		SchoolName:     strings.TrimSpace(input.SchoolName),
		GuardianName:   strings.TrimSpace(input.GuardianName),
		Status:         domain.AthletePending,
		Version:        1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := athlete.Validate(now); err != nil {
		return domain.Athlete{}, err
	}
	review := domain.EducationReview{
		Term:       strings.TrimSpace(input.Term),
		Attendance: input.Attendance,
		Status:     domain.EducationPending,
		CreatedAt:  now,
	}
	if review.Term == "" {
		return domain.Athlete{}, fmt.Errorf("register athlete: %w: term required", domain.ErrInvalid)
	}
	event := audit.Event(principal, "athlete.register", "athlete", requestID, map[string]any{"registration_no": athlete.RegistrationNo}, now)
	persistenceContext := requestctx.ForPersistence(ctx)
	return s.repo.CreateAthlete(persistenceContext, athlete, review, event)
}

func (s *AthleteService) ReviewEducation(ctx context.Context, principal domain.Principal, athleteID int64, input EducationReviewInput, requestID string) (domain.EducationReview, error) {
	if err := requireRole(principal, domain.RoleDirector); err != nil {
		return domain.EducationReview{}, err
	}
	review := domain.EducationReview{AthleteID: athleteID, Term: strings.TrimSpace(input.Term), Attendance: input.Attendance, Status: input.Status}
	if err := review.Validate(); err != nil {
		return domain.EducationReview{}, err
	}
	if input.Status != domain.EducationApproved && input.Status != domain.EducationRejected {
		return domain.EducationReview{}, fmt.Errorf("review education: %w: final status required", domain.ErrInvalid)
	}
	now := s.clock.Now()
	event := audit.Event(principal, "education.review", "athlete", requestID, map[string]any{"term": review.Term, "status": review.Status}, now)
	return s.repo.ReviewEducation(ctx, athleteID, review.Term, review.Attendance, review.Status, strings.TrimSpace(input.Notes), principal.ID, now, event)
}

func (s *AthleteService) Transition(ctx context.Context, principal domain.Principal, athleteID int64, next domain.AthleteStatus, version int64, requestID string) (domain.Athlete, error) {
	if err := requireRole(principal, domain.RoleDirector, domain.RoleDisciplineOfficer); err != nil {
		return domain.Athlete{}, err
	}
	now := s.clock.Now()
	event := audit.Event(principal, "athlete.transition", "athlete", requestID, map[string]any{"next": next, "expected_version": version}, now)
	return s.repo.TransitionAthlete(ctx, athleteID, principal.CenterID, next, version, now, event)
}

func (s *AthleteService) Get(ctx context.Context, principal domain.Principal, athleteID int64) (domain.Athlete, error) {
	if err := requireRole(principal, domain.RoleDirector, domain.RoleCoach, domain.RoleDisciplineOfficer); err != nil {
		return domain.Athlete{}, err
	}
	athlete, err := s.repo.GetAthlete(ctx, athleteID)
	if err != nil {
		return domain.Athlete{}, err
	}
	if athlete.CenterID != principal.CenterID {
		return domain.Athlete{}, fmt.Errorf("get athlete: %w", domain.ErrForbidden)
	}
	return athlete, nil
}

func (s *AthleteService) List(ctx context.Context, principal domain.Principal, status domain.AthleteStatus, search string, limit, offset int) (repository.AthletePage, error) {
	if err := requireRole(principal, domain.RoleDirector, domain.RoleCoach, domain.RoleDisciplineOfficer); err != nil {
		return repository.AthletePage{}, err
	}
	limit, offset = normalizePage(limit, offset)
	return s.repo.ListAthletes(ctx, repository.AthleteFilter{CenterID: principal.CenterID, Status: status, Search: strings.TrimSpace(search), Limit: limit, Offset: offset})
}
