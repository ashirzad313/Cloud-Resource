package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// run returns only after its deferred resource cleanup has executed.
	if err := run(ctx, logger); err != nil {
		logger.Error("API exited with error", "component", "startup", "error", err)
		os.Exit(1)
	}
	logger.Info("API shutdown complete", "component", "startup")
}

func run(ctx context.Context, logger *slog.Logger) error {
	startup := logger.With("component", "startup")
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	var pool *pgxpool.Pool
	databaseURL, err := setting("DATABASE_URL")
	if err != nil {
		return err
	}
	if databaseURL != "" {
		connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		pool, err = pgxpool.New(connectCtx, databaseURL)
		if err == nil {
			err = pool.Ping(connectCtx)
		}
		cancel()

		if err != nil {
			if pool != nil {
				pool.Close()
			}
			if ctx.Err() != nil {
				return nil
			}
			// Raw connection errors may contain credentials.
			return errors.New("connect to PostgreSQL failed")
		}

		defer func() {
			pool.Close()
			startup.Info("PostgreSQL pool closed")
		}()
		startup.Info("connected to PostgreSQL")

		migrationCtx, cancelMigrations := context.WithTimeout(ctx, 30*time.Second)
		applied, err := migrations.Apply(migrationCtx, pool)
		cancelMigrations()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return errors.New("database migrations failed")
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
		secret, err := setting("JWT_SECRET")
		if err != nil {
			return err
		}
		tokens, err = auth.NewTokenManager(secret)
		if err != nil {
			return errors.New("JWT_SECRET must be a hex-encoded 32-byte random key")
		}
		authService = auth.NewService(postgres.NewUserRepository(pool), tokens)

		// Keep the worker alive while HTTP requests drain. Cancel and join
		// it before the earlier deferred pool.Close runs.
		workerCtx, stopWorker := context.WithCancel(context.Background())
		workerDone := make(chan struct{})
		worker := vm.NewWorker(repository)
		go func() {
			defer close(workerDone)
			worker.Run(workerCtx)
		}()
		defer func() {
			stopWorker()
			<-workerDone
		}()
	}

	if ctx.Err() != nil {
		return nil
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           httpapi.NewRouter(database, vmService, authService, tokens, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen for HTTP: %w", err)
	}
	startup.Info("API listening", "port", port)
	return serveHTTP(ctx, server, listener, logger, 15*time.Second)
}
