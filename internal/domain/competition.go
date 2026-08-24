package domain

import (
	"fmt"
	"strings"
	"time"
)

type CompetitionStatus string

const (
	CompetitionDraft     CompetitionStatus = "draft"
	CompetitionOpen      CompetitionStatus = "open"
	CompetitionLocked    CompetitionStatus = "locked"
	CompetitionCompleted CompetitionStatus = "completed"
	CompetitionCancelled CompetitionStatus = "cancelled"
)

type Competition struct {
	ID             int64             `json:"id"`
	HostCenterID   int64             `json:"host_center_id"`
	Name           string            `json:"name"`
	AgeGroup       string            `json:"age_group"`
	RegistrationAt time.Time         `json:"registration_deadline"`
	StartsAt       time.Time         `json:"starts_at"`
	TeamCapacity   int               `json:"team_capacity"`
	Registered     int               `json:"registered"`
	Status         CompetitionStatus `json:"status"`
	Version        int64             `json:"version"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

func (c Competition) Validate(now time.Time) error {
	if c.HostCenterID <= 0 || strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.AgeGroup) == "" {
		return fmt.Errorf("%w: competition identity is incomplete", ErrInvalid)
	}
	if !c.RegistrationAt.After(now) || !c.StartsAt.After(c.RegistrationAt) {
		return fmt.Errorf("%w: registration and start times are invalid", ErrInvalid)
	}
	if c.TeamCapacity < 2 || c.TeamCapacity > 128 {
		return fmt.Errorf("%w: team capacity must be between 2 and 128", ErrInvalid)
	}
	return nil
}

func (c Competition) CanTransition(next CompetitionStatus, now time.Time) bool {
	switch c.Status {
	case CompetitionDraft:
		return next == CompetitionOpen || next == CompetitionCancelled
	case CompetitionOpen:
		if next == CompetitionLocked {
			return !now.Before(c.RegistrationAt)
		}
		return next == CompetitionCancelled
	case CompetitionLocked:
		return next == CompetitionCompleted || next == CompetitionCancelled
	default:
		return false
	}
}

type RegistrationStatus string

const (
	RegistrationConfirmed RegistrationStatus = "confirmed"
	RegistrationFrozen    RegistrationStatus = "frozen"
	RegistrationWithdrawn RegistrationStatus = "withdrawn"
)

type Registration struct {
	ID             int64              `json:"id"`
	CompetitionID  int64              `json:"competition_id"`
	CenterID       int64              `json:"center_id"`
	IdempotencyKey string             `json:"-"`
	Status         RegistrationStatus `json:"status"`
	CreatedBy      int64              `json:"created_by"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
}
