package domain

import (
	"fmt"
	"strings"
	"time"
)

type AthleteStatus string

const (
	AthletePending   AthleteStatus = "pending"
	AthleteActive    AthleteStatus = "active"
	AthleteSuspended AthleteStatus = "suspended"
	AthleteGraduated AthleteStatus = "graduated"
)

type Athlete struct {
	ID             int64         `json:"id"`
	CenterID       int64         `json:"center_id"`
	RegistrationNo string        `json:"registration_no"`
	FullName       string        `json:"full_name"`
	BirthDate      time.Time     `json:"birth_date"`
	SchoolName     string        `json:"school_name"`
	GuardianName   string        `json:"guardian_name"`
	Status         AthleteStatus `json:"status"`
	Version        int64         `json:"version"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

func (a Athlete) Validate(now time.Time) error {
	if a.CenterID <= 0 || strings.TrimSpace(a.RegistrationNo) == "" || strings.TrimSpace(a.FullName) == "" {
		return fmt.Errorf("%w: athlete identity is incomplete", ErrInvalid)
	}
	if a.BirthDate.IsZero() || !a.BirthDate.Before(now) {
		return fmt.Errorf("%w: birth date must be in the past", ErrInvalid)
	}
	if strings.TrimSpace(a.SchoolName) == "" || strings.TrimSpace(a.GuardianName) == "" {
		return fmt.Errorf("%w: education and guardian details are required", ErrInvalid)
	}
	if a.Status == "" {
		a.Status = AthletePending
	}
	return nil
}

func (a Athlete) CanTransition(next AthleteStatus) bool {
	switch a.Status {
	case AthletePending:
		return next == AthleteActive || next == AthleteSuspended
	case AthleteActive:
		return next == AthleteSuspended || next == AthleteGraduated
	case AthleteSuspended:
		return next == AthleteActive || next == AthleteGraduated
	case AthleteGraduated:
		return false
	default:
		return false
	}
}

func (a Athlete) AgeAt(at time.Time) int {
	years := at.Year() - a.BirthDate.Year()
	birthday := time.Date(at.Year(), a.BirthDate.Month(), a.BirthDate.Day(), 0, 0, 0, 0, at.Location())
	if at.Before(birthday) {
		years--
	}
	return years
}

type EducationReviewStatus string

const (
	EducationPending  EducationReviewStatus = "pending"
	EducationApproved EducationReviewStatus = "approved"
	EducationRejected EducationReviewStatus = "rejected"
)

type EducationReview struct {
	ID         int64                 `json:"id"`
	AthleteID  int64                 `json:"athlete_id"`
	Term       string                `json:"term"`
	Attendance int                   `json:"attendance_percent"`
	Status     EducationReviewStatus `json:"status"`
	Notes      string                `json:"notes"`
	ReviewedBy *int64                `json:"reviewed_by,omitempty"`
	ReviewedAt *time.Time            `json:"reviewed_at,omitempty"`
	CreatedAt  time.Time             `json:"created_at"`
}

func (r EducationReview) Validate() error {
	if r.AthleteID <= 0 || strings.TrimSpace(r.Term) == "" {
		return fmt.Errorf("%w: review athlete and term are required", ErrInvalid)
	}
	if r.Attendance < 0 || r.Attendance > 100 {
		return fmt.Errorf("%w: attendance must be between 0 and 100", ErrInvalid)
	}
	return nil
}
