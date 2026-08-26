package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/auth"
	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/config"
	"github.com/11DingKing/youth-football-pathway/internal/httpapi"
	"github.com/11DingKing/youth-football-pathway/internal/service"
	"github.com/11DingKing/youth-football-pathway/internal/storage/sqlite"
	"github.com/11DingKing/youth-football-pathway/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	root, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	repo, err := sqlite.Open(root, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer repo.Close()

	appClock := clock.Real{}
	authService := auth.New(repo, appClock, cfg.SessionTTL)
	if _, err := authService.Bootstrap(root, "Beijing Youth Football Center", "Beijing", "Asia/Shanghai",
		cfg.BootstrapEmail, cfg.BootstrapPassword); err != nil {
		return err
	}
	identityService := service.NewIdentityService(repo, appClock)
	athleteService := service.NewAthleteService(repo, appClock)
	trainingService := service.NewTrainingService(repo, appClock)
	competitionService := service.NewCompetitionService(repo, appClock)
	disciplineService := service.NewDisciplineService(repo, appClock)
	auditService := service.NewAuditService(repo)
	api := httpapi.New(repo, authService, identityService, athleteService, trainingService,
		competitionService, disciplineService, auditService, logger)

	outboxWorker := worker.New(repo, appClock, worker.NewLogDeliverer(logger), logger, worker.Config{
		Interval: cfg.WorkerInterval, Lease: cfg.WorkerLease, BatchSize: 20,
		MaxRetries: cfg.WorkerMaxRetries, MaxBackoff: time.Minute,
	})
	workerDone := make(chan error, 1)
	go func() { workerDone <- outboxWorker.Run(root) }()

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverDone := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "address", cfg.Address)
		serverDone <- server.ListenAndServe()
	}()

	select {
	case err := <-serverDone:
		cancel()
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case err := <-workerDone:
		if err != nil && !errors.Is(err, context.Canceled) {
			cancel()
			return err
		}
	case <-root.Done():
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	return nil
}
