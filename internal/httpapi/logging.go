package httpapi

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type requestLoggerKey struct{}

func requestLogger(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(requestLoggerKey{}).(*slog.Logger); ok {
		return logger
	}
	return slog.Default()
}

// responseRecorder observes the first final status without changing the response.
type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (w *responseRecorder) WriteHeader(status int) {
	w.ResponseWriter.WriteHeader(status)
	if w.status == 0 && (status >= 200 || status == http.StatusSwitchingProtocols) {
		w.status = status
	}
}

func (w *responseRecorder) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

func (w *responseRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// requestLogging runs outside the router and authentication middleware, so
// rejected requests are logged too. It also recovers handler panics before a
// final response has been sent. Generate our own ID rather than trusting
// an arbitrary client-supplied header.
func requestLogging(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		requestID := rand.Text()
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("X-Content-Type-Options", "nosniff")

		logger := logger.With("component", "http", "request_id", requestID)
		r = r.WithContext(context.WithValue(r.Context(), requestLoggerKey{}, logger))
		recorder := &responseRecorder{ResponseWriter: w}

		defer func() {
			if recovered := recover(); recovered != nil {
				// Do not expose arbitrary panic values or raw request data.
				if recovered == http.ErrAbortHandler || recorder.status != 0 {
					logger.Error("HTTP request aborted",
						"method", logMethod(r.Method),
						"route", logRoute(r.Pattern, recorder.status),
						"status", recorder.status,
						"duration_ms", time.Since(started).Milliseconds(),
					)
					// Once a final response starts, we cannot replace it with a
					// valid JSON 500. Let net/http abort the connection instead.
					panic(http.ErrAbortHandler)
				}
				logger.Error("HTTP handler panic")
				// Remove headers prepared by the failed handler.
				clear(w.Header())
				w.Header().Set("X-Request-ID", requestID)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				writeError(recorder, http.StatusInternalServerError, codeInternal, "internal server error")
			}

			status := recorder.status
			if status == 0 {
				status = http.StatusOK
			}

			level := slog.LevelInfo
			switch {
			case status >= 500:
				level = slog.LevelError
			case status >= 400:
				level = slog.LevelWarn
			}

			logger.Log(r.Context(), level, "HTTP request completed",
				"method", logMethod(r.Method),
				"route", logRoute(r.Pattern, status),
				"status", status,
				"duration_ms", time.Since(started).Milliseconds(),
			)
		}()

		next.ServeHTTP(recorder, r)
	})
}

// Only log known HTTP verbs. An arbitrary method is also client input.
func logMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodConnect,
		http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}

// ServeMux normally exposes the registered route pattern, but redirects can
// expose a literal path. Allow only the application's static route templates.
// This also avoids logging IDs, query parameters and unknown paths.
func logRoute(pattern string, status int) string {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return "redirect"
	}

	if _, path, ok := strings.Cut(pattern, " "); ok {
		pattern = path
	}
	switch pattern {
	case "/health", "/ready", "/auth/register", "/auth/login", "/auth/me",
		"/vms", "/vms/", "/vms/{id}", "/vms/{id}/start", "/vms/{id}/stop",
		"/vms/{id}/events":
		return pattern
	default:
		return "unmatched"
	}
}
