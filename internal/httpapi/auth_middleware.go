package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/ashirzad313/Cloud-Resource/internal/auth"
)

// An unexported typed key prevents accidental context-key collisions.
type userIDContextKey struct{}

func userIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userIDContextKey{}).(string)
	return id, ok && id != ""
}

// requireAuth wraps any handler with bearer-token authentication.
func requireAuth(tokens *auth.TokenManager, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if tokens == nil {
			writeError(w, http.StatusServiceUnavailable, codeUnavailable, "authentication unavailable")
			return
		}

		headers := r.Header.Values("Authorization")
		if len(headers) != 1 {
			writeUnauthorized(w)
			return
		}
		parts := strings.Fields(headers[0])
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) > 4096 {
			writeUnauthorized(w)
			return
		}

		userID, err := tokens.Verify(parts[1])
		if err != nil {
			writeUnauthorized(w)
			return
		}

		ctx := context.WithValue(r.Context(), userIDContextKey{}, userID)
		authenticated := r.WithContext(ctx)
		next.ServeHTTP(w, authenticated)
		// The nested VM mux selects its pattern on the context-bearing copy.
		// Propagate only that pattern for the outer access log.
		r.Pattern = authenticated.Pattern
	})
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="cloud-resource"`)
	writeError(w, http.StatusUnauthorized, codeAuthRequired, "valid bearer token required")
}

// identity demonstrates that a protected handler receives the verified subject.
// It does not retrieve the account or check VM ownership.
func identity(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		writeUnauthorized(w)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		UserID string `json:"user_id"`
	}{UserID: userID})
}
