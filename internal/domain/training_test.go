package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func trainingPlan(now time.Time) domain.TrainingPlan {
	return domain.TrainingPlan{
		CenterID: 1, CoachID: 2, Title: "Technical development", AgeGroup: "U15",
		Venue: "Pitch 3", StartsAt: now.Add(24 * time.Hour), EndsAt: now.Add(26 * time.Hour),
		Capacity: 20, Status: domain.PlanDraft, Version: 1,
	}
}

func TestTrainingPlanValidate(t *testing.T) {
	now := time.Date(2026, 8, 24, 1, 0, 0, 0, time.UTC)
	valid := trainingPlan(now)
	if err := valid.Validate(now); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	tests := []struct {
		name string
		edit func(*domain.TrainingPlan)
	}{
		{"center", func(p *domain.TrainingPlan) { p.CenterID = 0 }},
		{"coach", func(p *domain.TrainingPlan) { p.CoachID = 0 }},
		{"title", func(p *domain.TrainingPlan) { p.Title = "" }},
		{"venue", func(p *domain.TrainingPlan) { p.Venue = " " }},
		{"past", func(p *domain.TrainingPlan) { p.StartsAt = now.Add(-time.Hour) }},
		{"reverse", func(p *domain.TrainingPlan) { p.EndsAt = p.StartsAt }},
		{"zero capacity", func(p *domain.TrainingPlan) { p.Capacity = 0 }},
		{"large capacity", func(p *domain.TrainingPlan) { p.Capacity = 81 }},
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

func TestTrainingStateMachine(t *testing.T) {
	tests := []struct {
		from domain.PlanStatus
		to   domain.PlanStatus
		want bool
	}{
		{domain.PlanDraft, domain.PlanPublished, true},
		{domain.PlanDraft, domain.PlanCancelled, true},
		{domain.PlanDraft, domain.PlanCompleted, false},
		{domain.PlanPublished, domain.PlanCompleted, true},
		{domain.PlanPublished, domain.PlanCancelled, true},
		{domain.PlanPublished, domain.PlanDraft, false},
		{domain.PlanCompleted, domain.PlanCancelled, false},
		{domain.PlanCancelled, domain.PlanPublished, false},
	}
	for _, test := range tests {
		plan := domain.TrainingPlan{Status: test.from}
		if got := plan.CanTransition(test.to); got != test.want {
			t.Errorf("%s -> %s = %v, want %v", test.from, test.to, got, test.want)
		}
	}
}

func TestTrainingPlanAcceptsAgeAndCapacity(t *testing.T) {
	now := time.Date(2026, 8, 24, 1, 0, 0, 0, time.UTC)
	tests := []struct {
		group string
		age   int
		want  bool
	}{
		{"U10", 9, true},
		{"U10", 10, false},
		{"U12", 10, true},
		{"U12", 11, true},
		{"U12", 12, false},
		{"U15", 12, true},
		{"U15", 14, true},
		{"U15", 15, false},
		{"U18", 15, true},
		{"U18", 17, true},
		{"U18", 18, false},
		{"unknown", 14, false},
	}
	for _, test := range tests {
		plan := trainingPlan(now)
		plan.Status = domain.PlanPublished
		plan.AgeGroup = test.group
		if got := plan.Accepts(test.age, now); got != test.want {
			t.Errorf("group %s age %d = %v, want %v", test.group, test.age, got, test.want)
		}
	}
	full := trainingPlan(now)
	full.Status = domain.PlanPublished
	full.Assigned = full.Capacity
	if full.Accepts(13, now) {
		t.Fatal("full plan accepted athlete")
	}
	draft := trainingPlan(now)
	if draft.Accepts(13, now) {
		t.Fatal("draft plan accepted athlete")
	}
	started := trainingPlan(now)
	started.Status = domain.PlanPublished
	if started.Accepts(13, started.StartsAt) {
		t.Fatal("started plan accepted athlete")
	}
}
