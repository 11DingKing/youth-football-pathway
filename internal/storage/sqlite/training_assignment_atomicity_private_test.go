package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func TestTrainingAssignmentAuditFailureRestoresPlanCapacity(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 24, 13, 0, 0, 0, time.UTC)
	store, err := Open(ctx, filepath.Join(t.TempDir(), "training.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	coach, err := store.Bootstrap(ctx, "Haidian Center", "Haidian", "Asia/Shanghai", "coach@example.test", domain.RoleCoach, "hash", now)
	if err != nil {
		t.Fatalf("bootstrap coach: %v", err)
	}
	athleteResult, err := store.db.ExecContext(ctx, `INSERT INTO athletes(center_id, registration_no, full_name, birth_date, school_name, guardian_name, status, version, created_at, updated_at) VALUES(?, 'TRAIN-04', 'Active Player', ?, 'School', 'Guardian', 'active', 1, ?, ?)`, coach.CenterID, stamp(now.AddDate(-14, 0, 0)), stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("insert athlete: %v", err)
	}
	athleteID, _ := athleteResult.LastInsertId()
	planResult, err := store.db.ExecContext(ctx, `INSERT INTO training_plans(center_id, coach_id, title, age_group, venue, starts_at, ends_at, capacity, assigned, status, version, created_at, updated_at) VALUES(?, ?, 'Technical Session', 'U15', 'Pitch A', ?, ?, 4, 0, 'published', 1, ?, ?)`, coach.CenterID, coach.ID, stamp(now.Add(time.Hour)), stamp(now.Add(2*time.Hour)), stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("insert plan: %v", err)
	}
	planID, _ := planResult.LastInsertId()
	_, err = store.AssignAthlete(ctx, planID, athleteID, coach.CenterID, now, domain.AuditEvent{ActorID: coach.ID + 700, CenterID: coach.CenterID, Action: "training.assign", ObjectType: "assignment", Result: "success", RequestID: "audit-failure", Metadata: "{}", CreatedAt: now})
	if err == nil || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("assignment error = %v, want audit conflict", err)
	}
	var assigned, assignments int
	if err := store.db.QueryRowContext(ctx, `SELECT assigned FROM training_plans WHERE id = ?`, planID).Scan(&assigned); err != nil {
		t.Fatalf("read plan: %v", err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM plan_assignments`).Scan(&assignments); err != nil {
		t.Fatalf("count assignments: %v", err)
	}
	if assigned != 0 || assignments != 0 {
		t.Fatalf("failed assignment consumed capacity: assigned=%d assignments=%d", assigned, assignments)
	}
}
