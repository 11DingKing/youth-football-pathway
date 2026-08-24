package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

const caseColumns = `id, center_id, athlete_id, competition_id, reason, status, resolution, opened_by, resolved_by, version, created_at, updated_at`

func (s *Store) OpenDisciplineCase(ctx context.Context, item domain.DisciplineCase, now time.Time, audit domain.AuditEvent) (domain.DisciplineCase, error) {
	var caseID int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		athlete, err := scanAthlete(tx.QueryRowContext(ctx, `SELECT `+athleteColumns+` FROM athletes WHERE id = ?`, item.AthleteID))
		if err != nil {
			return mapError("find athlete for discipline case", err)
		}
		if athlete.CenterID != item.CenterID {
			return fmt.Errorf("open discipline case: %w", domain.ErrForbidden)
		}
		var openCases int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM discipline_cases
            WHERE athlete_id = ? AND status IN ('open', 'investigating', 'appealed')`, item.AthleteID).Scan(&openCases); err != nil {
			return mapError("check open discipline cases", err)
		}
		if openCases != 0 {
			return fmt.Errorf("open discipline case: %w", domain.ErrConflict)
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO discipline_cases(
            center_id, athlete_id, competition_id, reason, status, resolution, opened_by,
            resolved_by, version, created_at, updated_at
        ) VALUES(?, ?, ?, ?, 'open', '', ?, NULL, 1, ?, ?)`, item.CenterID, item.AthleteID,
			item.CompetitionID, item.Reason, item.OpenedBy, stamp(now), stamp(now))
		if err != nil {
			return mapError("insert discipline case", err)
		}
		caseID, err = result.LastInsertId()
		if err != nil {
			return fmt.Errorf("discipline case id: %w", err)
		}
		if athlete.Status != domain.AthleteGraduated {
			result, err = tx.ExecContext(ctx, `UPDATE athletes SET status = 'suspended', version = version + 1, updated_at = ?
                WHERE id = ? AND version = ?`, stamp(now), athlete.ID, athlete.Version)
			if err != nil {
				return mapError("suspend athlete for discipline case", err)
			}
			changed, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("suspend athlete affected rows: %w", err)
			}
			if changed != 1 {
				return fmt.Errorf("open discipline case: %w", domain.ErrVersionConflict)
			}
		}
		if item.CompetitionID != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE registrations SET status = 'frozen', updated_at = ?
                WHERE competition_id = ? AND center_id = ? AND status = 'confirmed'`, stamp(now), *item.CompetitionID, item.CenterID); err != nil {
				return mapError("freeze competition registration", err)
			}
		}
		audit.ObjectID = caseID
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return insertOutbox(ctx, tx, "discipline.opened", fmt.Sprintf(`{"case_id":%d}`, caseID), now)
	})
	if err != nil {
		return domain.DisciplineCase{}, err
	}
	return s.GetDisciplineCase(ctx, caseID)
}

func (s *Store) GetDisciplineCase(ctx context.Context, id int64) (domain.DisciplineCase, error) {
	item, err := scanCase(s.db.QueryRowContext(ctx, `SELECT `+caseColumns+` FROM discipline_cases WHERE id = ?`, id))
	return item, mapError("get discipline case", err)
}

func (s *Store) TransitionDisciplineCase(ctx context.Context, caseID int64, next domain.CaseStatus, resolution string, expectedVersion, actorID int64, now time.Time, audit domain.AuditEvent) (domain.DisciplineCase, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		item, err := scanCase(tx.QueryRowContext(ctx, `SELECT `+caseColumns+` FROM discipline_cases WHERE id = ?`, caseID))
		if err != nil {
			return mapError("find discipline case for transition", err)
		}
		if item.CenterID != audit.CenterID {
			return fmt.Errorf("transition discipline case: %w", domain.ErrForbidden)
		}
		if item.Version != expectedVersion {
			return fmt.Errorf("transition discipline case: %w", domain.ErrVersionConflict)
		}
		if !item.CanTransition(next) {
			return fmt.Errorf("transition discipline case %s to %s: %w", item.Status, next, domain.ErrInvalidState)
		}
		if (next == domain.CaseResolved || next == domain.CaseClosed) && strings.TrimSpace(resolution) == "" {
			return fmt.Errorf("transition discipline case: %w: resolution required", domain.ErrInvalid)
		}
		var resolvedBy any
		if next == domain.CaseResolved || next == domain.CaseClosed {
			resolvedBy = actorID
		}
		result, err := tx.ExecContext(ctx, `UPDATE discipline_cases
            SET status = ?, resolution = ?, resolved_by = ?, version = version + 1, updated_at = ?
            WHERE id = ? AND version = ?`, next, resolution, resolvedBy, stamp(now), caseID, expectedVersion)
		if err != nil {
			return mapError("update discipline case", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("discipline transition affected rows: %w", err)
		}
		if changed != 1 {
			return fmt.Errorf("transition discipline case: %w", domain.ErrVersionConflict)
		}
		if next == domain.CaseClosed && strings.EqualFold(strings.TrimSpace(resolution), "cleared") {
			if _, err := tx.ExecContext(ctx, `UPDATE athletes SET status = 'active', version = version + 1, updated_at = ?
                WHERE id = ? AND status = 'suspended'`, stamp(now), item.AthleteID); err != nil {
				return mapError("restore athlete after cleared case", err)
			}
			if item.CompetitionID != nil {
				if _, err := tx.ExecContext(ctx, `UPDATE registrations SET status = 'confirmed', updated_at = ?
                    WHERE competition_id = ? AND center_id = ? AND status = 'frozen'`, stamp(now), *item.CompetitionID, item.CenterID); err != nil {
					return mapError("restore competition registration", err)
				}
			}
		}
		// The audit trail and outbox event must commit in the same transaction as
		// the state mutation. Writing them in a separate transaction (the old
		// inTxThen pattern) left the case closed, the athlete active, and the
		// registration confirmed even when this event write failed, so a failing
		// finalize step polluted state while the API reported an error.
		audit.ObjectID = caseID
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return insertOutbox(ctx, tx, "discipline.status_changed", fmt.Sprintf(`{"case_id":%d,"status":%q}`, caseID, next), now)
	})
	if err != nil {
		return domain.DisciplineCase{}, err
	}
	return s.GetDisciplineCase(ctx, caseID)
}
