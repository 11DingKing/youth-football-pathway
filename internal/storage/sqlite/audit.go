package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func (s *Store) ListAuditEvents(ctx context.Context, centerID int64, limit, offset int) ([]domain.AuditEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, actor_id, center_id, action, object_type,
        object_id, result, request_id, metadata, created_at
        FROM audit_events WHERE center_id = ? ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`,
		centerID, limit, offset)
	if err != nil {
		return nil, mapError("list audit events", err)
	}
	events := make([]domain.AuditEvent, 0, limit)
	for rows.Next() {
		var event domain.AuditEvent
		var created string
		if err := rows.Scan(&event.ID, &event.ActorID, &event.CenterID, &event.Action,
			&event.ObjectType, &event.ObjectID, &event.Result, &event.RequestID,
			&event.Metadata, &created); err != nil {
			return nil, mustRowsClose(rows, mapError("scan audit event", err))
		}
		event.CreatedAt, err = parseStamp(created)
		if err != nil {
			return nil, mustRowsClose(rows, err)
		}
		events = append(events, event)
	}
	if err := mustRowsClose(rows, nil); err != nil {
		return nil, err
	}
	return events, nil
}

func (s *Store) LeaseOutbox(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]domain.OutboxJob, error) {
	jobs := make([]domain.OutboxJob, 0, limit)
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM outbox_jobs
            WHERE (status = 'pending' AND available_at <= ?)
               OR (status = 'leased' AND lease_until <= ?)
            ORDER BY available_at, id LIMIT ?`, stamp(now), stamp(now), limit)
		if err != nil {
			return mapError("select outbox jobs", err)
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return mustRowsClose(rows, mapError("scan outbox id", err))
			}
			ids = append(ids, id)
		}
		if err := mustRowsClose(rows, nil); err != nil {
			return err
		}
		leaseUntil := now.Add(lease)
		for _, id := range ids {
			result, err := tx.ExecContext(ctx, `UPDATE outbox_jobs
                SET status = 'leased', lease_until = ?, attempts = attempts + 1, updated_at = ?
                WHERE id = ? AND ((status = 'pending' AND available_at <= ?) OR (status = 'leased' AND lease_until <= ?))`,
				stamp(leaseUntil), stamp(now), id, stamp(now), stamp(now))
			if err != nil {
				return mapError("lease outbox job", err)
			}
			changed, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if changed == 0 {
				continue
			}
			job, err := scanOutbox(tx.QueryRowContext(ctx, `SELECT id, kind, payload, status, attempts,
                available_at, lease_until, last_error, created_at, updated_at FROM outbox_jobs WHERE id = ?`, id))
			if err != nil {
				return err
			}
			jobs = append(jobs, job)
		}
		return nil
	})
	return jobs, err
}

func scanOutbox(row scanner) (domain.OutboxJob, error) {
	var job domain.OutboxJob
	var status, available, created, updated string
	var leaseUntil sql.NullString
	if err := row.Scan(&job.ID, &job.Kind, &job.Payload, &status, &job.Attempts,
		&available, &leaseUntil, &job.LastError, &created, &updated); err != nil {
		return domain.OutboxJob{}, mapError("scan outbox job", err)
	}
	job.Status = domain.OutboxStatus(status)
	var err error
	if job.AvailableAt, err = parseStamp(available); err != nil {
		return domain.OutboxJob{}, err
	}
	if job.LeaseUntil, err = nullableStamp(leaseUntil); err != nil {
		return domain.OutboxJob{}, err
	}
	if job.CreatedAt, err = parseStamp(created); err != nil {
		return domain.OutboxJob{}, err
	}
	job.UpdatedAt, err = parseStamp(updated)
	return job, err
}

func (s *Store) CompleteOutbox(ctx context.Context, id int64, now time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE outbox_jobs SET status = 'delivered', lease_until = NULL,
        last_error = '', updated_at = ? WHERE id = ? AND status = 'leased'`, stamp(now), id)
	if err != nil {
		return mapError("complete outbox job", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return mapError("complete outbox job", sql.ErrNoRows)
	}
	return nil
}

func (s *Store) FailOutbox(ctx context.Context, id int64, message string, availableAt, now time.Time, permanent bool) error {
	status := domain.OutboxPending
	if permanent {
		status = domain.OutboxDead
	}
	result, err := s.db.ExecContext(ctx, `UPDATE outbox_jobs SET status = ?, available_at = ?, lease_until = NULL,
        last_error = ?, updated_at = ? WHERE id = ? AND status = 'leased'`, status, stamp(availableAt), message, stamp(now), id)
	if err != nil {
		return mapError("fail outbox job", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return mapError("fail outbox job", sql.ErrNoRows)
	}
	return nil
}
