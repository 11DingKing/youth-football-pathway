package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func TestEducationApprovalAuditFailureKeepsPendingEligibility(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 24, 14, 0, 0, 0, time.UTC)
	store, err := Open(ctx, filepath.Join(t.TempDir(), "education.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	director, err := store.Bootstrap(ctx, "Dongcheng Center", "Dongcheng", "Asia/Shanghai", "director@example.test", domain.RoleDirector, "hash", now)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	athlete, err := store.CreateAthlete(ctx, domain.Athlete{CenterID: director.CenterID, RegistrationNo: "EDU-05", FullName: "Student", BirthDate: now.AddDate(-13, 0, 0), SchoolName: "School", GuardianName: "Guardian", Status: domain.AthletePending, Version: 1, CreatedAt: now, UpdatedAt: now}, domain.EducationReview{Term: "2026-autumn", Attendance: 75, Status: domain.EducationPending, CreatedAt: now}, auditFixture(director, "athlete.register"))
	if err != nil {
		t.Fatalf("create athlete: %v", err)
	}
	_, err = store.ReviewEducation(ctx, athlete.ID, "2026-autumn", 96, domain.EducationApproved, "eligible", director.ID, now, domain.AuditEvent{ActorID: director.ID + 800, CenterID: director.CenterID, Action: "education.review", ObjectType: "athlete", Result: "success", RequestID: "audit-failure", Metadata: "{}", CreatedAt: now})
	if err == nil || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("review error = %v, want audit conflict", err)
	}
	var status, notes string
	var attendance int
	var reviewedBy any
	if err := store.db.QueryRowContext(ctx, `SELECT status, attendance_percent, notes, reviewed_by FROM education_reviews WHERE athlete_id = ? AND term = '2026-autumn'`, athlete.ID).Scan(&status, &attendance, &notes, &reviewedBy); err != nil {
		t.Fatalf("read review: %v", err)
	}
	if status != "pending" || attendance != 75 || notes != "" || reviewedBy != nil {
		t.Fatalf("failed approval changed eligibility: status=%s attendance=%d notes=%q reviewed_by=%v", status, attendance, notes, reviewedBy)
	}
}
