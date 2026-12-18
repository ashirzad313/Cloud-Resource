package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ashirzad313/Cloud-Resource/internal/auth"
)

func TestRequestLoggingRouter(t *testing.T) {
	tokens, err := auth.NewTokenManager(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	token, err := tokens.Issue("12345678-1234-1234-1234-123456789abc")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, method, target, authorization, body string
		status                                    int
		route, level                              string
	}{
		{name: "health", method: "GET", target: "/health", status: 200, route: "/health", level: "INFO"},
		{name: "readiness without database", method: "GET", target: "/ready", status: 503, route: "/ready", level: "ERROR"},
		{name: "auth rejection", method: "GET", target: "/vms/private-vm-id?secret=private-query", authorization: "Bearer private-token", status: 401, route: "/vms/", level: "WARN"},
		{name: "nested route", method: "POST", target: "/vms/private-vm-id/start?secret=private-query", authorization: "Bearer " + token.AccessToken, status: 503, route: "/vms/{id}/start", level: "ERROR"},
		{name: "login", method: "POST", target: "/auth/login", body: `{"email":"private-email@example.test","password":"private-password"}`, status: 503, route: "/auth/login", level: "ERROR"},
		{name: "unknown route", method: "GET", target: "/private-path", status: 404, route: "unmatched", level: "WARN"},
		{name: "wrong method", method: "PUT", target: "/health", status: 405, route: "/health", level: "WARN"},
		{name: "custom method", method: "PRIVATE-METHOD", target: "/health", status: 405, route: "/health", level: "WARN"},
		{name: "canonical redirect", method: "GET", target: "/vms/private-vm-id//start", status: http.StatusTemporaryRedirect, route: "unmatched", level: "INFO"},
	}

	seen := map[string]bool{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&output, nil))
			router := NewRouter(nil, nil, nil, tokens, logger)

			req := httptest.NewRequest(tt.method, tt.target, strings.NewReader(tt.body))
			req.Header.Set("X-Request-ID", "private-client-id")
			req.Header.Set("Authorization", tt.authorization)
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			if res.Code != tt.status {
				t.Fatalf("response status = %d, want %d", res.Code, tt.status)
			}
			if tt.name == "health" && res.Body.String() != "{\"status\":\"ok\"}\n" {
				t.Fatalf("health body changed: %q", res.Body.String())
			}
			id := res.Header().Get("X-Request-ID")
			if id == "" || id == "private-client-id" || seen[id] {
				t.Fatalf("expected a fresh server-generated request ID")
			}
			seen[id] = true

			if bytes.Count(output.Bytes(), []byte("\n")) != 1 {
				t.Fatalf("expected exactly one access log, got %q", output.String())
			}
			var entry struct {
				Component string  `json:"component"`
				RequestID string  `json:"request_id"`
				Method    string  `json:"method"`
				Route     string  `json:"route"`
				Status    int     `json:"status"`
				Level     string  `json:"level"`
				Duration  *int64  `json:"duration_ms"`
			}
			if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
				t.Fatal(err)
			}
			method := tt.method
			if method == "PRIVATE-METHOD" {
				method = "OTHER"
			}
			if entry.Component != "http" || entry.RequestID != id || entry.Status != tt.status ||
				entry.Route != tt.route || entry.Level != tt.level || entry.Method != method ||
				entry.Duration == nil || *entry.Duration < 0 {
				t.Fatalf("unexpected access log: %s", output.String())
			}
			for _, secret := range []string{"private-", "PRIVATE-METHOD", token.AccessToken} {
				if strings.Contains(output.String(), secret) {
					t.Fatal("access log contains client-supplied sensitive data")
				}
			}
		})
	}
}

func TestRequestLoggingStatusAndContext(t *testing.T) {
	for _, tt := range []struct {
		name    string
		handler http.HandlerFunc
		status  int
	}{
		{name: "implicit status", handler: func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}, status: 200},
		{name: "empty response", handler: func(w http.ResponseWriter, r *http.Request) {}, status: 200},
		{name: "first final status", handler: func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			w.WriteHeader(http.StatusInternalServerError)
		}, status: 202},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&output, nil))
			handler := requestLogging(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestLogger(r.Context()).Info("handler message")
				tt.handler.ServeHTTP(w, r)
			}))
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequest("GET", "/health", nil))
			decoder := json.NewDecoder(&output)
			for i := 0; i < 2; i++ {
				var entry struct {
					RequestID string  `json:"request_id"`
					Status    int     `json:"status"`
				}
				if err := decoder.Decode(&entry); err != nil {
					t.Fatal(err)
				}
				if entry.RequestID == "" || entry.RequestID != res.Header().Get("X-Request-ID") {
					t.Fatal("handler and access logs must share the response request ID")
				}
				if i == 1 && (entry.Status != tt.status || res.Code != tt.status) {
					t.Fatalf("logged status = %d, response status = %d, want %d", entry.Status, res.Code, tt.status)
				}
			}
		})
	}
}
