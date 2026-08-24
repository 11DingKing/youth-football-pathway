package sqlite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
)

var testNow = time.Date(2026, 8, 24, 9, 0, 0, 0, time.UTC)

func openStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pathway.db")
	store, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store, path
}

func bootstrapUser(t *testing.T, store *Store) domain.User {
	t.Helper()
	user, err := store.Bootstrap(context.Background(), "Center", "Haidian", "Asia/Shanghai",
		"director@example.test", domain.RoleDirector, "test-hash", testNow)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	return user
}

func athleteFixture(centerID int64, number string) domain.Athlete {
	return domain.Athlete{
		CenterID: centerID, RegistrationNo: number, FullName: "Athlete " + number,
		BirthDate: time.Date(2012, 2, 3, 0, 0, 0, 0, time.UTC), SchoolName: "School",
		GuardianName: "Guardian", Status: domain.AthletePending, Version: 1,
		CreatedAt: testNow, UpdatedAt: testNow,
	}
}

func auditFixture(user domain.User, action string) domain.AuditEvent {
	return domain.AuditEvent{ActorID: user.ID, CenterID: user.CenterID, Action: action,
		ObjectType: "athlete", Result: "success", RequestID: "test-request", Metadata: "{}", CreatedAt: testNow}
}

func createAthleteFixture(t *testing.T, store *Store, user domain.User, number string) domain.Athlete {
	t.Helper()
	athlete, err := store.CreateAthlete(context.Background(), athleteFixture(user.CenterID, number),
		domain.EducationReview{Term: "2026-autumn", Attendance: 90, Status: domain.EducationPending, CreatedAt: testNow},
		auditFixture(user, "athlete.register"))
	if err != nil {
		t.Fatalf("create athlete: %v", err)
	}
	return athlete
}

func TestMigrationsCreateExpectedSchemaAndAreRepeatable(t *testing.T) {
	store, path := openStore(t)
	ctx := context.Background()
	rows, err := store.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table: %v", err)
		}
		names = append(names, name)
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("close table rows: %v", err)
	}
	sort.Strings(names)
	for _, expected := range []string{"athletes", "audit_events", "centers", "competitions",
		"discipline_cases", "education_reviews", "idempotency_records", "outbox_jobs",
		"plan_assignments", "registrations", "schema_migrations", "sessions", "training_plans", "users"} {
		index := sort.SearchStrings(names, expected)
		if index >= len(names) || names[index] != expected {
			t.Errorf("missing table %s in %v", expected, names)
		}
	}
	var applied int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if applied != 2 {
		t.Fatalf("applied migrations = %d, want 2", applied)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close first store: %v", err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen migrated store: %v", err)
	}
	defer reopened.Close()
	if err := reopened.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("count migrations after reopen: %v", err)
	}
	if applied != 2 {
		t.Fatalf("migration count after reopen = %d", applied)
	}
}

func TestAthleteCreationRollsBackOnDuplicateIdentity(t *testing.T) {
	store, _ := openStore(t)
	user := bootstrapUser(t, store)
	first := createAthleteFixture(t, store, user, "BJ-001")
	if first.ID == 0 {
		t.Fatal("missing athlete id")
	}
	_, err := store.CreateAthlete(context.Background(), athleteFixture(user.CenterID, "BJ-001"),
		domain.EducationReview{Term: "2026-autumn", Attendance: 88, Status: domain.EducationPending, CreatedAt: testNow},
		auditFixture(user, "athlete.register"))
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate error = %v, want ErrConflict", err)
	}
	var athletes, reviews, auditEvents, jobs int
	queries := []struct {
		query       string
		destination *int
	}{
		{`SELECT COUNT(*) FROM athletes`, &athletes},
		{`SELECT COUNT(*) FROM education_reviews`, &reviews},
		{`SELECT COUNT(*) FROM audit_events`, &auditEvents},
		{`SELECT COUNT(*) FROM outbox_jobs`, &jobs},
	}
	for _, query := range queries {
		if err := store.db.QueryRow(query.query).Scan(query.destination); err != nil {
			t.Fatalf("count rows: %v", err)
		}
	}
	if athletes != 1 || reviews != 1 || auditEvents != 1 || jobs != 1 {
		t.Fatalf("partial duplicate state: athletes=%d reviews=%d audit=%d jobs=%d", athletes, reviews, auditEvents, jobs)
	}
}

func TestStatePersistsAcrossRestart(t *testing.T) {
	store, path := openStore(t)
	user := bootstrapUser(t, store)
	created := createAthleteFixture(t, store, user, "BJ-RESTART")
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	reopened, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	loaded, err := reopened.GetAthlete(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("get athlete after restart: %v", err)
	}
	if loaded.RegistrationNo != created.RegistrationNo || loaded.Version != created.Version {
		t.Fatalf("recovered athlete = %#v, want %#v", loaded, created)
	}
	events, err := reopened.ListAuditEvents(context.Background(), user.CenterID, 10, 0)
	if err != nil {
		t.Fatalf("list recovered audit: %v", err)
	}
	if len(events) != 1 || events[0].ObjectID != created.ID {
		t.Fatalf("recovered audit = %#v", events)
	}
}

func TestAthletePaginationFilteringAndIsolation(t *testing.T) {
	store, _ := openStore(t)
	user := bootstrapUser(t, store)
	for i := 0; i < 7; i++ {
		createAthleteFixture(t, store, user, fmt.Sprintf("BJ-%03d", i))
	}
	page, err := store.ListAthletes(context.Background(), repository.AthleteFilter{CenterID: user.CenterID, Search: "BJ-00", Limit: 3, Offset: 2})
	if err != nil {
		t.Fatalf("list athletes: %v", err)
	}
	if page.Total != 7 || len(page.Items) != 3 || page.Limit != 3 || page.Offset != 2 {
		t.Fatalf("unexpected page: %#v", page)
	}
	page.Items[0].FullName = "mutated by caller"
	loaded, err := store.GetAthlete(context.Background(), page.Items[0].ID)
	if err != nil {
		t.Fatalf("reload athlete: %v", err)
	}
	if loaded.FullName == "mutated by caller" {
		t.Fatal("caller mutation contaminated repository state")
	}
	empty, err := store.ListAthletes(context.Background(), repository.AthleteFilter{CenterID: user.CenterID + 100, Limit: 10})
	if err != nil {
		t.Fatalf("list other center: %v", err)
	}
	if empty.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf("cross-center rows leaked: %#v", empty)
	}
}

func TestOptimisticAthleteTransitionAllowsOneWinner(t *testing.T) {
	store, _ := openStore(t)
	user := bootstrapUser(t, store)
	athlete := createAthleteFixture(t, store, user, "BJ-CONCURRENT")
	if _, err := store.ReviewEducation(context.Background(), athlete.ID, "2026-autumn", 95,
		domain.EducationApproved, "compliant", user.ID, testNow, auditFixture(user, "education.review")); err != nil {
		t.Fatalf("approve education: %v", err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			event := auditFixture(user, fmt.Sprintf("athlete.activate.%d", index))
			_, err := store.TransitionAthlete(context.Background(), athlete.ID, user.CenterID,
				domain.AthleteActive, athlete.Version, testNow.Add(time.Duration(index)*time.Second), event)
			results <- err
		}(i)
	}
	close(start)
	wait.Wait()
	close(results)
	var success, conflict int
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, domain.ErrVersionConflict), errors.Is(err, domain.ErrInvalidState):
			conflict++
		default:
			t.Fatalf("unexpected transition error: %v", err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("success=%d conflict=%d", success, conflict)
	}
	loaded, err := store.GetAthlete(context.Background(), athlete.ID)
	if err != nil {
		t.Fatalf("get transitioned athlete: %v", err)
	}
	if loaded.Status != domain.AthleteActive || loaded.Version != athlete.Version+1 {
		t.Fatalf("final athlete = %#v", loaded)
	}
}

func TestOutboxLeaseExpiresAndCanBeRecovered(t *testing.T) {
	store, _ := openStore(t)
	user := bootstrapUser(t, store)
	createAthleteFixture(t, store, user, "BJ-OUTBOX")
	jobs, err := store.LeaseOutbox(context.Background(), testNow, 30*time.Second, 10)
	if err != nil {
		t.Fatalf("lease outbox: %v", err)
	}
	if len(jobs) != 1 || jobs[0].Attempts != 1 || jobs[0].Status != domain.OutboxLeased {
		t.Fatalf("first lease = %#v", jobs)
	}
	beforeExpiry, err := store.LeaseOutbox(context.Background(), testNow.Add(29*time.Second), 30*time.Second, 10)
	if err != nil {
		t.Fatalf("lease before expiry: %v", err)
	}
	if len(beforeExpiry) != 0 {
		t.Fatalf("leased job reclaimed early: %#v", beforeExpiry)
	}
	recovered, err := store.LeaseOutbox(context.Background(), testNow.Add(30*time.Second), 30*time.Second, 10)
	if err != nil {
		t.Fatalf("recover lease: %v", err)
	}
	if len(recovered) != 1 || recovered[0].Attempts != 2 {
		t.Fatalf("recovered jobs = %#v", recovered)
	}
	if err := store.CompleteOutbox(context.Background(), recovered[0].ID, testNow.Add(time.Minute)); err != nil {
		t.Fatalf("complete recovered job: %v", err)
	}
	remaining, err := store.LeaseOutbox(context.Background(), testNow.Add(2*time.Minute), 30*time.Second, 10)
	if err != nil {
		t.Fatalf("lease delivered jobs: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("delivered job leased again: %#v", remaining)
	}
}

func TestOpenDisciplineCaseRollsBackWhenAuditWriteFails(t *testing.T) {
	store, _ := openStore(t)
	ctx := context.Background()
	user := bootstrapUser(t, store)
	athlete := createAthleteFixture(t, store, user, "BJ-CASE-AUDIT")
	competition := domain.Competition{
		HostCenterID: user.CenterID, Name: "Audit Fail Cup", AgeGroup: "U12",
		RegistrationAt: testNow.Add(24 * time.Hour), StartsAt: testNow.Add(72 * time.Hour),
		TeamCapacity: 4, Status: domain.CompetitionDraft, Version: 1,
		CreatedAt: testNow, UpdatedAt: testNow,
	}
	created, err := store.CreateCompetition(ctx, competition, auditFixture(user, "competition.create"))
	if err != nil {
		t.Fatalf("create competition: %v", err)
	}
	if _, err := store.TransitionCompetition(ctx, created.ID, domain.CompetitionOpen, created.Version, testNow, auditFixture(user, "competition.open")); err != nil {
		t.Fatalf("open competition: %v", err)
	}
	if _, err := store.RegisterCenter(ctx, created.ID, user.CenterID, "discipline-audit-key", user.ID, testNow, auditFixture(user, "competition.register")); err != nil {
		t.Fatalf("register center: %v", err)
	}

	// Audit event references a non-existent actor so the audit write fails with a
	// foreign-key violation. The case insert, athlete suspension, and registration
	// freeze must all roll back together so eligibility stays unchanged.
	brokenAudit := auditFixture(user, "discipline.open")
	brokenAudit.ActorID = user.ID + 99999
	brokenAudit.Metadata = `{"athlete_id":` + fmt.Sprintf("%d", athlete.ID) + `}`

	caseItem := domain.DisciplineCase{
		CenterID:      user.CenterID,
		AthleteID:     athlete.ID,
		CompetitionID: &created.ID,
		Reason:        "audit rollback probe",
		Status:        domain.CaseOpen,
		OpenedBy:      user.ID,
		Version:       1,
		CreatedAt:     testNow,
		UpdatedAt:     testNow,
	}
	if _, err := store.OpenDisciplineCase(ctx, caseItem, testNow, brokenAudit); err == nil {
		t.Fatal("open discipline case with broken audit = nil error, want failure")
	}

	loaded, err := store.GetAthlete(ctx, athlete.ID)
	if err != nil {
		t.Fatalf("reload athlete after failed case: %v", err)
	}
	if loaded.Status != domain.AthletePending || loaded.Version != athlete.Version {
		t.Fatalf("athlete eligibility changed: status=%s version=%d", loaded.Status, loaded.Version)
	}

	var cases int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM discipline_cases WHERE athlete_id = ?`, athlete.ID).Scan(&cases); err != nil {
		t.Fatalf("count discipline cases: %v", err)
	}
	var auditEvents int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE action = 'discipline.open'`).Scan(&auditEvents); err != nil {
		t.Fatalf("count audit events: %v", err)
	}
	var jobs int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_jobs WHERE kind = 'discipline.opened'`).Scan(&jobs); err != nil {
		t.Fatalf("count outbox jobs: %v", err)
	}
	var frozen int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM registrations WHERE competition_id = ? AND status = 'frozen'`, created.ID).Scan(&frozen); err != nil {
		t.Fatalf("count frozen registrations: %v", err)
	}
	if cases != 0 || auditEvents != 0 || jobs != 0 || frozen != 0 {
		t.Fatalf("partial state after failed audit: cases=%d audit=%d jobs=%d frozen=%d", cases, auditEvents, jobs, frozen)
	}

	// The confirmed registration must remain intact so the team stays entered.
	var status string
	if err := store.db.QueryRowContext(ctx, `SELECT status FROM registrations WHERE competition_id = ?`, created.ID).Scan(&status); err != nil {
		t.Fatalf("read registration status: %v", err)
	}
	if domain.RegistrationStatus(status) != domain.RegistrationConfirmed {
		t.Fatalf("registration status = %s, want confirmed", status)
	}
}

func TestCanceledContextStopsRepositoryWork(t *testing.T) {
	store, _ := openStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := store.Ping(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("ping error = %v", err)
	}
	if _, err := store.ListAthletes(ctx, repository.AthleteFilter{CenterID: 1, Limit: 10}); !errors.Is(err, context.Canceled) {
		t.Fatalf("list error = %v", err)
	}
}
