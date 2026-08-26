package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func TestOpenDisciplineCaseRollsBackEveryEligibilityChangeWhenAuditFails(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	store, err := Open(ctx, filepath.Join(t.TempDir(), "discipline.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	user, err := store.Bootstrap(ctx, "Beijing Center", "Beijing", "Asia/Shanghai",
		"officer@example.test", domain.RoleDisciplineOfficer, "hash", now)
	if err != nil {
		t.Fatalf("bootstrap center: %v", err)
	}
	athleteResult, err := store.db.ExecContext(ctx, `INSERT INTO athletes(
		center_id, registration_no, full_name, birth_date, school_name, guardian_name,
		status, version, created_at, updated_at
	) VALUES(?, 'BJ-DISC-01', 'Eligible Player', ?, 'School', 'Guardian', 'active', 4, ?, ?)`,
		user.CenterID, stamp(now.AddDate(-14, 0, 0)), stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("insert active athlete: %v", err)
	}
	athleteID, _ := athleteResult.LastInsertId()
	competitionResult, err := store.db.ExecContext(ctx, `INSERT INTO competitions(
		host_center_id, name, age_group, registration_deadline, starts_at, team_capacity,
		registered, status, version, created_at, updated_at
	) VALUES(?, 'Hundred Teams Cup', 'U15', ?, ?, 16, 1, 'open', 2, ?, ?)`,
		user.CenterID, stamp(now.Add(24*time.Hour)), stamp(now.Add(48*time.Hour)), stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("insert open competition: %v", err)
	}
	competitionID, _ := competitionResult.LastInsertId()
	if _, err := store.db.ExecContext(ctx, `INSERT INTO registrations(
		competition_id, center_id, idempotency_key, status, created_by, created_at, updated_at
	) VALUES(?, ?, 'discipline-private-key', 'confirmed', ?, ?, ?)`,
		competitionID, user.CenterID, user.ID, stamp(now), stamp(now)); err != nil {
		t.Fatalf("insert confirmed registration: %v", err)
	}

	_, err = store.OpenDisciplineCase(ctx, domain.DisciplineCase{
		CenterID: user.CenterID, AthleteID: athleteID, CompetitionID: &competitionID,
		Reason: "reported misconduct", Status: domain.CaseOpen, OpenedBy: user.ID,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}, now, domain.AuditEvent{
		ActorID: user.ID + 1000, CenterID: user.CenterID, Action: "discipline.open",
		ObjectType: "discipline_case", Result: "success", RequestID: "audit-failure",
		Metadata: "{}", CreatedAt: now,
	})
	if err == nil || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("open error = %v, want audit foreign-key conflict", err)
	}

	var cases, jobs int
	var athleteStatus, registrationStatus string
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM discipline_cases`).Scan(&cases); err != nil {
		t.Fatalf("count discipline cases: %v", err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT status FROM athletes WHERE id = ?`, athleteID).Scan(&athleteStatus); err != nil {
		t.Fatalf("read athlete status: %v", err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT status FROM registrations WHERE competition_id = ? AND center_id = ?`,
		competitionID, user.CenterID).Scan(&registrationStatus); err != nil {
		t.Fatalf("read registration status: %v", err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_jobs`).Scan(&jobs); err != nil {
		t.Fatalf("count outbox jobs: %v", err)
	}
	if cases != 0 || athleteStatus != "active" || registrationStatus != "confirmed" || jobs != 0 {
		t.Fatalf("failed workflow leaked state: cases=%d athlete=%s registration=%s jobs=%d",
			cases, athleteStatus, registrationStatus, jobs)
	}
}
