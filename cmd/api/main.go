package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/auth"
	"github.com/ashirzad313/Cloud-Resource/internal/httpapi"
	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/ashirzad313/Cloud-Resource/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	startup := logger.With("component", "startup")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	var pool *pgxpool.Pool
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		var err error
		pool, err = pgxpool.New(ctx, databaseURL)
		if err == nil {
			err = pool.Ping(ctx)
		}
		cancel()

		if err != nil {
			if pool != nil {
				pool.Close()
			}
			startup.Error("connect to PostgreSQL failed")
			os.Exit(1)
		}

		defer pool.Close()
		startup.Info("connected to PostgreSQL")

		migrationCtx, cancelMigrations := context.WithTimeout(context.Background(), 30*time.Second)
		applied, err := migrations.Apply(migrationCtx, pool)
		cancelMigrations()
		if err != nil {
			pool.Close()
			startup.Error("database migrations failed")
			os.Exit(1)
		}

		if len(applied) == 0 {
			startup.Info("database migrations up to date")
		} else {
			for _, name := range applied {
				startup.Info("applied migration", "migration", name)
			}
		}
	} else {
		startup.Warn("DATABASE_URL is not set; /ready will report unavailable")
	}

	// Assemble application dependencies in one place.
	var database httpapi.DatabasePinger
	var vmService *vm.Service
	var authService *auth.Service
	var tokens *auth.TokenManager
	if pool != nil {
		database = pool
		repository := postgres.NewVMRepository(pool)
		vmService = vm.NewService(repository)
		var err error
		tokens, err = auth.NewTokenManager(os.Getenv("JWT_SECRET"))
		if err != nil {
			startup.Error("JWT_SECRET must be a hex-encoded 32-byte random key")
			os.Exit(1)
		}
		authService = auth.NewService(postgres.NewUserRepository(pool), tokens)

		// The worker must not inherit an individual HTTP request's context.
		workerCtx, stopWorker := context.WithCancel(context.Background())
		defer stopWorker()
		worker := vm.NewWorker(repository)
		go worker.Run(workerCtx)
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           httpapi.NewRouter(database, vmService, authService, tokens, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	startup.Info("API listening", "port", port)
	if err := server.ListenAndServe(); err != nil {
		startup.Error("HTTP server stopped unexpectedly", "error", err)
		os.Exit(1)
	}
}
