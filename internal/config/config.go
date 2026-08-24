package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Address           string
	DatabasePath      string
	SessionTTL        time.Duration
	WorkerInterval    time.Duration
	WorkerLease       time.Duration
	WorkerMaxRetries  int
	ShutdownTimeout   time.Duration
	BootstrapEmail    string
	BootstrapPassword string
}

func Load() (Config, error) {
	cfg := Config{
		Address:           value("APP_ADDRESS", ":8080"),
		DatabasePath:      value("APP_DATABASE_PATH", "./data/pathway.db"),
		SessionTTL:        duration("APP_SESSION_TTL", 12*time.Hour),
		WorkerInterval:    duration("APP_WORKER_INTERVAL", 2*time.Second),
		WorkerLease:       duration("APP_WORKER_LEASE", 30*time.Second),
		WorkerMaxRetries:  integer("APP_WORKER_MAX_RETRIES", 5),
		ShutdownTimeout:   duration("APP_SHUTDOWN_TIMEOUT", 10*time.Second),
		BootstrapEmail:    value("APP_BOOTSTRAP_EMAIL", "director@example.test"),
		BootstrapPassword: value("APP_BOOTSTRAP_PASSWORD", "change-me-now"),
	}
	if cfg.SessionTTL <= 0 || cfg.WorkerInterval <= 0 || cfg.WorkerLease <= 0 || cfg.ShutdownTimeout <= 0 {
		return Config{}, fmt.Errorf("durations must be positive")
	}
	if cfg.WorkerMaxRetries < 1 || cfg.WorkerMaxRetries > 20 {
		return Config{}, fmt.Errorf("worker max retries must be between 1 and 20")
	}
	return cfg, nil
}

func value(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func duration(name string, fallback time.Duration) time.Duration {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func integer(name string, fallback int) int {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
