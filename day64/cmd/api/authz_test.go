package main

import (
	"bytes"
	"encoding/json"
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

func newAuthzTestApp(logBuf *bytes.Buffer) *application {
	dishes := menu.NewMemoryStore()
	tokens, _ := auth.NewManager("test-jwt-secret-key-at-least-32-bytes")
	return &application{
		logger:        slog.New(slog.NewJSONHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})),
		dishes:        dishes,
		orders:        order.NewMemoryStore(dishes),
		users:         user.NewMemoryStore(),
		tokens:        tokens,
		refreshTokens: auth.NewMemoryRefreshStore(),
		corsOrigins:   []string{"http://localhost:3000"},
	}
}

func seedOrderForUser(t *testing.T, handler http.Handler, token string) string {
	t.Helper()
	payload := `{"customer":"Abebe","phone":"0911223344","area":"Bole","items":[{"dish_id":1,"quantity":1}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seedOrder status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	return rec.Header().Get("Location")
}

// 12 Authorization & BOLA tests covering 401, 403, 404, token-scoped lists, and role logging.
func TestAuthorizationMatrixAndBOLA(t *testing.T) {
	var logBuf bytes.Buffer
	app := newAuthzTestApp(&logBuf)
	handler := app.routes()

	cust1Tok, _ := app.tokens.IssueAccessToken("usr_1", "customer")
	cust3Tok, _ := app.tokens.IssueAccessToken("usr_3", "customer")
	adminTok, _ := app.tokens.IssueAccessToken("usr_2", "admin")

	orderLoc := seedOrderForUser(t, handler, cust1Tok)

	t.Run("01_missing_token_on_POST_orders_401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("02_invalid_token_on_GET_orders_401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/orders", nil)
		req.Header.Set("Authorization", "Bearer invalid.jwt.token")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("03_missing_token_on_GET_order_by_id_401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, orderLoc, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("04_missing_token_on_PATCH_order_401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, orderLoc, strings.NewReader(`{"status":"confirmed"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("05_customer_cannot_PATCH_order_status_403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, orderLoc, strings.NewReader(`{"status":"confirmed"}`))
		req.Header.Set("Authorization", "Bearer "+cust1Tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("06_admin_can_PATCH_order_status_200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, orderLoc, strings.NewReader(`{"status":"confirmed"}`))
		req.Header.Set("Authorization", "Bearer "+adminTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("07_stranger_customer_GET_order_returns_404_BOLA_blocked", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, orderLoc, nil)
		req.Header.Set("Authorization", "Bearer "+cust3Tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("08_owner_customer_GET_order_returns_200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, orderLoc, nil)
		req.Header.Set("Authorization", "Bearer "+cust1Tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("09_admin_GET_any_order_returns_200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, orderLoc, nil)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("10_GET_orders_collection_scoped_from_token", func(t *testing.T) {
		// cust3 has 0 orders; cust1 has 1; admin sees 1
		for _, tc := range []struct {
			name  string
			token string
			want  int
		}{
			{"cust3_sees_0", cust3Tok, 0},
			{"cust1_sees_1", cust1Tok, 1},
			{"admin_sees_1", adminTok, 1},
		} {
			req := httptest.NewRequest(http.MethodGet, "/v1/orders", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status = %d, want 200", tc.name, rec.Code)
			}
			var body struct {
				Orders []order.Order `json:"orders"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("%s: decode failed: %v", tc.name, err)
			}
			if len(body.Orders) != tc.want {
				t.Errorf("%s: got %d orders, want %d", tc.name, len(body.Orders), tc.want)
			}
		}
	})

	t.Run("11_GET_orders_rejects_scope_query_parameter_400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/orders?user_id=usr_1", nil)
		req.Header.Set("Authorization", "Bearer "+cust3Tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("12_GET_dishes_public_and_role_logged", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET /v1/dishes status = %d, want 200", rec.Code)
		}

		logs := logBuf.String()
		for _, wantRole := range []string{`"role":"customer"`, `"role":"admin"`, `"role":"anonymous"`} {
			if !strings.Contains(logs, wantRole) {
				t.Errorf("expected %s in logs:\n%s", wantRole, logs)
			}
		}
	})
}
