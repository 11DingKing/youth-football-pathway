package domain

import (
	"fmt"
	"strings"
	"time"
)

type CaseStatus string

const (
	CaseOpen          CaseStatus = "open"
	CaseInvestigating CaseStatus = "investigating"
	CaseResolved      CaseStatus = "resolved"
	CaseAppealed      CaseStatus = "appealed"
	CaseClosed        CaseStatus = "closed"
)

type DisciplineCase struct {
	ID            int64      `json:"id"`
	CenterID      int64      `json:"center_id"`
	AthleteID     int64      `json:"athlete_id"`
	CompetitionID *int64     `json:"competition_id,omitempty"`
	Reason        string     `json:"reason"`
	Status        CaseStatus `json:"status"`
	Resolution    string     `json:"resolution"`
	OpenedBy      int64      `json:"opened_by"`
	ResolvedBy    *int64     `json:"resolved_by,omitempty"`
	Version       int64      `json:"version"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (c DisciplineCase) Validate() error {
	if c.CenterID <= 0 || c.AthleteID <= 0 || c.OpenedBy <= 0 || strings.TrimSpace(c.Reason) == "" {
		return fmt.Errorf("%w: discipline case is incomplete", ErrInvalid)
	}
	return nil
}

func (c DisciplineCase) CanTransition(next CaseStatus) bool {
	switch c.Status {
	case CaseOpen:
		return next == CaseInvestigating || next == CaseResolved
	case CaseInvestigating:
		return next == CaseResolved
	case CaseResolved:
		return next == CaseAppealed || next == CaseClosed
	case CaseAppealed:
		return next == CaseInvestigating || next == CaseClosed
	default:
		return false
	}
}
