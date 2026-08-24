package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
)

const athleteColumns = `id, center_id, registration_no, full_name, birth_date, school_name, guardian_name, status, version, created_at, updated_at`

func (s *Store) CreateAthlete(ctx context.Context, athlete domain.Athlete, review domain.EducationReview, audit domain.AuditEvent) (domain.Athlete, error) {
	var athleteID int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO athletes(
            center_id, registration_no, full_name, birth_date, school_name, guardian_name,
            status, version, created_at, updated_at
        ) VALUES(?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`, athlete.CenterID, athlete.RegistrationNo,
			athlete.FullName, stamp(athlete.BirthDate), athlete.SchoolName, athlete.GuardianName,
			athlete.Status, stamp(athlete.CreatedAt), stamp(athlete.UpdatedAt))
		if err != nil {
			return mapError("insert athlete", err)
		}
		athleteID, err = result.LastInsertId()
		if err != nil {
			return fmt.Errorf("athlete id: %w", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO education_reviews(
            athlete_id, term, attendance_percent, status, notes, reviewed_by, reviewed_at, created_at
        ) VALUES(?, ?, ?, ?, ?, NULL, NULL, ?)`, athleteID, review.Term, review.Attendance,
			review.Status, review.Notes, stamp(review.CreatedAt))
		if err != nil {
			return mapError("insert initial education review", err)
		}
		audit.ObjectID = athleteID
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return insertOutbox(ctx, tx, "athlete.registered", fmt.Sprintf(`{"athlete_id":%d}`, athleteID), athlete.CreatedAt)
	})
	if err != nil {
		return domain.Athlete{}, err
	}
	return s.GetAthlete(ctx, athleteID)
}

func (s *Store) GetAthlete(ctx context.Context, id int64) (domain.Athlete, error) {
	athlete, err := scanAthlete(s.db.QueryRowContext(ctx, `SELECT `+athleteColumns+` FROM athletes WHERE id = ?`, id))
	return athlete, mapError("get athlete", err)
}

func (s *Store) ListAthletes(ctx context.Context, filter repository.AthleteFilter) (repository.AthletePage, error) {
	where := []string{"center_id = ?"}
	args := []any{filter.CenterID}
	if filter.Status != "" {
		where = append(where, "status = ?")
		args = append(args, filter.Status)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		where = append(where, "(full_name LIKE ? OR registration_no LIKE ? OR school_name LIKE ?)")
		pattern := "%" + search + "%"
		args = append(args, pattern, pattern, pattern)
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM athletes WHERE `+clause, args...).Scan(&total); err != nil {
		return repository.AthletePage{}, mapError("count athletes", err)
	}
	queryArgs := append(append([]any{}, args...), filter.Limit, filter.Offset)
	rows, err := s.db.QueryContext(ctx, `SELECT `+athleteColumns+` FROM athletes WHERE `+clause+`
        ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return repository.AthletePage{}, mapError("list athletes", err)
	}
	items := make([]domain.Athlete, 0, filter.Limit)
	for rows.Next() {
		item, scanErr := scanAthlete(rows)
		if scanErr != nil {
			return repository.AthletePage{}, mustRowsClose(rows, mapError("scan athlete", scanErr))
		}
		items = append(items, item)
	}
	if err := mustRowsClose(rows, nil); err != nil {
		return repository.AthletePage{}, err
	}
	return repository.AthletePage{Items: items, Total: total, Limit: filter.Limit, Offset: filter.Offset}, nil
}

func (s *Store) ReviewEducation(ctx context.Context, athleteID int64, term string, attendance int, status domain.EducationReviewStatus, notes string, reviewerID int64, now time.Time, audit domain.AuditEvent) (domain.EducationReview, error) {
	var reviewID int64
	err := s.inTxThen(ctx, func(tx *sql.Tx) error {
		var centerID int64
		if err := tx.QueryRowContext(ctx, `SELECT center_id FROM athletes WHERE id = ?`, athleteID).Scan(&centerID); err != nil {
			return mapError("find athlete for education review", err)
		}
		if centerID != audit.CenterID {
			return fmt.Errorf("review education: %w", domain.ErrForbidden)
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO education_reviews(
            athlete_id, term, attendance_percent, status, notes, reviewed_by, reviewed_at, created_at
        ) VALUES(?, ?, ?, ?, ?, ?, ?, ?)
        ON CONFLICT(athlete_id, term) DO UPDATE SET
            attendance_percent = excluded.attendance_percent,
            status = excluded.status,
            notes = excluded.notes,
            reviewed_by = excluded.reviewed_by,
            reviewed_at = excluded.reviewed_at`, athleteID, term, attendance, status,
			notes, reviewerID, stamp(now), stamp(now))
		if err != nil {
			return mapError("review education", err)
		}
		reviewID, err = result.LastInsertId()
		if err != nil || reviewID == 0 {
			if err := tx.QueryRowContext(ctx, `SELECT id FROM education_reviews WHERE athlete_id = ? AND term = ?`, athleteID, term).Scan(&reviewID); err != nil {
				return mapError("resolve education review", err)
			}
		}
		return nil
	}, func(tx *sql.Tx) error {
		audit.ObjectID = athleteID
		return insertAudit(ctx, tx, audit)
	})
	if err != nil {
		return domain.EducationReview{}, err
	}
	return s.getEducationReview(ctx, reviewID)
}

func (s *Store) getEducationReview(ctx context.Context, id int64) (domain.EducationReview, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, athlete_id, term, attendance_percent, status, notes,
        reviewed_by, reviewed_at, created_at FROM education_reviews WHERE id = ?`, id)
	var review domain.EducationReview
	var status, created string
	var reviewedBy sql.NullInt64
	var reviewedAt sql.NullString
	if err := row.Scan(&review.ID, &review.AthleteID, &review.Term, &review.Attendance, &status,
		&review.Notes, &reviewedBy, &reviewedAt, &created); err != nil {
		return domain.EducationReview{}, mapError("get education review", err)
	}
	review.Status = domain.EducationReviewStatus(status)
	if reviewedBy.Valid {
		value := reviewedBy.Int64
		review.ReviewedBy = &value
	}
	var err error
	if review.ReviewedAt, err = nullableStamp(reviewedAt); err != nil {
		return domain.EducationReview{}, err
	}
	review.CreatedAt, err = parseStamp(created)
	return review, err
}

func (s *Store) TransitionAthlete(ctx context.Context, athleteID, centerID int64, next domain.AthleteStatus, expectedVersion int64, now time.Time, audit domain.AuditEvent) (domain.Athlete, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		current, err := scanAthlete(tx.QueryRowContext(ctx, `SELECT `+athleteColumns+` FROM athletes WHERE id = ?`, athleteID))
		if err != nil {
			return mapError("find athlete for transition", err)
		}
		if current.CenterID != centerID {
			return fmt.Errorf("transition athlete: %w", domain.ErrForbidden)
		}
		if current.Version != expectedVersion {
			return fmt.Errorf("transition athlete: %w", domain.ErrVersionConflict)
		}
		if !current.CanTransition(next) {
			return fmt.Errorf("transition athlete %s to %s: %w", current.Status, next, domain.ErrInvalidState)
		}
		if next == domain.AthleteActive {
			var approved int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM education_reviews
                WHERE athlete_id = ? AND status = 'approved' AND attendance_percent >= 80`, athleteID).Scan(&approved); err != nil {
				return mapError("check education approval", err)
			}
			if approved == 0 {
				return fmt.Errorf("activate athlete: %w: approved education review required", domain.ErrInvalidState)
			}
		}
		result, err := tx.ExecContext(ctx, `UPDATE athletes SET status = ?, version = version + 1, updated_at = ?
            WHERE id = ? AND center_id = ? AND version = ?`, next, stamp(now), athleteID, centerID, expectedVersion)
		if err != nil {
			return mapError("update athlete status", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("athlete transition affected rows: %w", err)
		}
		if changed != 1 {
			return fmt.Errorf("transition athlete: %w", domain.ErrVersionConflict)
		}
		audit.ObjectID = athleteID
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return insertOutbox(ctx, tx, "athlete.status_changed", fmt.Sprintf(`{"athlete_id":%d,"status":%q}`, athleteID, next), now)
	})
	if err != nil {
		return domain.Athlete{}, err
	}
	return s.GetAthlete(ctx, athleteID)
}
