package worker

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
)

type Deliverer interface {
	Deliver(context.Context, domain.OutboxJob) error
}

type Config struct {
	Interval   time.Duration
	Lease      time.Duration
	BatchSize  int
	MaxRetries int
	MaxBackoff time.Duration
}

type Worker struct {
	repo      repository.Repository
	clock     clock.Clock
	deliverer Deliverer
	logger    *slog.Logger
	config    Config
}

func New(repo repository.Repository, c clock.Clock, deliverer Deliverer, logger *slog.Logger, config Config) *Worker {
	if config.BatchSize <= 0 {
		config.BatchSize = 20
	}
	if config.MaxBackoff <= 0 {
		config.MaxBackoff = time.Minute
	}
	return &Worker{repo: repo, clock: c, deliverer: deliverer, logger: logger, config: config}
}

func (w *Worker) Run(ctx context.Context) error {
	if err := w.ProcessOnce(ctx); err != nil && ctx.Err() == nil {
		w.logger.Error("initial outbox pass failed", "error", err)
	}
	ticker := time.NewTicker(w.config.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := w.ProcessOnce(ctx); err != nil && ctx.Err() == nil {
				w.logger.Error("outbox pass failed", "error", err)
			}
		}
	}
}

func (w *Worker) ProcessOnce(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := w.clock.Now()
	jobs, err := w.repo.LeaseOutbox(ctx, now, w.config.Lease, w.config.BatchSize)
	if err != nil {
		return fmt.Errorf("lease outbox: %w", err)
	}
	var firstErr error
	for _, job := range jobs {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := w.deliverer.Deliver(ctx, job)
		completedAt := w.clock.Now()
		if err == nil {
			if completeErr := w.repo.CompleteOutbox(ctx, job.ID, completedAt); completeErr != nil && firstErr == nil {
				firstErr = completeErr
			}
			continue
		}
		permanent := job.Attempts >= w.config.MaxRetries
		availableAt := completedAt.Add(w.backoff(job.Attempts))
		if failErr := w.repo.FailOutbox(ctx, job.ID, err.Error(), availableAt, completedAt, permanent); failErr != nil && firstErr == nil {
			firstErr = failErr
		}
		w.logger.Warn("outbox delivery failed", "job_id", job.ID, "kind", job.Kind,
			"attempt", job.Attempts, "permanent", permanent, "error", err)
	}
	return firstErr
}

func (w *Worker) backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	seconds := math.Pow(2, float64(attempt-1))
	duration := time.Duration(seconds) * time.Second
	if duration > w.config.MaxBackoff {
		return w.config.MaxBackoff
	}
	return duration
}
