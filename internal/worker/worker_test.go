package worker_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/storage/sqlite"
	"github.com/11DingKing/youth-football-pathway/internal/worker"
)

type controlledDeliverer struct {
	mu        sync.Mutex
	failures  int
	delivered []domain.OutboxJob
	block     bool
}

func (d *controlledDeliverer) Deliver(ctx context.Context, job domain.OutboxJob) error {
	d.mu.Lock()
	if d.failures > 0 {
		d.failures--
		d.mu.Unlock()
		return errors.New("controlled delivery failure")
	}
	if d.block {
		d.mu.Unlock()
		<-ctx.Done()
		return ctx.Err()
	}
	d.delivered = append(d.delivered, job)
	d.mu.Unlock()
	return nil
}

func (d *controlledDeliverer) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.delivered)
}

func workerStore(t *testing.T) (*sqlite.Store, *clock.Manual) {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Date(2026, 8, 24, 9, 0, 0, 0, time.UTC)
	manual := clock.NewManual(now)
	user, err := store.Bootstrap(ctx, "Center", "Haidian", "Asia/Shanghai",
		"director@example.test", domain.RoleDirector, "hash", now)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	athlete := domain.Athlete{
		CenterID: user.CenterID, RegistrationNo: "WORKER-001", FullName: "Worker Athlete",
		BirthDate: time.Date(2012, 1, 1, 0, 0, 0, 0, time.UTC), SchoolName: "School",
		GuardianName: "Guardian", Status: domain.AthletePending, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	review := domain.EducationReview{Term: "2026-autumn", Attendance: 90, Status: domain.EducationPending, CreatedAt: now}
	audit := domain.AuditEvent{ActorID: user.ID, CenterID: user.CenterID, Action: "athlete.register",
		ObjectType: "athlete", Result: "success", RequestID: "worker-test", Metadata: "{}", CreatedAt: now}
	if _, err := store.CreateAthlete(ctx, athlete, review, audit); err != nil {
		t.Fatalf("create outbox source: %v", err)
	}
	return store, manual
}

func newWorker(store *sqlite.Store, manual *clock.Manual, deliverer worker.Deliverer, maxRetries int) *worker.Worker {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return worker.New(store, manual, deliverer, logger, worker.Config{
		Interval:   10 * time.Millisecond,
		Lease:      30 * time.Second,
		BatchSize:  10,
		MaxRetries: maxRetries,
		MaxBackoff: time.Minute,
	})
}

func TestProcessOnceDeliversAndAcknowledgesJob(t *testing.T) {
	store, manual := workerStore(t)
	deliverer := &controlledDeliverer{}
	processor := newWorker(store, manual, deliverer, 3)
	if err := processor.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("process once: %v", err)
	}
	if deliverer.count() != 1 {
		t.Fatalf("delivered count = %d", deliverer.count())
	}
	manual.Advance(time.Minute)
	if err := processor.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("process delivered queue: %v", err)
	}
	if deliverer.count() != 1 {
		t.Fatalf("delivered job repeated, count = %d", deliverer.count())
	}
}

func TestProcessOnceRetriesWithBackoffThenSucceeds(t *testing.T) {
	store, manual := workerStore(t)
	deliverer := &controlledDeliverer{failures: 1}
	processor := newWorker(store, manual, deliverer, 3)
	if err := processor.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("first process: %v", err)
	}
	if deliverer.count() != 0 {
		t.Fatal("failed delivery counted as success")
	}
	manual.Advance(500 * time.Millisecond)
	if err := processor.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("process before backoff: %v", err)
	}
	if deliverer.count() != 0 {
		t.Fatal("job retried before one-second backoff")
	}
	manual.Advance(500 * time.Millisecond)
	if err := processor.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("retry process: %v", err)
	}
	if deliverer.count() != 1 {
		t.Fatalf("retry did not deliver, count = %d", deliverer.count())
	}
}

func TestMaxRetriesMovesJobToPermanentFailure(t *testing.T) {
	store, manual := workerStore(t)
	deliverer := &controlledDeliverer{failures: 10}
	processor := newWorker(store, manual, deliverer, 2)
	if err := processor.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("first failure: %v", err)
	}
	manual.Advance(time.Second)
	if err := processor.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("second failure: %v", err)
	}
	manual.Advance(time.Hour)
	if err := processor.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("process dead queue: %v", err)
	}
	if deliverer.failures != 8 {
		t.Fatalf("dead job retried, remaining failures = %d", deliverer.failures)
	}
	jobs, err := store.LeaseOutbox(context.Background(), manual.Now(), time.Minute, 10)
	if err != nil {
		t.Fatalf("inspect leaseable jobs: %v", err)
	}
	if len(jobs) != 0 {
		t.Fatalf("dead jobs remained leaseable: %#v", jobs)
	}
}

func TestProcessOncePropagatesCancellationDuringDelivery(t *testing.T) {
	store, manual := workerStore(t)
	deliverer := &controlledDeliverer{block: true}
	processor := newWorker(store, manual, deliverer, 3)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- processor.ProcessOnce(ctx) }()
	time.Sleep(10 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}

func TestRunStopsGracefullyWhenContextIsCanceled(t *testing.T) {
	store, manual := workerStore(t)
	deliverer := &controlledDeliverer{}
	processor := newWorker(store, manual, deliverer, 3)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- processor.Run(ctx) }()
	deadline := time.Now().Add(time.Second)
	for deliverer.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if deliverer.count() != 1 {
		t.Fatal("worker did not perform initial pass")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("run error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}
