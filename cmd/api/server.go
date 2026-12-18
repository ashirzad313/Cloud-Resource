package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// serveHTTP owns the listener and drains active HTTP requests before returning.
// A fresh context gives shutdown time even though the signal context is canceled.
func serveHTTP(ctx context.Context, server *http.Server, listener net.Listener, logger *slog.Logger, drainTimeout time.Duration) error {
	logger = logger.With("component", "startup")
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()

	var serveErr error
	serveReturned := false
	select {
	case serveErr = <-done:
		serveReturned = true
	case <-ctx.Done():
	}

	logger.Info("HTTP shutdown requested")
	drainCtx, cancel := context.WithTimeout(context.Background(), drainTimeout)
	defer cancel()

	drainErr := server.Shutdown(drainCtx)
	if drainErr != nil {
		logger.Warn("HTTP shutdown deadline reached; closing connections")
		_ = server.Close()
	}
	if !serveReturned {
		serveErr = <-done
	}
	if drainErr != nil {
		return fmt.Errorf("drain HTTP requests: %w", drainErr)
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", serveErr)
	}

	logger.Info("HTTP requests drained")
	return nil
}
