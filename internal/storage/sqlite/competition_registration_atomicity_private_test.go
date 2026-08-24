package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func TestCompetitionRegistrationFailurePreservesCapacityAndReplayState(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 24, 11, 0, 0, 0, time.UTC)
	store, err := Open(ctx, filepath.Join(t.TempDir(), "registration.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	user, err := store.Bootstrap(ctx, "Chaoyang Center", "Chaoyang", "Asia/Shanghai",
		"director@example.test", domain.RoleDirector, "hash", now)
	if err != nil {
		t.Fatalf("bootstrap center: %v", err)
	}
	result, err := store.db.ExecContext(ctx, `INSERT INTO competitions(
		host_center_id, name, age_group, registration_deadline, starts_at, team_capacity,
		registered, status, version, created_at, updated_at
	) VALUES(?, 'District Cup', 'U15', ?, ?, 8, 0, 'open', 1, ?, ?)`,
		user.CenterID, stamp(now.Add(time.Hour)), stamp(now.Add(2*time.Hour)), stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("insert competition: %v", err)
	}
	competitionID, _ := result.LastInsertId()

	_, err = store.RegisterCenter(ctx, competitionID, user.CenterID, "registration-failure-key",
		user.ID, now, domain.AuditEvent{
			ActorID: user.ID + 500, CenterID: user.CenterID, Action: "competition.register",
			ObjectType: "registration", Result: "success", RequestID: "audit-failure",
			Metadata: "{}", CreatedAt: now,
		})
	if err == nil || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("registration error = %v, want audit conflict", err)
	}

	var registered, registrations, idempotency, jobs int
	if err := store.db.QueryRowContext(ctx, `SELECT registered FROM competitions WHERE id = ?`, competitionID).Scan(&registered); err != nil {
		t.Fatalf("read competition capacity: %v", err)
	}
	for query, target := range map[string]*int{
		`SELECT COUNT(*) FROM registrations`:       &registrations,
		`SELECT COUNT(*) FROM idempotency_records`: &idempotency,
		`SELECT COUNT(*) FROM outbox_jobs`:         &jobs,
	} {
		if err := store.db.QueryRowContext(ctx, query).Scan(target); err != nil {
			t.Fatalf("inspect rollback state: %v", err)
		}
	}
	if registered != 0 || registrations != 0 || idempotency != 0 || jobs != 0 {
		t.Fatalf("failed registration consumed durable state: registered=%d registrations=%d idempotency=%d jobs=%d",
			registered, registrations, idempotency, jobs)
	}
}
