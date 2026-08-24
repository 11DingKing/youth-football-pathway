package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func competition(now time.Time) domain.Competition {
	return domain.Competition{
		HostCenterID: 1, Name: "Beijing Youth Cup", AgeGroup: "U15",
		RegistrationAt: now.Add(48 * time.Hour), StartsAt: now.Add(7 * 24 * time.Hour),
		TeamCapacity: 16, Status: domain.CompetitionDraft, Version: 1,
	}
}

func TestCompetitionValidate(t *testing.T) {
	now := time.Date(2026, 8, 24, 0, 0, 0, 0, time.UTC)
	valid := competition(now)
	if err := valid.Validate(now); err != nil {
		t.Fatalf("valid competition rejected: %v", err)
	}
	tests := []struct {
		name string
		edit func(*domain.Competition)
	}{
		{"host", func(c *domain.Competition) { c.HostCenterID = 0 }},
		{"name", func(c *domain.Competition) { c.Name = "" }},
		{"group", func(c *domain.Competition) { c.AgeGroup = "" }},
		{"deadline", func(c *domain.Competition) { c.RegistrationAt = now }},
		{"start", func(c *domain.Competition) { c.StartsAt = c.RegistrationAt }},
		{"small capacity", func(c *domain.Competition) { c.TeamCapacity = 1 }},
		{"large capacity", func(c *domain.Competition) { c.TeamCapacity = 129 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := valid
			test.edit(&candidate)
			if err := candidate.Validate(now); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestCompetitionStateMachineHonorsDeadline(t *testing.T) {
	now := time.Date(2026, 8, 24, 0, 0, 0, 0, time.UTC)
	draft := competition(now)
	if !draft.CanTransition(domain.CompetitionOpen, now) || !draft.CanTransition(domain.CompetitionCancelled, now) {
		t.Fatal("draft should open or cancel")
	}
	if draft.CanTransition(domain.CompetitionCompleted, now) {
		t.Fatal("draft should not complete")
	}
	opened := competition(now)
	opened.Status = domain.CompetitionOpen
	if opened.CanTransition(domain.CompetitionLocked, now) {
		t.Fatal("competition locked before deadline")
	}
	if !opened.CanTransition(domain.CompetitionLocked, opened.RegistrationAt) {
		t.Fatal("competition should lock at deadline")
	}
	if !opened.CanTransition(domain.CompetitionCancelled, now) {
		t.Fatal("open competition should cancel")
	}
	locked := competition(now)
	locked.Status = domain.CompetitionLocked
	if !locked.CanTransition(domain.CompetitionCompleted, now) {
		t.Fatal("locked competition should complete")
	}
	if locked.CanTransition(domain.CompetitionOpen, now) {
		t.Fatal("locked competition should not reopen")
	}
	completed := competition(now)
	completed.Status = domain.CompetitionCompleted
	if completed.CanTransition(domain.CompetitionCancelled, now) {
		t.Fatal("completed competition should be terminal")
	}
}
