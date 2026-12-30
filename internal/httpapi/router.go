package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/auth"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

// DatabasePinger describes the one database operation this HTTP layer needs.
// pgxpool.Pool satisfies this interface without any extra adapter code.
type DatabasePinger interface {
	Ping(context.Context) error
}

// NewRouter configures the application's HTTP routes.
func NewRouter(database DatabasePinger, service *vm.Service, authService *auth.Service, tokens *auth.TokenManager, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /ready", readinessHandler(database))
	accounts := authHandler{service: authService}
	mux.HandleFunc("POST /auth/register", accounts.register)
	mux.HandleFunc("POST /auth/login", accounts.login)
	mux.Handle("GET /auth/me", requireAuth(tokens, http.HandlerFunc(identity)))
	mux.HandleFunc("/health", methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/ready", methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/auth/register", methodNotAllowed("POST"))
	mux.HandleFunc("/auth/login", methodNotAllowed("POST"))
	mux.Handle("/auth/me", requireAuth(tokens, methodNotAllowed("GET, HEAD")))
	mux.HandleFunc("/", routeNotFound)

	// All VM routes share the same authentication boundary.
	vmRoutes := http.NewServeMux()
	handler := vmHandler{service: service}
	vmRoutes.HandleFunc("GET /vms", handler.list)
	vmRoutes.HandleFunc("POST /vms", handler.create)
	vmRoutes.HandleFunc("POST /vms/ec2", handler.provision)
	vmRoutes.HandleFunc("POST /vms/{id}/terminate", handler.terminate)
	vmRoutes.HandleFunc("/vms/{id}/terminate", methodNotAllowed("POST"))
	vmRoutes.HandleFunc("GET /vms/{id}", handler.get)
	vmRoutes.HandleFunc("DELETE /vms/{id}", handler.delete)
	vmRoutes.HandleFunc("POST /vms/{id}/start", handler.start)
	vmRoutes.HandleFunc("POST /vms/{id}/stop", handler.stop)
	vmRoutes.HandleFunc("GET /vms/{id}/events", handler.events)
	vmRoutes.HandleFunc("/vms", methodNotAllowed("GET, HEAD, POST"))
	vmRoutes.HandleFunc("/vms/{id}", methodNotAllowed("GET, HEAD, DELETE"))
	vmRoutes.HandleFunc("/vms/{id}/start", methodNotAllowed("POST"))
	vmRoutes.HandleFunc("/vms/{id}/stop", methodNotAllowed("POST"))
	vmRoutes.HandleFunc("/vms/{id}/events", methodNotAllowed("GET, HEAD"))
	vmRoutes.HandleFunc("/", routeNotFound)
	protectedVMs := requireAuth(tokens, vmRoutes)
	mux.Handle("/vms", protectedVMs)
	mux.Handle("/vms/", protectedVMs)
	return requestLogging(logger, mux)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	writeStatus(w, http.StatusOK, "ok")
}

func readinessHandler(database DatabasePinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if database == nil {
			writeStatus(w, http.StatusServiceUnavailable, "not_ready")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := database.Ping(ctx); err != nil {
			writeStatus(w, http.StatusServiceUnavailable, "not_ready")
			return
		}

		writeStatus(w, http.StatusOK, "ready")
	}
}

func writeStatus(w http.ResponseWriter, code int, status string) {
	writeJSON(w, code, struct {
		Status string `json:"status"`
	}{Status: status})
}
