package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/11DingKing/youth-football-pathway/internal/auth"
	"github.com/11DingKing/youth-football-pathway/internal/middleware"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
	"github.com/11DingKing/youth-football-pathway/internal/service"
)

type API struct {
	repo         repository.Repository
	auth         *auth.Service
	identities   *service.IdentityService
	athletes     *service.AthleteService
	training     *service.TrainingService
	competitions *service.CompetitionService
	discipline   *service.DisciplineService
	audit        *service.AuditService
	logger       *slog.Logger
}

func New(repo repository.Repository, authService *auth.Service, identities *service.IdentityService, athletes *service.AthleteService,
	training *service.TrainingService, competitions *service.CompetitionService,
	discipline *service.DisciplineService, auditService *service.AuditService,
	logger *slog.Logger) *API {
	return &API{repo: repo, auth: authService, identities: identities, athletes: athletes, training: training,
		competitions: competitions, discipline: discipline, audit: auditService, logger: logger}
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /readyz", a.ready)
	mux.HandleFunc("POST /v1/login", a.login)

	protected := func(handler http.HandlerFunc) http.Handler {
		return middleware.RequireAuth(a.auth, WriteError, handler)
	}
	mux.Handle("POST /v1/logout", protected(a.logout))
	mux.Handle("POST /v1/users", protected(a.createUser))
	mux.Handle("GET /v1/athletes", protected(a.listAthletes))
	mux.Handle("POST /v1/athletes", protected(a.createAthlete))
	mux.Handle("GET /v1/athletes/{athleteID}", protected(a.getAthlete))
	mux.Handle("POST /v1/athletes/{athleteID}/education-reviews", protected(a.reviewEducation))
	mux.Handle("POST /v1/athletes/{athleteID}/transitions", protected(a.transitionAthlete))
	mux.Handle("POST /v1/training-plans", protected(a.createTrainingPlan))
	mux.Handle("GET /v1/training-plans/{planID}", protected(a.getTrainingPlan))
	mux.Handle("POST /v1/training-plans/{planID}/transitions", protected(a.transitionTrainingPlan))
	mux.Handle("POST /v1/training-plans/{planID}/assignments", protected(a.assignAthlete))
	mux.Handle("POST /v1/competitions", protected(a.createCompetition))
	mux.Handle("GET /v1/competitions/{competitionID}", protected(a.getCompetition))
	mux.Handle("POST /v1/competitions/{competitionID}/transitions", protected(a.transitionCompetition))
	mux.Handle("POST /v1/competitions/{competitionID}/registrations", protected(a.registerCompetition))
	mux.Handle("POST /v1/discipline-cases", protected(a.openDisciplineCase))
	mux.Handle("GET /v1/discipline-cases/{caseID}", protected(a.getDisciplineCase))
	mux.Handle("POST /v1/discipline-cases/{caseID}/transitions", protected(a.transitionDisciplineCase))
	mux.Handle("GET /v1/audit-events", protected(a.listAuditEvents))

	var handler http.Handler = mux
	handler = middleware.AccessLog(a.logger, handler)
	handler = middleware.Recover(a.logger, WriteError, handler)
	handler = middleware.RequestID(handler)
	return handler
}
