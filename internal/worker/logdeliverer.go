package worker

import (
	"context"
	"log/slog"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

type LogDeliverer struct {
	logger *slog.Logger
}

func NewLogDeliverer(logger *slog.Logger) *LogDeliverer {
	return &LogDeliverer{logger: logger}
}

func (d *LogDeliverer) Deliver(ctx context.Context, job domain.OutboxJob) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.logger.InfoContext(ctx, "domain notification delivered", "job_id", job.ID, "kind", job.Kind)
	return nil
}
