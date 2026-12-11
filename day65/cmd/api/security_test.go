package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
	"addis-eats-api/internal/user"
)

func newSecurityTestApp(globalRate, globalBurst, loginRate, loginBurst float64) *application {
	dishes := menu.NewMemoryStore()
	tokens, _ := auth.NewManager("test-jwt-secret-key-at-least-32-bytes")
	return &application{
		logger:        slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
		dishes:        dishes,
		orders:        order.NewMemoryStore(dishes),
		users:         user.NewMemoryStore(),
		tokens:        tokens,
		refreshTokens: auth.NewMemoryRefreshStore(),
		globalLimiter: newRateLimiter(globalRate, globalBurst, 3*time.Minute),
		loginLimiter:  newRateLimiter(loginRate, loginBurst, 5*time.Minute),
		corsOrigins:   []string{"http://localhost:3000"},
	}
}

func TestRateLimiterAndSweep(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	rl := newRateLimiter(1, 2, 3*time.Minute)
	rl.now = func() time.Time { return now }

	if ok, _ := rl.allow("10.0.0.1"); !ok {
		t.Fatal("1st request should be allowed")
	}
	if ok, _ := rl.allow("10.0.0.1"); !ok {
		t.Fatal("2nd request (burst) should be allowed")
	}
	if ok, retry := rl.allow("10.0.0.1"); ok || retry < 1 {
		t.Fatalf("3rd request should be rate limited with Retry-After >= 1, got ok=%v retry=%d", ok, retry)
	}
	// Different IP has its own independent bucket
	if ok, _ := rl.allow("10.0.0.2"); !ok {
		t.Fatal("distinct IP should have independent bucket")
	}

	// Advance time past TTL and sweep
	now = now.Add(4 * time.Minute)
	rl.sweep()
	if len(rl.clients) != 0 {
		t.Errorf("expected sweep to remove stale buckets, got %d remaining", len(rl.clients))
	}
}

func TestGlobalAndLoginRateLimit429WithRetryAfter(t *testing.T) {
	app := newSecurityTestApp(10, 20, 0.2, 2)
	handler := app.routes()

	// Exceed stricter login limiter (burst=2)
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"phone":"0999999999","password":"wrong"}`))
		req.RemoteAddr = "192.0.2.10:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}

	// 3rd login attempt must return 429 with Retry-After header
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"phone":"0999999999","password":"wrong"}`))
	req.RemoteAddr = "192.0.2.10:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd login status = %d, want 429", rec.Code)
	}
	retryHeader := rec.Header().Get("Retry-After")
	if v, err := strconv.Atoi(retryHeader); err != nil || v < 1 {
		t.Errorf("expected numeric Retry-After >= 1, got %q", retryHeader)
	}
}

func TestPerRolePatchStructsAndOwnership(t *testing.T) {
	app := newSecurityTestApp(100, 100, 10, 10)
	handler := app.routes()

	cust1Tok, _ := app.tokens.IssueAccessToken("usr_1", "customer")
	cust3Tok, _ := app.tokens.IssueAccessToken("usr_3", "customer")
	adminTok, _ := app.tokens.IssueAccessToken("usr_2", "admin")

	orderLoc := seedOrderForUser(t, handler, cust1Tok)

	// 1. Customer can update delivery area on own order (normalized)
	patchArea := httptest.NewRequest(http.MethodPatch, orderLoc, strings.NewReader(`{"area":"  kazanchis  "}`))
	patchArea.Header.Set("Authorization", "Bearer "+cust1Tok)
	areaRec := httptest.NewRecorder()
	handler.ServeHTTP(areaRec, patchArea)
	if areaRec.Code != http.StatusOK {
		t.Fatalf("customer area patch status = %d, want 200; body=%s", areaRec.Code, areaRec.Body.String())
	}
	var updated struct {
		Order order.Order `json:"order"`
	}
	_ = json.NewDecoder(areaRec.Body).Decode(&updated)
	if updated.Order.Area != "Kazanchis" {
		t.Errorf("normalized area = %q, want 'Kazanchis'", updated.Order.Area)
	}

	// 2. Customer cannot advance status to confirmed -> 403
	badCust := httptest.NewRequest(http.MethodPatch, orderLoc, strings.NewReader(`{"status":"confirmed"}`))
	badCust.Header.Set("Authorization", "Bearer "+cust1Tok)
	badCustRec := httptest.NewRecorder()
	handler.ServeHTTP(badCustRec, badCust)
	if badCustRec.Code != http.StatusForbidden {
		t.Errorf("customer setting confirmed status = %d, want 403", badCustRec.Code)
	}

	// 3. Stranger customer gets 404 on PATCH
	stranger := httptest.NewRequest(http.MethodPatch, orderLoc, strings.NewReader(`{"status":"cancelled"}`))
	stranger.Header.Set("Authorization", "Bearer "+cust3Tok)
	strangerRec := httptest.NewRecorder()
	handler.ServeHTTP(strangerRec, stranger)
	if strangerRec.Code != http.StatusNotFound {
		t.Errorf("stranger PATCH status = %d, want 404", strangerRec.Code)
	}

	// 4. Admin struct rejects customer-only 'area' field -> 400
	adminArea := httptest.NewRequest(http.MethodPatch, orderLoc, strings.NewReader(`{"status":"confirmed","area":"Bole"}`))
	adminArea.Header.Set("Authorization", "Bearer "+adminTok)
	adminAreaRec := httptest.NewRecorder()
	handler.ServeHTTP(adminAreaRec, adminArea)
	if adminAreaRec.Code != http.StatusBadRequest {
		t.Errorf("admin sending area field status = %d, want 400", adminAreaRec.Code)
	}

	// 5. Customer can cancel their own pending order -> 200
	cancelReq := httptest.NewRequest(http.MethodPatch, orderLoc, strings.NewReader(`{"status":"cancelled"}`))
	cancelReq.Header.Set("Authorization", "Bearer "+cust1Tok)
	cancelRec := httptest.NewRecorder()
	handler.ServeHTTP(cancelRec, cancelReq)
	if cancelRec.Code != http.StatusOK {
		t.Errorf("customer cancel status = %d, want 200; body=%s", cancelRec.Code, cancelRec.Body.String())
	}
}
