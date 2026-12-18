package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPBoundaryRecoversBeforeResponse(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := requestLogging(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "999")
		w.Header().Set("Location", "/private-path")
		panic("private-panic-details")
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest("GET", "/health", nil))

	var body ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if res.Code != http.StatusInternalServerError || body.Code != codeInternal ||
		body.Error != "internal server error" {
		t.Fatalf("unexpected recovered response: %d %s", res.Code, res.Body.String())
	}
	if res.Header().Get("Content-Length") != "" || res.Header().Get("Location") != "" {
		t.Fatal("headers prepared by failed handler were retained")
	}
	id := res.Header().Get("X-Request-ID")
	if id == "" || res.Header().Get("X-Content-Type-Options") != "nosniff" ||
		res.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("missing response headers")
	}
	if strings.Contains(logs.String(), "private-") || strings.Contains(res.Body.String(), "private-") {
		t.Fatal("panic details were exposed")
	}

	decoder := json.NewDecoder(&logs)
	for i, message := range []string{"HTTP handler panic", "HTTP request completed"} {
		var entry struct {
			RequestID string `json:"request_id"`
			Message   string `json:"msg"`
			Status    int    `json:"status"`
		}
		if err := decoder.Decode(&entry); err != nil {
			t.Fatal(err)
		}
		if entry.RequestID != id || entry.Message != message || (i == 1 && entry.Status != 500) {
			t.Fatalf("unexpected log: %+v", entry)
		}
	}
}

func TestHTTPBoundaryAbortsAfterResponseStarts(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := requestLogging(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial"))
		panic("private-panic-details")
	}))
	res := httptest.NewRecorder()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		handler.ServeHTTP(res, httptest.NewRequest("GET", "/health", nil))
	}()
	if recovered != http.ErrAbortHandler {
		t.Fatalf("expected net/http abort after response was committed")
	}
	if res.Code != http.StatusAccepted || res.Body.String() != "partial" {
		t.Fatal("committed response was overwritten")
	}
	if strings.Contains(logs.String(), "private-") || !strings.Contains(logs.String(), "HTTP request aborted") {
		t.Fatal("expected a sanitized abort log")
	}
}

func TestNoSniffOnNormalResponse(t *testing.T) {
	var logs bytes.Buffer
	router := NewRouter(nil, nil, nil, nil, slog.New(slog.NewJSONHandler(&logs, nil)))
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest("GET", "/health", nil))
	if res.Code != http.StatusOK || res.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("health response must have the nosniff header")
	}
}
