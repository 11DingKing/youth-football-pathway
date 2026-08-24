package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func TestAthleteRegistrationFailureLeavesNoIdentityOrEducationRows(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	store, err := Open(ctx, filepath.Join(t.TempDir(), "athlete.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	user, err := store.Bootstrap(ctx, "Xicheng Center", "Xicheng", "Asia/Shanghai",
		"director@example.test", domain.RoleDirector, "hash", now)
	if err != nil {
		t.Fatalf("bootstrap center: %v", err)
	}
	_, err = store.CreateAthlete(ctx, domain.Athlete{
		CenterID: user.CenterID, RegistrationNo: "BJ-ENROLL-03", FullName: "Student Player",
		BirthDate: now.AddDate(-13, 0, 0), SchoolName: "No. 3 School", GuardianName: "Guardian",
		Status: domain.AthletePending, Version: 1, CreatedAt: now, UpdatedAt: now,
	}, domain.EducationReview{
		Term: "2026-autumn", Attendance: 93, Status: domain.EducationPending, CreatedAt: now,
	}, domain.AuditEvent{
		ActorID: user.ID + 900, CenterID: user.CenterID, Action: "athlete.register",
		ObjectType: "athlete", Result: "success", RequestID: "enrollment-audit-failure",
		Metadata: "{}", CreatedAt: now,
	})
	if err == nil || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("registration error = %v, want audit conflict", err)
	}
	var athletes, reviews, jobs int
	for query, target := range map[string]*int{
		`SELECT COUNT(*) FROM athletes WHERE registration_no = 'BJ-ENROLL-03'`: &athletes,
		`SELECT COUNT(*) FROM education_reviews`:                               &reviews,
		`SELECT COUNT(*) FROM outbox_jobs`:                                     &jobs,
	} {
		if err := store.db.QueryRowContext(ctx, query).Scan(target); err != nil {
			t.Fatalf("inspect failed enrollment: %v", err)
		}
	}
	if athletes != 0 || reviews != 0 || jobs != 0 {
		t.Fatalf("failed enrollment retained identity: athletes=%d reviews=%d jobs=%d", athletes, reviews, jobs)
	}
}
