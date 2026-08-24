package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

const planColumns = `id, center_id, coach_id, title, age_group, venue, starts_at, ends_at, capacity, assigned, status, version, created_at, updated_at`

func (s *Store) CreateTrainingPlan(ctx context.Context, plan domain.TrainingPlan, audit domain.AuditEvent) (domain.TrainingPlan, error) {
	var planID int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var role string
		var coachCenter int64
		if err := tx.QueryRowContext(ctx, `SELECT role, center_id FROM users WHERE id = ? AND active = 1`, plan.CoachID).Scan(&role, &coachCenter); err != nil {
			return mapError("find plan coach", err)
		}
		if domain.Role(role) != domain.RoleCoach || coachCenter != plan.CenterID {
			return fmt.Errorf("create training plan: %w", domain.ErrForbidden)
		}
		var conflicts int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM training_plans
            WHERE center_id = ? AND venue = ? AND status IN ('draft', 'published')
              AND starts_at < ? AND ends_at > ?`, plan.CenterID, plan.Venue,
			stamp(plan.EndsAt), stamp(plan.StartsAt)).Scan(&conflicts); err != nil {
			return mapError("check venue conflict", err)
		}
		if conflicts != 0 {
			return fmt.Errorf("create training plan: %w: venue is already allocated", domain.ErrConflict)
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO training_plans(
            center_id, coach_id, title, age_group, venue, starts_at, ends_at, capacity,
            assigned, status, version, created_at, updated_at
        ) VALUES(?, ?, ?, ?, ?, ?, ?, ?, 0, 'draft', 1, ?, ?)`, plan.CenterID, plan.CoachID,
			plan.Title, plan.AgeGroup, plan.Venue, stamp(plan.StartsAt), stamp(plan.EndsAt), plan.Capacity,
			stamp(plan.CreatedAt), stamp(plan.UpdatedAt))
		if err != nil {
			return mapError("insert training plan", err)
		}
		planID, err = result.LastInsertId()
		if err != nil {
			return fmt.Errorf("training plan id: %w", err)
		}
		audit.ObjectID = planID
		return insertAudit(ctx, tx, audit)
	})
	if err != nil {
		return domain.TrainingPlan{}, err
	}
	return s.GetTrainingPlan(ctx, planID)
}

func (s *Store) GetTrainingPlan(ctx context.Context, id int64) (domain.TrainingPlan, error) {
	plan, err := scanPlan(s.db.QueryRowContext(ctx, `SELECT `+planColumns+` FROM training_plans WHERE id = ?`, id))
	return plan, mapError("get training plan", err)
}

func (s *Store) TransitionTrainingPlan(ctx context.Context, planID, centerID int64, next domain.PlanStatus, expectedVersion int64, now time.Time, audit domain.AuditEvent) (domain.TrainingPlan, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		plan, err := scanPlan(tx.QueryRowContext(ctx, `SELECT `+planColumns+` FROM training_plans WHERE id = ?`, planID))
		if err != nil {
			return mapError("find plan for transition", err)
		}
		if plan.CenterID != centerID {
			return fmt.Errorf("transition training plan: %w", domain.ErrForbidden)
		}
		if plan.Version != expectedVersion {
			return fmt.Errorf("transition training plan: %w", domain.ErrVersionConflict)
		}
		if !plan.CanTransition(next) {
			return fmt.Errorf("transition training plan %s to %s: %w", plan.Status, next, domain.ErrInvalidState)
		}
		if next == domain.PlanPublished {
			var conflicts int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM training_plans
                WHERE id <> ? AND center_id = ? AND venue = ? AND status = 'published'
                  AND starts_at < ? AND ends_at > ?`, plan.ID, plan.CenterID, plan.Venue,
				stamp(plan.EndsAt), stamp(plan.StartsAt)).Scan(&conflicts); err != nil {
				return mapError("recheck venue conflict", err)
			}
			if conflicts != 0 {
				return fmt.Errorf("publish training plan: %w: venue conflict", domain.ErrConflict)
			}
		}
		result, err := tx.ExecContext(ctx, `UPDATE training_plans
            SET status = ?, version = version + 1, updated_at = ?
            WHERE id = ? AND center_id = ? AND version = ?`, next, stamp(now), planID, centerID, expectedVersion)
		if err != nil {
			return mapError("update training plan status", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("training plan transition affected rows: %w", err)
		}
		if changed != 1 {
			return fmt.Errorf("transition training plan: %w", domain.ErrVersionConflict)
		}
		if next == domain.PlanCompleted {
			if _, err := tx.ExecContext(ctx, `UPDATE plan_assignments SET status = 'attended', updated_at = ?
                WHERE plan_id = ? AND status = 'enrolled'`, stamp(now), planID); err != nil {
				return mapError("complete plan assignments", err)
			}
		}
		audit.ObjectID = planID
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		if next == domain.PlanCompleted {
			return insertOutbox(ctx, tx, "training.completed", fmt.Sprintf(`{"plan_id":%d}`, planID), now)
		}
		return nil
	})
	if err != nil {
		return domain.TrainingPlan{}, err
	}
	return s.GetTrainingPlan(ctx, planID)
}

func (s *Store) AssignAthlete(ctx context.Context, planID, athleteID, centerID int64, now time.Time, audit domain.AuditEvent) (domain.PlanAssignment, error) {
	var assignmentID int64
	err := s.inTxThen(ctx, func(tx *sql.Tx) error {
		plan, err := scanPlan(tx.QueryRowContext(ctx, `SELECT `+planColumns+` FROM training_plans WHERE id = ?`, planID))
		if err != nil {
			return mapError("find plan for assignment", err)
		}
		athlete, err := scanAthlete(tx.QueryRowContext(ctx, `SELECT `+athleteColumns+` FROM athletes WHERE id = ?`, athleteID))
		if err != nil {
			return mapError("find athlete for assignment", err)
		}
		if plan.CenterID != centerID || athlete.CenterID != centerID {
			return fmt.Errorf("assign athlete: %w", domain.ErrForbidden)
		}
		eligibilityPlan := plan
		eligibilityPlan.Assigned = 0
		if athlete.Status != domain.AthleteActive || !eligibilityPlan.Accepts(athlete.AgeAt(plan.StartsAt), now) {
			return fmt.Errorf("assign athlete: %w", domain.ErrInvalidState)
		}
		result, err := tx.ExecContext(ctx, `UPDATE training_plans
            SET assigned = assigned + 1, version = version + 1, updated_at = ?
            WHERE id = ? AND status = 'published' AND assigned < capacity`, stamp(now), planID)
		if err != nil {
			return mapError("reserve training capacity", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("training capacity affected rows: %w", err)
		}
		if changed != 1 {
			return fmt.Errorf("assign athlete: %w", domain.ErrCapacity)
		}
		result, err = tx.ExecContext(ctx, `INSERT INTO plan_assignments(plan_id, athlete_id, status, created_at, updated_at)
            VALUES(?, ?, 'enrolled', ?, ?)`, planID, athleteID, stamp(now), stamp(now))
		if err != nil {
			return mapError("insert plan assignment", err)
		}
		assignmentID, err = result.LastInsertId()
		if err != nil {
			return fmt.Errorf("assignment id: %w", err)
		}
		return nil
	}, func(tx *sql.Tx) error {
		audit.ObjectID = assignmentID
		return insertAudit(ctx, tx, audit)
	})
	if err != nil {
		return domain.PlanAssignment{}, err
	}
	row := s.db.QueryRowContext(ctx, `SELECT id, plan_id, athlete_id, status, created_at, updated_at
        FROM plan_assignments WHERE id = ?`, assignmentID)
	var assignment domain.PlanAssignment
	var status, created, updated string
	if err := row.Scan(&assignment.ID, &assignment.PlanID, &assignment.AthleteID, &status, &created, &updated); err != nil {
		return domain.PlanAssignment{}, mapError("get plan assignment", err)
	}
	assignment.Status = domain.AssignmentStatus(status)
	var parseErr error
	if assignment.CreatedAt, parseErr = parseStamp(created); parseErr != nil {
		return domain.PlanAssignment{}, parseErr
	}
	assignment.UpdatedAt, parseErr = parseStamp(updated)
	return assignment, parseErr
}
