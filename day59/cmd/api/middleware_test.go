package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
)

// Test 1: recoverPanic catches panics (e.g. nil-map write) and returns a 500 JSON envelope.
func TestRecoverPanicNilMap(t *testing.T) {
	app := newTestApp()

	nilMapHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]string
		m["boom"] = "panic"
	})

	handler := chain(nilMapHandler, app.recoverPanic)

	req := httptest.NewRequest(http.MethodGet, "/v1/panic", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if conn := rec.Header().Get("Connection"); conn != "close" {
		t.Errorf("Connection = %q, want 'close'", conn)
	}

	var env map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if _, ok := env["error"]; !ok {
		t.Errorf("expected 'error' envelope, got %v", env)
	}
}

// Test 2: requestID + logRequest log every request once with real status, duration, and request_id,
// without leaking sensitive query strings, headers, or bodies.
func TestRequestIDAndLogRequest(t *testing.T) {
	var logBuf bytes.Buffer
	dishes := menu.NewMemoryStore()
	app := &application{
		logger:      slog.New(slog.NewTextHandler(&logBuf, nil)),
		dishes:      dishes,
		orders:      order.NewMemoryStore(dishes),
		corsOrigins: []string{"http://localhost:3000"},
	}

	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/v1/dishes/999?secret_token=supersecret", nil)
	req.Header.Set("Authorization", "Bearer top-secret-jwt")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}

	reqID := rec.Header().Get("X-Request-ID")
	if !strings.HasPrefix(reqID, "req_") {
		t.Fatalf("X-Request-ID = %q, want prefix 'req_'", reqID)
	}

	logOutput := logBuf.String()
	lines := strings.Split(strings.TrimSpace(logOutput), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 log line, got %d:\n%s", len(lines), logOutput)
	}
	line := lines[0]
	for _, want := range []string{"request_id=" + reqID, "method=GET", "path=/v1/dishes/999", "status=404", "duration_ms="} {
		if !strings.Contains(line, want) {
			t.Errorf("log line %q missing %q", line, want)
		}
	}
	for _, secret := range []string{"supersecret", "top-secret-jwt", "Authorization"} {
		if strings.Contains(line, secret) {
			t.Errorf("log line leaked sensitive data %q: %s", secret, line)
		}
	}
}

// Test 3: secureHeaders and enableCORS enforce security headers and origin whitelist (no wildcard).
func TestSecureHeadersAndCORS(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("whitelisted origin preflight and security headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/v1/dishes", nil)
		req.Header.Set("Origin", "http://localhost:3000")
		req.Header.Set("Access-Control-Request-Method", "GET")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("preflight status = %d, want %d", rec.Code, http.StatusNoContent)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
			t.Errorf("Access-Control-Allow-Origin = %q, want 'http://localhost:3000'", got)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want 'nosniff'", got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("X-Frame-Options = %q, want 'DENY'", got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("Referrer-Policy = %q, want 'no-referrer'", got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'none'" {
			t.Errorf("Content-Security-Policy = %q, want \"default-src 'none'\"", got)
		}
	})

	t.Run("unlisted origin never receives Access-Control-Allow-Origin or wildcard", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
		req.Header.Set("Origin", "https://evil.example.com")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("expected empty Access-Control-Allow-Origin for unlisted origin, got %q", got)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want 'nosniff'", got)
		}
	})
}
