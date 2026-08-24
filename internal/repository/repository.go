package repository

import (
	"context"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

type AthleteFilter struct {
	CenterID int64
	Status   domain.AthleteStatus
	Search   string
	Limit    int
	Offset   int
}

type AthletePage struct {
	Items  []domain.Athlete `json:"items"`
	Total  int              `json:"total"`
	Limit  int              `json:"limit"`
	Offset int              `json:"offset"`
}

type Repository interface {
	Ping(context.Context) error
	Close() error
	Bootstrap(context.Context, string, string, string, string, domain.Role, string, time.Time) (domain.User, error)
	CreateUser(context.Context, domain.User) (domain.User, error)
	FindUserByEmail(context.Context, string) (domain.User, error)
	CreateSession(context.Context, int64, string, time.Time, time.Time) (domain.Session, error)
	ResolveSession(context.Context, string, time.Time) (domain.Principal, error)
	RevokeSession(context.Context, int64, time.Time) error
	RevokeExpiredSessions(context.Context, time.Time) (int64, error)

	CreateAthlete(context.Context, domain.Athlete, domain.EducationReview, domain.AuditEvent) (domain.Athlete, error)
	GetAthlete(context.Context, int64) (domain.Athlete, error)
	ListAthletes(context.Context, AthleteFilter) (AthletePage, error)
	ReviewEducation(context.Context, int64, string, int, domain.EducationReviewStatus, string, int64, time.Time, domain.AuditEvent) (domain.EducationReview, error)
	TransitionAthlete(context.Context, int64, int64, domain.AthleteStatus, int64, time.Time, domain.AuditEvent) (domain.Athlete, error)

	CreateTrainingPlan(context.Context, domain.TrainingPlan, domain.AuditEvent) (domain.TrainingPlan, error)
	GetTrainingPlan(context.Context, int64) (domain.TrainingPlan, error)
	TransitionTrainingPlan(context.Context, int64, int64, domain.PlanStatus, int64, time.Time, domain.AuditEvent) (domain.TrainingPlan, error)
	AssignAthlete(context.Context, int64, int64, int64, time.Time, domain.AuditEvent) (domain.PlanAssignment, error)

	CreateCompetition(context.Context, domain.Competition, domain.AuditEvent) (domain.Competition, error)
	GetCompetition(context.Context, int64) (domain.Competition, error)
	TransitionCompetition(context.Context, int64, domain.CompetitionStatus, int64, time.Time, domain.AuditEvent) (domain.Competition, error)
	RegisterCenter(context.Context, int64, int64, string, int64, time.Time, domain.AuditEvent) (domain.Registration, error)

	OpenDisciplineCase(context.Context, domain.DisciplineCase, time.Time, domain.AuditEvent) (domain.DisciplineCase, error)
	GetDisciplineCase(context.Context, int64) (domain.DisciplineCase, error)
	TransitionDisciplineCase(context.Context, int64, domain.CaseStatus, string, int64, int64, time.Time, domain.AuditEvent) (domain.DisciplineCase, error)

	ListAuditEvents(context.Context, int64, int, int) ([]domain.AuditEvent, error)
	LeaseOutbox(context.Context, time.Time, time.Duration, int) ([]domain.OutboxJob, error)
	CompleteOutbox(context.Context, int64, time.Time) error
	FailOutbox(context.Context, int64, string, time.Time, time.Time, bool) error
}
