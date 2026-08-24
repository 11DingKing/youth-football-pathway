package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

const competitionColumns = `id, host_center_id, name, age_group, registration_deadline, starts_at, team_capacity, registered, status, version, created_at, updated_at`

func (s *Store) CreateCompetition(ctx context.Context, competition domain.Competition, audit domain.AuditEvent) (domain.Competition, error) {
	var competitionID int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO competitions(
            host_center_id, name, age_group, registration_deadline, starts_at, team_capacity,
            registered, status, version, created_at, updated_at
        ) VALUES(?, ?, ?, ?, ?, ?, 0, 'draft', 1, ?, ?)`, competition.HostCenterID,
			competition.Name, competition.AgeGroup, stamp(competition.RegistrationAt), stamp(competition.StartsAt),
			competition.TeamCapacity, stamp(competition.CreatedAt), stamp(competition.UpdatedAt))
		if err != nil {
			return mapError("insert competition", err)
		}
		competitionID, err = result.LastInsertId()
		if err != nil {
			return fmt.Errorf("competition id: %w", err)
		}
		audit.ObjectID = competitionID
		return insertAudit(ctx, tx, audit)
	})
	if err != nil {
		return domain.Competition{}, err
	}
	return s.GetCompetition(ctx, competitionID)
}

func (s *Store) GetCompetition(ctx context.Context, id int64) (domain.Competition, error) {
	competition, err := scanCompetition(s.db.QueryRowContext(ctx, `SELECT `+competitionColumns+` FROM competitions WHERE id = ?`, id))
	return competition, mapError("get competition", err)
}

func (s *Store) TransitionCompetition(ctx context.Context, competitionID int64, next domain.CompetitionStatus, expectedVersion int64, now time.Time, audit domain.AuditEvent) (domain.Competition, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		competition, err := scanCompetition(tx.QueryRowContext(ctx, `SELECT `+competitionColumns+` FROM competitions WHERE id = ?`, competitionID))
		if err != nil {
			return mapError("find competition for transition", err)
		}
		if competition.HostCenterID != audit.CenterID {
			return fmt.Errorf("transition competition: %w", domain.ErrForbidden)
		}
		if competition.Version != expectedVersion {
			return fmt.Errorf("transition competition: %w", domain.ErrVersionConflict)
		}
		if !competition.CanTransition(next, now) {
			return fmt.Errorf("transition competition %s to %s: %w", competition.Status, next, domain.ErrInvalidState)
		}
		result, err := tx.ExecContext(ctx, `UPDATE competitions SET status = ?, version = version + 1, updated_at = ?
            WHERE id = ? AND version = ?`, next, stamp(now), competitionID, expectedVersion)
		if err != nil {
			return mapError("update competition status", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("competition transition affected rows: %w", err)
		}
		if changed != 1 {
			return fmt.Errorf("transition competition: %w", domain.ErrVersionConflict)
		}
		audit.ObjectID = competitionID
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		if next == domain.CompetitionCompleted {
			return insertOutbox(ctx, tx, "competition.completed", fmt.Sprintf(`{"competition_id":%d}`, competitionID), now)
		}
		return nil
	})
	if err != nil {
		return domain.Competition{}, err
	}
	return s.GetCompetition(ctx, competitionID)
}

func (s *Store) RegisterCenter(ctx context.Context, competitionID, centerID int64, idempotencyKey string, actorID int64, now time.Time, audit domain.AuditEvent) (domain.Registration, error) {
	var registrationID int64
	err := s.inTxThen(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT resource_id FROM idempotency_records
            WHERE center_id = ? AND scope = 'competition.register' AND idempotency_key = ?`, centerID, idempotencyKey).Scan(&registrationID); err == nil {
			return nil
		} else if err != sql.ErrNoRows {
			return mapError("read registration idempotency", err)
		}
		result, err := tx.ExecContext(ctx, `UPDATE competitions
            SET registered = registered + 1, version = version + 1, updated_at = ?
            WHERE id = ? AND status = 'open' AND registration_deadline > ? AND registered < team_capacity`,
			stamp(now), competitionID, stamp(now))
		if err != nil {
			return mapError("reserve competition capacity", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("competition capacity affected rows: %w", err)
		}
		if changed != 1 {
			return fmt.Errorf("register center: %w", domain.ErrCapacity)
		}
		result, err = tx.ExecContext(ctx, `INSERT INTO registrations(
            competition_id, center_id, idempotency_key, status, created_by, created_at, updated_at
        ) VALUES(?, ?, ?, 'confirmed', ?, ?, ?)`, competitionID, centerID, idempotencyKey,
			actorID, stamp(now), stamp(now))
		if err != nil {
			return mapError("insert competition registration", err)
		}
		registrationID, err = result.LastInsertId()
		if err != nil {
			return fmt.Errorf("registration id: %w", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO idempotency_records(
            center_id, scope, idempotency_key, resource_type, resource_id, created_at
        ) VALUES(?, 'competition.register', ?, 'registration', ?, ?)`, centerID, idempotencyKey,
			registrationID, stamp(now))
		if err != nil {
			return mapError("record registration idempotency", err)
		}
		return nil
	}, func(tx *sql.Tx) error {
		audit.ObjectID = registrationID
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return insertOutbox(ctx, tx, "competition.registered", fmt.Sprintf(`{"registration_id":%d}`, registrationID), now)
	})
	if err != nil {
		return domain.Registration{}, err
	}
	row := s.db.QueryRowContext(ctx, `SELECT id, competition_id, center_id, idempotency_key, status, created_by, created_at, updated_at
        FROM registrations WHERE id = ?`, registrationID)
	var registration domain.Registration
	var status, created, updated string
	if err := row.Scan(&registration.ID, &registration.CompetitionID, &registration.CenterID,
		&registration.IdempotencyKey, &status, &registration.CreatedBy, &created, &updated); err != nil {
		return domain.Registration{}, mapError("get registration", err)
	}
	registration.Status = domain.RegistrationStatus(status)
	var parseErr error
	if registration.CreatedAt, parseErr = parseStamp(created); parseErr != nil {
		return domain.Registration{}, parseErr
	}
	registration.UpdatedAt, parseErr = parseStamp(updated)
	return registration, parseErr
}
