package domain_test

import (
	"errors"
	"testing"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func TestDisciplineCaseValidate(t *testing.T) {
	valid := domain.DisciplineCase{CenterID: 1, AthleteID: 2, OpenedBy: 3, Reason: "serious misconduct", Status: domain.CaseOpen}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid case rejected: %v", err)
	}
	tests := []struct {
		name string
		edit func(*domain.DisciplineCase)
	}{
		{"center", func(c *domain.DisciplineCase) { c.CenterID = 0 }},
		{"athlete", func(c *domain.DisciplineCase) { c.AthleteID = 0 }},
		{"officer", func(c *domain.DisciplineCase) { c.OpenedBy = 0 }},
		{"reason", func(c *domain.DisciplineCase) { c.Reason = " " }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := valid
			test.edit(&candidate)
			if err := candidate.Validate(); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestDisciplineStateMachine(t *testing.T) {
	tests := []struct {
		from domain.CaseStatus
		to   domain.CaseStatus
		want bool
	}{
		{domain.CaseOpen, domain.CaseInvestigating, true},
		{domain.CaseOpen, domain.CaseResolved, true},
		{domain.CaseOpen, domain.CaseClosed, false},
		{domain.CaseInvestigating, domain.CaseResolved, true},
		{domain.CaseInvestigating, domain.CaseAppealed, false},
		{domain.CaseResolved, domain.CaseAppealed, true},
		{domain.CaseResolved, domain.CaseClosed, true},
		{domain.CaseAppealed, domain.CaseInvestigating, true},
		{domain.CaseAppealed, domain.CaseClosed, true},
		{domain.CaseClosed, domain.CaseOpen, false},
		{"unknown", domain.CaseOpen, false},
	}
	for _, test := range tests {
		item := domain.DisciplineCase{Status: test.from}
		if got := item.CanTransition(test.to); got != test.want {
			t.Errorf("%s -> %s = %v, want %v", test.from, test.to, got, test.want)
		}
	}
}
