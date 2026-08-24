package domain

import (
	"fmt"
	"strings"
	"time"
)

type PlanStatus string

const (
	PlanDraft     PlanStatus = "draft"
	PlanPublished PlanStatus = "published"
	PlanCompleted PlanStatus = "completed"
	PlanCancelled PlanStatus = "cancelled"
)

type TrainingPlan struct {
	ID        int64      `json:"id"`
	CenterID  int64      `json:"center_id"`
	CoachID   int64      `json:"coach_id"`
	Title     string     `json:"title"`
	AgeGroup  string     `json:"age_group"`
	Venue     string     `json:"venue"`
	StartsAt  time.Time  `json:"starts_at"`
	EndsAt    time.Time  `json:"ends_at"`
	Capacity  int        `json:"capacity"`
	Assigned  int        `json:"assigned"`
	Status    PlanStatus `json:"status"`
	Version   int64      `json:"version"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (p TrainingPlan) Validate(now time.Time) error {
	if p.CenterID <= 0 || p.CoachID <= 0 || strings.TrimSpace(p.Title) == "" || strings.TrimSpace(p.Venue) == "" {
		return fmt.Errorf("%w: plan identity is incomplete", ErrInvalid)
	}
	if !p.StartsAt.After(now) || !p.EndsAt.After(p.StartsAt) {
		return fmt.Errorf("%w: plan time range is invalid", ErrInvalid)
	}
	if p.Capacity < 1 || p.Capacity > 80 {
		return fmt.Errorf("%w: capacity must be between 1 and 80", ErrInvalid)
	}
	return nil
}

func (p TrainingPlan) CanTransition(next PlanStatus) bool {
	switch p.Status {
	case PlanDraft:
		return next == PlanPublished || next == PlanCancelled
	case PlanPublished:
		return next == PlanCompleted || next == PlanCancelled
	default:
		return false
	}
}

func (p TrainingPlan) Accepts(age int, at time.Time) bool {
	if p.Status != PlanPublished || !at.Before(p.StartsAt) || p.Assigned >= p.Capacity {
		return false
	}
	switch p.AgeGroup {
	case "U10":
		return age < 10
	case "U12":
		return age >= 10 && age < 12
	case "U15":
		return age >= 12 && age < 15
	case "U18":
		return age >= 15 && age < 18
	default:
		return false
	}
}

type AssignmentStatus string

const (
	AssignmentEnrolled  AssignmentStatus = "enrolled"
	AssignmentAttended  AssignmentStatus = "attended"
	AssignmentExcused   AssignmentStatus = "excused"
	AssignmentWithdrawn AssignmentStatus = "withdrawn"
)

type PlanAssignment struct {
	ID        int64            `json:"id"`
	PlanID    int64            `json:"plan_id"`
	AthleteID int64            `json:"athlete_id"`
	Status    AssignmentStatus `json:"status"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
}
