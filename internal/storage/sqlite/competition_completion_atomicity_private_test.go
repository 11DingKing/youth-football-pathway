package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func TestCompetitionCompletionEventFailureKeepsLockedState(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 24, 15, 0, 0, 0, time.UTC)
	store, err := Open(ctx, filepath.Join(t.TempDir(), "competition.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	director, err := store.Bootstrap(ctx, "Fengtai Center", "Fengtai", "Asia/Shanghai", "director@example.test", domain.RoleDirector, "hash", now)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	result, err := store.db.ExecContext(ctx, `INSERT INTO competitions(host_center_id,name,age_group,registration_deadline,starts_at,team_capacity,registered,status,version,created_at,updated_at) VALUES(?, 'Final Cup', 'U15', ?, ?, 8, 4, 'locked', 3, ?, ?)`, director.CenterID, stamp(now.Add(-time.Hour)), stamp(now.Add(-30*time.Minute)), stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("insert competition: %v", err)
	}
	competitionID, _ := result.LastInsertId()
	if _, err := store.db.ExecContext(ctx, `CREATE TRIGGER reject_completion_event BEFORE INSERT ON outbox_jobs BEGIN SELECT RAISE(ABORT, 'outbox unavailable'); END`); err != nil {
		t.Fatalf("install outbox failure: %v", err)
	}
	_, err = store.TransitionCompetition(ctx, competitionID, domain.CompetitionCompleted, 3, now, auditFixture(director, "competition.transition"))
	if err == nil {
		t.Fatal("completion unexpectedly succeeded")
	}
	var status string
	var version, events, jobs int
	if err := store.db.QueryRowContext(ctx, `SELECT status,version FROM competitions WHERE id = ?`, competitionID).Scan(&status, &version); err != nil {
		t.Fatalf("read competition: %v", err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE action = 'competition.transition'`).Scan(&events); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_jobs WHERE kind = 'competition.completed'`).Scan(&jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if status != "locked" || version != 3 || events != 0 || jobs != 0 {
		t.Fatalf("failed completion became terminal: status=%s version=%d audit=%d jobs=%d", status, version, events, jobs)
	}
}
