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

// Test 2: requestID + logRequest emit valid JSON with real status, numeric duration_ms,
// request_id, level policy (health at DEBUG, 404 at WARN), and no sensitive data.
func TestRequestIDAndLogRequest(t *testing.T) {
	var logBuf bytes.Buffer
	dishes := menu.NewMemoryStore()
	app := &application{
		logger:      slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})),
		dishes:      dishes,
		orders:      order.NewMemoryStore(dishes),
		corsOrigins: []string{"http://localhost:3000"},
	}

	handler := app.routes()

	// Health check at INFO level should not emit any log line
	healthReq := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	healthRec := httptest.NewRecorder()
	handler.ServeHTTP(healthRec, healthReq)
	if healthRec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", healthRec.Code)
	}
	if logBuf.Len() != 0 {
		t.Fatalf("expected /v1/health not to log at INFO level, got: %s", logBuf.String())
	}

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

	logOutput := strings.TrimSpace(logBuf.String())
	lines := strings.Split(logOutput, "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 log line, got %d:\n%s", len(lines), logOutput)
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &parsed); err != nil {
		t.Fatalf("log line is not valid JSON: %v\nline: %s", err, lines[0])
	}
	if parsed["request_id"] != reqID {
		t.Errorf("request_id = %v, want %q", parsed["request_id"], reqID)
	}
	if parsed["level"] != "WARN" {
		t.Errorf("level = %v, want 'WARN'", parsed["level"])
	}
	if parsed["status"] != float64(http.StatusNotFound) {
		t.Errorf("status = %v, want 404", parsed["status"])
	}
	if _, ok := parsed["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms = %T (%v), want JSON number", parsed["duration_ms"], parsed["duration_ms"])
	}
	for _, secret := range []string{"supersecret", "top-secret-jwt", "Authorization"} {
		if strings.Contains(lines[0], secret) {
			t.Errorf("log line leaked sensitive data %q: %s", secret, lines[0])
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

func TestSwaggerAndOpenAPISpec(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	uiReq := httptest.NewRequest(http.MethodGet, "/swagger", nil)
	uiRec := httptest.NewRecorder()
	handler.ServeHTTP(uiRec, uiReq)
	if uiRec.Code != http.StatusOK {
		t.Fatalf("GET /swagger status = %d, want 200", uiRec.Code)
	}
	if !strings.Contains(uiRec.Body.String(), "/swagger/openapi.json") {
		t.Errorf("Swagger HTML does not reference /swagger/openapi.json")
	}

	specReq := httptest.NewRequest(http.MethodGet, "/swagger/openapi.json", nil)
	specRec := httptest.NewRecorder()
	handler.ServeHTTP(specRec, specReq)
	if specRec.Code != http.StatusOK {
		t.Fatalf("GET /swagger/openapi.json status = %d, want 200", specRec.Code)
	}

	var spec struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.NewDecoder(specRec.Body).Decode(&spec); err != nil {
		t.Fatalf("openapi.json is invalid JSON: %v", err)
	}

	requiredOps := map[string][]string{
		"/v1/health":      {"get"},
		"/v1/dishes":      {"get"},
		"/v1/dishes/{id}": {"get"},
		"/v1/orders":      {"post"},
		"/v1/orders/{id}": {"get", "patch"},
	}
	for path, methods := range requiredOps {
		ops, ok := spec.Paths[path]
		if !ok {
			t.Errorf("openapi.json missing path %q", path)
			continue
		}
		for _, m := range methods {
			if _, ok := ops[m]; !ok {
				t.Errorf("openapi.json path %q missing method %q", path, m)
			}
		}
	}
}
