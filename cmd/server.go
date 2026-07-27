package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/imdevinc/fifa-bot/pkg/app"
	"github.com/imdevinc/fifa-bot/pkg/database"
	"github.com/imdevinc/fifa-bot/pkg/fifa"
	go_fifa "github.com/imdevinc/go-fifa"
	_ "net/http/pprof"
)

func main() {
	configFile := os.Getenv("CONFIG_FILE")
	if configFile == "" {
		configFile = "config.yaml"
	}
	cfg, err := app.LoadConfig(configFile)
	if err != nil {
		log.Fatal("failed to load config", "error", err)
		os.Exit(1)
	}
	var level slog.Level
	err = level.UnmarshalText([]byte(cfg.LogLevel))
	if err != nil {
		log.Printf("unexpected log level: %s", cfg.LogLevel)
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)
	db := database.NewRedisClient(cfg.Redis.Address, cfg.Redis.Password, cfg.Redis.Database)
	fc := go_fifa.Client{}

	if cfg.EnableProfiling {
		go func() {
			logger.Info("starting pprof server", "port", cfg.ProfilingPort)
			http.HandleFunc("/", handle)
			if err := http.ListenAndServe(fmt.Sprintf(":%d", cfg.ProfilingPort), nil); err != nil {
				logger.Error("profiling server failed", "error", err)
			}
		}()
	}

	go func() {
		mux := http.NewServeMux()
		mux.HandleFunc("/healthz", healthHandler(db, logger))
		logger.Info("starting health check server", "port", cfg.HealthCheckPort)
		if err := http.ListenAndServe(fmt.Sprintf(":%d", cfg.HealthCheckPort), mux); err != nil {
			logger.Error("health check server failed", "error", err)
		}
	}()

	skipSet, err := fifa.ParseEventNames(cfg.SkipEvents)
	if err != nil {
		logger.Warn("invalid skip_events entry, skipping unknown names", "error", err)
	}

	sentryEnabled := false
	if cfg.SentryDSN != "" {
		err := sentry.Init(sentry.ClientOptions{
			Dsn: cfg.SentryDSN,
		})
		if err != nil {
			logger.Error("failed to initialize sentry", "error", err)
		} else {
			sentryEnabled = true
			logger.Info("sentry initialized", "dsn", cfg.SentryDSN)
			defer sentry.Flush(2 * time.Second)
		}
	}

	server := app.New(db, &fc, cfg.SlackWebhookURL, cfg.CompetitionID, cfg.SleepTimeSeconds, skipSet, sentryEnabled)
	if err := server.Run(context.Background()); err != nil {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

type healthResponse struct {
	Status    string `json:"status"`
	Redis     string `json:"redis"`
	Timestamp string `json:"timestamp"`
}

func healthHandler(db database.Database, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		resp := healthResponse{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		}

		err := db.Ping(ctx)
		if err != nil {
			resp.Status = "unhealthy"
			resp.Redis = fmt.Sprintf("error: %s", err.Error())
			logger.Warn("health check failed", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
		} else {
			resp.Status = "healthy"
			resp.Redis = "connected"
			w.WriteHeader(http.StatusOK)
		}

		w.Header().Set("Content-Type", "application/json")
		if encodeErr := json.NewEncoder(w).Encode(resp); encodeErr != nil {
			logger.Error("failed to encode health response", "error", encodeErr)
		}
	}
}

func handle(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
}
