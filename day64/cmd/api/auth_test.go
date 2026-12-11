package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
	"addis-eats-api/internal/user"
)

func TestRunRefusesMissingJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	if err := run(); !errors.Is(err, auth.ErrMissingSecret) {
		t.Fatalf("run() err = %v, want ErrMissingSecret", err)
	}
}

func TestAuthLoginRefreshRotationAndProtectedWrites(t *testing.T) {
	var logBuf bytes.Buffer
	dishes := menu.NewMemoryStore()
	tokens, _ := auth.NewManager("test-jwt-secret-key-at-least-32-bytes")
	app := &application{
		logger:        slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})),
		dishes:        dishes,
		orders:        order.NewMemoryStore(dishes),
		users:         user.NewMemoryStore(),
		tokens:        tokens,
		refreshTokens: auth.NewMemoryRefreshStore(),
		corsOrigins:   []string{"http://localhost:3000"},
	}
	handler := app.routes()

	// 1. GET /v1/dishes remains public (no Authorization header)
	dishReq := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	dishRec := httptest.NewRecorder()
	handler.ServeHTTP(dishRec, dishReq)
	if dishRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/dishes status = %d, want 200", dishRec.Code)
	}

	// 2. Write routes reject missing Authorization header with 401
	unauthReq := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(`{}`))
	unauthRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST /v1/orders status = %d, want 401", unauthRec.Code)
	}

	// 3. Unknown phone and wrong password return identical status and body
	unknownReq := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"phone":"0999999999","password":"wrong"}`))
	unknownRec := httptest.NewRecorder()
	handler.ServeHTTP(unknownRec, unknownReq)

	wrongReq := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"phone":"0911223344","password":"wrong"}`))
	wrongRec := httptest.NewRecorder()
	handler.ServeHTTP(wrongRec, wrongReq)

	if unknownRec.Code != http.StatusUnauthorized || wrongRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for both, got %d and %d", unknownRec.Code, wrongRec.Code)
	}
	if unknownRec.Body.String() != wrongRec.Body.String() {
		t.Fatalf("body mismatch between unknown phone (%s) and wrong password (%s)", unknownRec.Body.String(), wrongRec.Body.String())
	}

	// 4. Valid login returns access_token and refresh_token
	loginReq := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"phone":"0911223344","password":"addiseats123"}`))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200; body=%s", loginRec.Code, loginRec.Body.String())
	}

	var loginBody struct {
		Auth auth.TokenPair `json:"auth"`
	}
	if err := json.NewDecoder(loginRec.Body).Decode(&loginBody); err != nil {
		t.Fatalf("decode login response failed: %v", err)
	}
	if loginBody.Auth.AccessToken == "" || loginBody.Auth.RefreshToken == "" {
		t.Fatalf("expected non-empty tokens, got %+v", loginBody.Auth)
	}

	// 5. Refresh rotates to a new pair and rejects reuse of the old refresh token
	refreshBody := `{"refresh_token":"` + loginBody.Auth.RefreshToken + `"}`
	refReq := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader(refreshBody))
	refRec := httptest.NewRecorder()
	handler.ServeHTTP(refRec, refReq)
	if refRec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, want 200; body=%s", refRec.Code, refRec.Body.String())
	}

	var rotated struct {
		Auth auth.TokenPair `json:"auth"`
	}
	if err := json.NewDecoder(refRec.Body).Decode(&rotated); err != nil {
		t.Fatalf("decode refresh failed: %v", err)
	}
	if rotated.Auth.RefreshToken == loginBody.Auth.RefreshToken {
		t.Error("expected rotated refresh token to differ from original")
	}

	// Reusing the old refresh token must fail with 401
	reuseReq := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader(refreshBody))
	reuseRec := httptest.NewRecorder()
	handler.ServeHTTP(reuseRec, reuseReq)
	if reuseRec.Code != http.StatusUnauthorized {
		t.Fatalf("reused refresh status = %d, want 401", reuseRec.Code)
	}

	// 6. Rotated access token authorizes POST /v1/orders
	orderPayload := `{"customer":"Abebe Bikila","phone":"0911223344","area":"Bole","items":[{"dish_id":1,"quantity":1}]}`
	orderReq := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(orderPayload))
	orderReq.Header.Set("Authorization", "Bearer "+rotated.Auth.AccessToken)
	orderRec := httptest.NewRecorder()
	handler.ServeHTTP(orderRec, orderReq)
	if orderRec.Code != http.StatusCreated {
		t.Fatalf("authenticated POST /v1/orders status = %d, want 201; body=%s", orderRec.Code, orderRec.Body.String())
	}

	// 7. No token, hash, or password appears anywhere in log output
	logs := logBuf.String()
	for _, secret := range []string{"addiseats123", loginBody.Auth.AccessToken, loginBody.Auth.RefreshToken, rotated.Auth.AccessToken, rotated.Auth.RefreshToken} {
		if strings.Contains(logs, secret) {
			t.Errorf("log output leaked secret %q", secret)
		}
	}
}

func TestOpenAPIHasBearerAuth(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/swagger/openapi.json", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var spec struct {
		Components struct {
			SecuritySchemes map[string]any `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&spec); err != nil {
		t.Fatalf("decode openapi.json failed: %v", err)
	}
	if _, ok := spec.Components.SecuritySchemes["bearerAuth"]; !ok {
		t.Errorf("expected bearerAuth in components.securitySchemes")
	}
}
