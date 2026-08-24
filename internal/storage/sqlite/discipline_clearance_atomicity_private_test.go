package sqlite

import (
	"context"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"path/filepath"
	"testing"
	"time"
)

func TestClearedCaseEventFailureRollsBackAllEligibilityRestoration(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 24, 16, 0, 0, 0, time.UTC)
	store, err := Open(ctx, filepath.Join(t.TempDir(), "clearance.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()
	officer, err := store.Bootstrap(ctx, "Shijingshan Center", "Shijingshan", "Asia/Shanghai", "officer@example.test", domain.RoleDisciplineOfficer, "hash", now)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	ar, err := store.db.ExecContext(ctx, `INSERT INTO athletes(center_id,registration_no,full_name,birth_date,school_name,guardian_name,status,version,created_at,updated_at) VALUES(?,'CLEAR-07','Suspended Player',?,'School','Guardian','suspended',5,?,?)`, officer.CenterID, stamp(now.AddDate(-14, 0, 0)), stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("athlete: %v", err)
	}
	aid, _ := ar.LastInsertId()
	cr, err := store.db.ExecContext(ctx, `INSERT INTO competitions(host_center_id,name,age_group,registration_deadline,starts_at,team_capacity,registered,status,version,created_at,updated_at) VALUES(?,'Appeal Cup','U15',?,?,8,1,'open',1,?,?)`, officer.CenterID, stamp(now.Add(time.Hour)), stamp(now.Add(2*time.Hour)), stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("competition: %v", err)
	}
	cid, _ := cr.LastInsertId()
	if _, err = store.db.ExecContext(ctx, `INSERT INTO registrations(competition_id,center_id,idempotency_key,status,created_by,created_at,updated_at) VALUES(?,?,'clearance-key','frozen',?,?,?)`, cid, officer.CenterID, officer.ID, stamp(now), stamp(now)); err != nil {
		t.Fatalf("registration: %v", err)
	}
	caseResult, err := store.db.ExecContext(ctx, `INSERT INTO discipline_cases(center_id,athlete_id,competition_id,reason,status,resolution,opened_by,resolved_by,version,created_at,updated_at) VALUES(?,?,?,'appeal','resolved','pending clearance',?,?,4,?,?)`, officer.CenterID, aid, cid, officer.ID, officer.ID, stamp(now), stamp(now))
	if err != nil {
		t.Fatalf("case: %v", err)
	}
	caseID, _ := caseResult.LastInsertId()
	if _, err = store.db.ExecContext(ctx, `CREATE TRIGGER reject_case_event BEFORE INSERT ON outbox_jobs BEGIN SELECT RAISE(ABORT,'outbox unavailable');END`); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	_, err = store.TransitionDisciplineCase(ctx, caseID, domain.CaseClosed, "cleared", 4, officer.ID, now, auditFixture(officer, "discipline.transition"))
	if err == nil {
		t.Fatal("close unexpectedly succeeded")
	}
	var cs, as, rs string
	var cv, audits int
	store.db.QueryRowContext(ctx, `SELECT status,version FROM discipline_cases WHERE id=?`, caseID).Scan(&cs, &cv)
	store.db.QueryRowContext(ctx, `SELECT status FROM athletes WHERE id=?`, aid).Scan(&as)
	store.db.QueryRowContext(ctx, `SELECT status FROM registrations WHERE competition_id=? AND center_id=?`, cid, officer.CenterID).Scan(&rs)
	store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE action='discipline.transition'`).Scan(&audits)
	if cs != "resolved" || cv != 4 || as != "suspended" || rs != "frozen" || audits != 0 {
		t.Fatalf("failed clearance restored eligibility: case=%s version=%d athlete=%s registration=%s audit=%d", cs, cv, as, rs, audits)
	}
}
