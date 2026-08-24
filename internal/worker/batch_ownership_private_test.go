package worker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/storage/sqlite"
)

type splitOutcomeDeliverer struct {
	failureID      int64
	successID      int64
	successStarted chan struct{}
	releaseSuccess chan struct{}
	successDone    chan struct{}
}

func (d *splitOutcomeDeliverer) Deliver(ctx context.Context, job domain.OutboxJob) error {
	switch job.ID {
	case d.failureID:
		select {
		case <-d.successStarted:
			return errors.New("permanent notification rejection")
		case <-ctx.Done():
			return ctx.Err()
		}
	case d.successID:
		close(d.successStarted)
		select {
		case <-d.releaseSuccess:
			close(d.successDone)
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	default:
		return errors.New("unexpected outbox job")
	}
}

func createSecondBatchEvent(t *testing.T, store *sqlite.Store, now time.Time) {
	t.Helper()
	ctx := context.Background()
	user, err := store.Bootstrap(ctx, "Center", "Haidian", "Asia/Shanghai",
		"director@example.test", domain.RoleDirector, "hash", now)
	if err != nil {
		t.Fatalf("read worker user: %v", err)
	}
	athlete := domain.Athlete{
		CenterID: user.CenterID, RegistrationNo: "WORKER-002", FullName: "Second Worker Athlete",
		BirthDate: time.Date(2013, 2, 2, 0, 0, 0, 0, time.UTC), SchoolName: "Second School",
		GuardianName: "Second Guardian", Status: domain.AthletePending, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	review := domain.EducationReview{Term: "2026-autumn", Attendance: 92, Status: domain.EducationPending, CreatedAt: now}
	audit := domain.AuditEvent{ActorID: user.ID, CenterID: user.CenterID, Action: "athlete.register",
		ObjectType: "athlete", Result: "success", RequestID: "batch-private", Metadata: "{}", CreatedAt: now}
	if _, err := store.CreateAthlete(ctx, athlete, review, audit); err != nil {
		t.Fatalf("create second outbox source: %v", err)
	}
}

func TestProcessOncePersistsEveryConcurrentDeliveryOutcome(t *testing.T) {
	store, manual := workerStore(t)
	createSecondBatchEvent(t, store, manual.Now())

	leased, err := store.LeaseOutbox(context.Background(), manual.Now(), 30*time.Second, 10)
	if err != nil || len(leased) != 2 {
		t.Fatalf("prepare two-job batch: jobs=%#v err=%v", leased, err)
	}
	manual.Advance(30 * time.Second)
	deliverer := &splitOutcomeDeliverer{
		failureID: leased[0].ID, successID: leased[1].ID,
		successStarted: make(chan struct{}), releaseSuccess: make(chan struct{}), successDone: make(chan struct{}),
	}
	processor := newWorker(store, manual, deliverer, 2)
	done := make(chan error, 1)
	go func() { done <- processor.ProcessOnce(context.Background()) }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("process concurrent batch: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("batch did not return after the first delivery outcome")
	}
	close(deliverer.releaseSuccess)
	select {
	case <-deliverer.successDone:
	case <-time.After(time.Second):
		t.Fatal("successful concurrent delivery did not finish")
	}

	manual.Advance(30 * time.Second)
	recovery := &controlledDeliverer{}
	if err := newWorker(store, manual, recovery, 2).ProcessOnce(context.Background()); err != nil {
		t.Fatalf("recover expired delivery lease: %v", err)
	}
	if len(recovery.delivered) != 0 {
		t.Fatalf("successfully delivered job was sent again after lease recovery: %#v", recovery.delivered)
	}
}
