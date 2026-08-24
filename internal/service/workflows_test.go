package service_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/auth"
	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/service"
	"github.com/11DingKing/youth-football-pathway/internal/storage/sqlite"
)

type serviceEnvironment struct {
	store        *sqlite.Store
	clock        *clock.Manual
	director     domain.Principal
	coach        domain.Principal
	officer      domain.Principal
	athletes     *service.AthleteService
	training     *service.TrainingService
	competitions *service.CompetitionService
	discipline   *service.DisciplineService
	audit        *service.AuditService
}

func newServiceEnvironment(t *testing.T) *serviceEnvironment {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	manual := clock.NewManual(time.Date(2026, 8, 24, 9, 0, 0, 0, time.UTC))
	authService := auth.New(store, manual, time.Hour)
	directorUser, err := authService.Bootstrap(ctx, "Center", "Haidian", "Asia/Shanghai",
		"director@example.test", "correct-password")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	director := domain.Principal{SessionID: 1, User: directorUser}
	identity := service.NewIdentityService(store, manual)
	coachUser, err := identity.Create(ctx, director, service.CreateUserInput{
		Email: "coach@example.test", DisplayName: "Head Coach", Role: domain.RoleCoach, Password: "coach-password",
	})
	if err != nil {
		t.Fatalf("create coach: %v", err)
	}
	officerUser, err := identity.Create(ctx, director, service.CreateUserInput{
		Email: "officer@example.test", DisplayName: "Discipline Officer", Role: domain.RoleDisciplineOfficer, Password: "officer-password",
	})
	if err != nil {
		t.Fatalf("create officer: %v", err)
	}
	return &serviceEnvironment{
		store: store, clock: manual, director: director,
		coach:        domain.Principal{SessionID: 2, User: coachUser},
		officer:      domain.Principal{SessionID: 3, User: officerUser},
		athletes:     service.NewAthleteService(store, manual),
		training:     service.NewTrainingService(store, manual),
		competitions: service.NewCompetitionService(store, manual),
		discipline:   service.NewDisciplineService(store, manual),
		audit:        service.NewAuditService(store),
	}
}

func registerAthlete(t *testing.T, env *serviceEnvironment, number string, birth time.Time) domain.Athlete {
	t.Helper()
	athlete, err := env.athletes.Register(context.Background(), env.coach, service.RegisterAthleteInput{
		RegistrationNo: number, FullName: "Athlete " + number, BirthDate: birth,
		SchoolName: "School", GuardianName: "Guardian", Term: "2026-autumn", Attendance: 92,
	}, "register-"+number)
	if err != nil {
		t.Fatalf("register athlete %s: %v", number, err)
	}
	return athlete
}

func approveAndActivate(t *testing.T, env *serviceEnvironment, athlete domain.Athlete) domain.Athlete {
	t.Helper()
	ctx := context.Background()
	if _, err := env.athletes.ReviewEducation(ctx, env.director, athlete.ID, service.EducationReviewInput{
		Term: "2026-autumn", Attendance: 92, Status: domain.EducationApproved, Notes: "meets study requirement",
	}, "review-athlete"); err != nil {
		t.Fatalf("approve education: %v", err)
	}
	active, err := env.athletes.Transition(ctx, env.director, athlete.ID, domain.AthleteActive, athlete.Version, "activate-athlete")
	if err != nil {
		t.Fatalf("activate athlete: %v", err)
	}
	return active
}

func TestAthleteWorkflowRequiresEducationAndEnforcesRoles(t *testing.T) {
	env := newServiceEnvironment(t)
	ctx := context.Background()
	athlete := registerAthlete(t, env, "BJ-001", time.Date(2012, 10, 2, 0, 0, 0, 0, time.UTC))
	if athlete.Status != domain.AthletePending || athlete.Version != 1 {
		t.Fatalf("new athlete = %#v", athlete)
	}
	if _, err := env.athletes.Transition(ctx, env.director, athlete.ID, domain.AthleteActive, athlete.Version, "activate-too-soon"); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("activation without review error = %v", err)
	}
	if _, err := env.athletes.ReviewEducation(ctx, env.coach, athlete.ID, service.EducationReviewInput{
		Term: "2026-autumn", Attendance: 95, Status: domain.EducationApproved,
	}, "coach-review"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("coach review error = %v", err)
	}
	active := approveAndActivate(t, env, athlete)
	if active.Status != domain.AthleteActive || active.Version != 2 {
		t.Fatalf("active athlete = %#v", active)
	}
	if _, err := env.athletes.Transition(ctx, env.director, athlete.ID, domain.AthleteGraduated, athlete.Version, "stale-transition"); !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("stale version error = %v", err)
	}
	page, err := env.athletes.List(ctx, env.coach, domain.AthleteActive, "BJ-001", 10, 0)
	if err != nil {
		t.Fatalf("list active athletes: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != athlete.ID {
		t.Fatalf("active page = %#v", page)
	}
	events, err := env.audit.List(ctx, env.director, 20, 0)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("audit events = %d, want registration, review, activation", len(events))
	}
}

func TestTrainingWorkflowChecksVenueEligibilityAndCapacity(t *testing.T) {
	env := newServiceEnvironment(t)
	ctx := context.Background()
	athlete1 := approveAndActivate(t, env, registerAthlete(t, env, "BJ-U15-1", time.Date(2013, 1, 1, 0, 0, 0, 0, time.UTC)))
	athlete2 := approveAndActivate(t, env, registerAthlete(t, env, "BJ-U15-2", time.Date(2013, 2, 1, 0, 0, 0, 0, time.UTC)))
	input := service.CreateTrainingPlanInput{
		Title: "Progressive build-up", AgeGroup: "U15", Venue: "Pitch 1",
		StartsAt: env.clock.Now().Add(48 * time.Hour), EndsAt: env.clock.Now().Add(50 * time.Hour), Capacity: 1,
	}
	if _, err := env.training.Create(ctx, env.director, input, "director-create-plan"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("director create plan error = %v", err)
	}
	plan, err := env.training.Create(ctx, env.coach, input, "create-plan")
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	if _, err := env.training.Create(ctx, env.coach, input, "create-conflict"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("venue conflict error = %v", err)
	}
	plan, err = env.training.Transition(ctx, env.coach, plan.ID, domain.PlanPublished, plan.Version, "publish-plan")
	if err != nil {
		t.Fatalf("publish plan: %v", err)
	}
	assignment, err := env.training.Assign(ctx, env.coach, plan.ID, athlete1.ID, "assign-first")
	if err != nil {
		t.Fatalf("assign athlete: %v", err)
	}
	if assignment.Status != domain.AssignmentEnrolled {
		t.Fatalf("assignment status = %s", assignment.Status)
	}
	if _, err := env.training.Assign(ctx, env.coach, plan.ID, athlete2.ID, "assign-second"); !errors.Is(err, domain.ErrCapacity) {
		t.Fatalf("capacity error = %v", err)
	}
	loaded, err := env.training.Get(ctx, env.coach, plan.ID)
	if err != nil {
		t.Fatalf("get plan: %v", err)
	}
	if loaded.Assigned != 1 || loaded.Version != plan.Version+1 {
		t.Fatalf("plan capacity state = %#v", loaded)
	}
	completed, err := env.training.Transition(ctx, env.coach, plan.ID, domain.PlanCompleted, loaded.Version, "complete-plan")
	if err != nil {
		t.Fatalf("complete plan: %v", err)
	}
	if completed.Status != domain.PlanCompleted {
		t.Fatalf("completed status = %s", completed.Status)
	}
}

func TestCompetitionRegistrationIsIdempotent(t *testing.T) {
	env := newServiceEnvironment(t)
	ctx := context.Background()
	competition, err := env.competitions.Create(ctx, env.director, service.CreateCompetitionInput{
		Name: "Hundred Teams Cup", AgeGroup: "U15", RegistrationDeadline: env.clock.Now().Add(48 * time.Hour),
		StartsAt: env.clock.Now().Add(7 * 24 * time.Hour), TeamCapacity: 2,
	}, "create-competition")
	if err != nil {
		t.Fatalf("create competition: %v", err)
	}
	competition, err = env.competitions.Transition(ctx, env.director, competition.ID, domain.CompetitionOpen, competition.Version, "open-competition")
	if err != nil {
		t.Fatalf("open competition: %v", err)
	}
	first, err := env.competitions.Register(ctx, env.director, competition.ID, "registration-key-001", "register-center")
	if err != nil {
		t.Fatalf("register center: %v", err)
	}
	second, err := env.competitions.Register(ctx, env.director, competition.ID, "registration-key-001", "repeat-registration")
	if err != nil {
		t.Fatalf("repeat registration: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("idempotent registrations differ: %d and %d", first.ID, second.ID)
	}
	loaded, err := env.competitions.Get(ctx, env.coach, competition.ID)
	if err != nil {
		t.Fatalf("get competition: %v", err)
	}
	if loaded.Registered != 1 {
		t.Fatalf("registered = %d, want 1", loaded.Registered)
	}
	if _, err := env.competitions.Register(ctx, env.coach, competition.ID, "registration-key-002", "coach-register"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("coach registration error = %v", err)
	}
	if _, err := env.competitions.Transition(ctx, env.director, competition.ID, domain.CompetitionLocked, loaded.Version, "lock-early"); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("early lock error = %v", err)
	}
	env.clock.Advance(48 * time.Hour)
	locked, err := env.competitions.Transition(ctx, env.director, competition.ID, domain.CompetitionLocked, loaded.Version, "lock-on-time")
	if err != nil {
		t.Fatalf("lock at deadline: %v", err)
	}
	if locked.Status != domain.CompetitionLocked {
		t.Fatalf("locked status = %s", locked.Status)
	}
}

func TestCompetitionCapacityHasDeterministicConcurrentOutcome(t *testing.T) {
	env := newServiceEnvironment(t)
	ctx := context.Background()
	competition, err := env.competitions.Create(ctx, env.director, service.CreateCompetitionInput{
		Name: "Capacity Cup", AgeGroup: "U12", RegistrationDeadline: env.clock.Now().Add(24 * time.Hour),
		StartsAt: env.clock.Now().Add(72 * time.Hour), TeamCapacity: 2,
	}, "capacity-create")
	if err != nil {
		t.Fatalf("create competition: %v", err)
	}
	competition, err = env.competitions.Transition(ctx, env.director, competition.ID, domain.CompetitionOpen, competition.Version, "capacity-open")
	if err != nil {
		t.Fatalf("open competition: %v", err)
	}
	principals := make([]domain.Principal, 3)
	for i := range principals {
		user, err := env.store.Bootstrap(ctx, fmt.Sprintf("Center-%d", i), fmt.Sprintf("District-%d", i), "Asia/Shanghai",
			fmt.Sprintf("director-%d@example.test", i), domain.RoleDirector, "hash", env.clock.Now())
		if err != nil {
			t.Fatalf("bootstrap center %d: %v", i, err)
		}
		principals[i] = domain.Principal{SessionID: int64(10 + i), User: user}
	}
	start := make(chan struct{})
	results := make(chan error, len(principals))
	var wait sync.WaitGroup
	for i, principal := range principals {
		wait.Add(1)
		go func(index int, principal domain.Principal) {
			defer wait.Done()
			<-start
			_, err := env.competitions.Register(ctx, principal, competition.ID, fmt.Sprintf("concurrent-key-%03d", index), fmt.Sprintf("concurrent-%d", index))
			results <- err
		}(i, principal)
	}
	close(start)
	wait.Wait()
	close(results)
	var successes, capacityFailures int
	for err := range results {
		if err == nil {
			successes++
		} else if errors.Is(err, domain.ErrCapacity) || errors.Is(err, domain.ErrVersionConflict) {
			capacityFailures++
		} else {
			t.Fatalf("unexpected concurrent registration error: %v", err)
		}
	}
	if successes != 2 || capacityFailures != 1 {
		t.Fatalf("successes=%d capacityFailures=%d", successes, capacityFailures)
	}
	loaded, err := env.competitions.Get(ctx, env.director, competition.ID)
	if err != nil {
		t.Fatalf("get competition: %v", err)
	}
	if loaded.Registered != 2 {
		t.Fatalf("registered = %d, want 2", loaded.Registered)
	}
}

func TestDisciplineCaseSuspendsAndClearedCaseRestoresAthlete(t *testing.T) {
	env := newServiceEnvironment(t)
	ctx := context.Background()
	athlete := approveAndActivate(t, env, registerAthlete(t, env, "BJ-DISC", time.Date(2012, 6, 1, 0, 0, 0, 0, time.UTC)))
	if _, err := env.discipline.Open(ctx, env.coach, service.OpenCaseInput{AthleteID: athlete.ID, Reason: "misconduct"}, "coach-open"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("coach open case error = %v", err)
	}
	item, err := env.discipline.Open(ctx, env.officer, service.OpenCaseInput{AthleteID: athlete.ID, Reason: "serious misconduct"}, "officer-open")
	if err != nil {
		t.Fatalf("open discipline case: %v", err)
	}
	suspended, err := env.athletes.Get(ctx, env.coach, athlete.ID)
	if err != nil {
		t.Fatalf("get suspended athlete: %v", err)
	}
	if suspended.Status != domain.AthleteSuspended {
		t.Fatalf("athlete status = %s", suspended.Status)
	}
	if _, err := env.discipline.Transition(ctx, env.officer, item.ID, service.TransitionCaseInput{
		Status: domain.CaseResolved, Version: item.Version,
	}, "resolve-without-text"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("empty resolution error = %v", err)
	}
	resolved, err := env.discipline.Transition(ctx, env.officer, item.ID, service.TransitionCaseInput{
		Status: domain.CaseResolved, Resolution: "cleared", Version: item.Version,
	}, "resolve-case")
	if err != nil {
		t.Fatalf("resolve case: %v", err)
	}
	closed, err := env.discipline.Transition(ctx, env.officer, item.ID, service.TransitionCaseInput{
		Status: domain.CaseClosed, Resolution: "cleared", Version: resolved.Version,
	}, "close-case")
	if err != nil {
		t.Fatalf("close case: %v", err)
	}
	if closed.Status != domain.CaseClosed {
		t.Fatalf("closed status = %s", closed.Status)
	}
	restored, err := env.athletes.Get(ctx, env.coach, athlete.ID)
	if err != nil {
		t.Fatalf("get restored athlete: %v", err)
	}
	if restored.Status != domain.AthleteActive {
		t.Fatalf("restored status = %s", restored.Status)
	}
}

func TestServicesPropagateCanceledContext(t *testing.T) {
	env := newServiceEnvironment(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := env.athletes.List(ctx, env.director, "", "", 10, 0)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("athlete list cancellation error = %v", err)
	}
	_, err = env.competitions.Get(ctx, env.director, 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("competition get cancellation error = %v", err)
	}
}

func TestRegisterAthleteAbortsOnCanceledContext(t *testing.T) {
	env := newServiceEnvironment(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := env.athletes.Register(ctx, env.coach, service.RegisterAthleteInput{
		RegistrationNo: "BJ-CANCEL", FullName: "Canceled Athlete",
		BirthDate: time.Date(2012, 10, 2, 0, 0, 0, 0, time.UTC),
		SchoolName: "School", GuardianName: "Guardian", Term: "2026-autumn", Attendance: 92,
	}, "canceled-register")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("register on canceled context error = %v", err)
	}
	page, err := env.athletes.List(context.Background(), env.director, "", "BJ-CANCEL", 10, 0)
	if err != nil {
		t.Fatalf("list after canceled register: %v", err)
	}
	if page.Total != 0 {
		t.Fatalf("canceled register persisted athlete: %#v", page)
	}
	events, err := env.audit.List(context.Background(), env.director, 20, 0)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("canceled register persisted audit events: %#v", events)
	}
	retry, err := env.athletes.Register(context.Background(), env.coach, service.RegisterAthleteInput{
		RegistrationNo: "BJ-CANCEL", FullName: "Retried Athlete",
		BirthDate: time.Date(2012, 10, 2, 0, 0, 0, 0, time.UTC),
		SchoolName: "School", GuardianName: "Guardian", Term: "2026-autumn", Attendance: 92,
	}, "retry-register")
	if err != nil {
		t.Fatalf("retry register after canceled request: %v", err)
	}
	if retry.RegistrationNo != "BJ-CANCEL" || retry.Version != 1 {
		t.Fatalf("retry athlete = %#v", retry)
	}
}
