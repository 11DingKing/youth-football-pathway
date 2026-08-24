package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/repository"
	"github.com/11DingKing/youth-football-pathway/internal/service"
)

func TestCanceledAthleteRegistrationDoesNotCommitAnyWorkflowState(t *testing.T) {
	env := newServiceEnvironment(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, registerErr := env.athletes.Register(ctx, env.coach, service.RegisterAthleteInput{
		RegistrationNo: "CANCELLED-001",
		FullName:       "Canceled Registration Athlete",
		BirthDate:      time.Date(2012, 5, 12, 0, 0, 0, 0, time.UTC),
		SchoolName:     "Cancellation School",
		GuardianName:   "Cancellation Guardian",
		Term:           "2026-autumn",
		Attendance:     93,
	}, "canceled-registration")

	page, err := env.store.ListAthletes(context.Background(), repository.AthleteFilter{CenterID: env.coach.CenterID, Limit: 10})
	if err != nil {
		t.Fatalf("list athletes after cancellation: %v", err)
	}
	events, err := env.store.ListAuditEvents(context.Background(), env.coach.CenterID, 10, 0)
	if err != nil {
		t.Fatalf("list audit after cancellation: %v", err)
	}
	jobs, err := env.store.LeaseOutbox(context.Background(), env.clock.Now(), time.Minute, 10)
	if err != nil {
		t.Fatalf("list outbox after cancellation: %v", err)
	}
	if !errors.Is(registerErr, context.Canceled) || page.Total != 0 || len(events) != 0 || len(jobs) != 0 {
		t.Fatalf("canceled registration leaked durable workflow state: err=%v athletes=%d audits=%d outbox=%d", registerErr, page.Total, len(events), len(jobs))
	}
}
