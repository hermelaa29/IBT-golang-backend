package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/notify"
	"addis-eats-api/internal/order"
	"addis-eats-api/internal/user"
)

func newTestApp() *application {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	dishes := menu.NewMemoryStore()
	orders := order.NewMemoryStore(dishes)
	tokens, _ := auth.NewManager("test-jwt-secret-key-at-least-32-bytes")
	return &application{
		logger:        logger,
		dishes:        dishes,
		orders:        orders,
		users:         user.NewMemoryStore(),
		notifier:      notify.NewDispatcher(notify.NewLogNotifier(logger), logger),
		tokens:        tokens,
		refreshTokens: auth.NewMemoryRefreshStore(),
		corsOrigins:   []string{"http://localhost:3000", "https://addiseats.et"},
	}
}

func testAuthToken(t *testing.T, app *application) string {
	t.Helper()
	tok, err := app.tokens.IssueAccessToken("usr_1", "customer")
	if err != nil {
		t.Fatalf("IssueAccessToken failed: %v", err)
	}
	return tok
}

func testAdminToken(t *testing.T, app *application) string {
	t.Helper()
	tok, err := app.tokens.IssueAccessToken("usr_2", "admin")
	if err != nil {
		t.Fatalf("IssueAccessToken failed: %v", err)
	}
	return tok
}

func TestHealthEndpoint(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want 'no-store'", cc)
	}
}

func TestDishEndpoints(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("GET /v1/dishes returns 8 dishes with pagination meta and Cache-Control", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=60" {
			t.Errorf("Cache-Control = %q, want 'public, max-age=60'", cc)
		}

		var body struct {
			Dishes []menu.Dish   `json:"dishes"`
			Meta   menu.Metadata `json:"meta"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if len(body.Dishes) != 8 || body.Meta.Total != 8 || body.Meta.Count != 8 {
			t.Errorf("got %d dishes (total=%d, count=%d), want 8", len(body.Dishes), body.Meta.Total, body.Meta.Count)
		}
	})

	t.Run("GET /v1/dishes paginates, filters, and sorts", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes?category=vegetarian&fasting=true&sort=-price_santim&page=2&page_size=2", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
		}

		var body struct {
			Dishes []menu.Dish   `json:"dishes"`
			Meta   menu.Metadata `json:"meta"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if body.Meta.Total != 3 || body.Meta.Count != 1 || body.Meta.Page != 2 {
			t.Errorf("unexpected pagination meta: %+v", body.Meta)
		}
		if len(body.Dishes) != 1 || body.Dishes[0].Name != "Misir Wat" {
			t.Errorf("expected Misir Wat on page 2, got %+v", body.Dishes)
		}
	})

	t.Run("GET /v1/dishes rejects bad query params with 400", func(t *testing.T) {
		for _, target := range []string{"/v1/dishes?fasting=maybe", "/v1/dishes?sort=unknown", "/v1/dishes?page_size=101", "/v1/dishes?pageSize=10"} {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s: status = %d, want %d", target, rec.Code, http.StatusBadRequest)
			}
		}
	})

	t.Run("GET /v1/dishes/1, 999, abc", func(t *testing.T) {
		cases := []struct {
			path string
			code int
		}{
			{"/v1/dishes/1", http.StatusOK},
			{"/v1/dishes/999", http.StatusNotFound},
			{"/v1/dishes/abc", http.StatusBadRequest},
		}
		for _, tc := range cases {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Errorf("%s: status = %d, want %d", tc.path, rec.Code, tc.code)
			}
		}
	})
}

func TestOrderEndpointsAndValidation(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("POST, GET, and PATCH /v1/orders/{id} with phone/area normalization and 409", func(t *testing.T) {
		tok := testAuthToken(t, app)
		payload := `{"customer":"Abebe Bikila","phone":"0911-22-33-44","area":"  bole   medhanialem  ","items":[{"dish_id":1,"quantity":2},{"dish_id":5,"quantity":1}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusCreated, rec.Body.String())
		}

		loc := rec.Header().Get("Location")
		var created struct {
			Order order.Order `json:"order"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if created.Order.Phone != "+251911223344" {
			t.Errorf("normalized phone = %q, want '+251911223344'", created.Order.Phone)
		}
		if created.Order.Area != "Bole Medhanialem" {
			t.Errorf("normalized area = %q, want 'Bole Medhanialem'", created.Order.Area)
		}
		if created.Order.TotalSantim != 48600 {
			t.Errorf("total_santim = %d, want 48600", created.Order.TotalSantim)
		}
		if created.Order.CreatedAt.IsZero() || created.Order.CreatedAt.Format(time.RFC3339) == "" {
			t.Errorf("expected valid RFC 3339 created_at")
		}

		// GET /v1/orders/{id}
		getReq := httptest.NewRequest(http.MethodGet, loc, nil)
		getReq.Header.Set("Authorization", "Bearer "+tok)
		getRec := httptest.NewRecorder()
		handler.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", loc, getRec.Code, http.StatusOK)
		}

		// Illegal transition -> 409 Conflict (as admin)
		adminTok := testAdminToken(t, app)
		badPatch := httptest.NewRequest(http.MethodPatch, loc, strings.NewReader(`{"status":"delivered"}`))
		badPatch.Header.Set("Authorization", "Bearer "+adminTok)
		badRec := httptest.NewRecorder()
		handler.ServeHTTP(badRec, badPatch)
		if badRec.Code != http.StatusConflict {
			t.Fatalf("illegal transition status = %d, want %d; body=%s", badRec.Code, http.StatusConflict, badRec.Body.String())
		}

		// Valid transition -> 200 OK (as admin)
		okPatch := httptest.NewRequest(http.MethodPatch, loc, strings.NewReader(`{"status":"confirmed"}`))
		okPatch.Header.Set("Authorization", "Bearer "+adminTok)
		okRec := httptest.NewRecorder()
		handler.ServeHTTP(okRec, okPatch)
		if okRec.Code != http.StatusOK {
			t.Fatalf("valid transition status = %d, want %d; body=%s", okRec.Code, http.StatusOK, okRec.Body.String())
		}

		// Invalid status value on PATCH -> 422 with fields.status (as admin)
		valPatch := httptest.NewRequest(http.MethodPatch, loc, strings.NewReader(`{"status":"bogus"}`))
		valPatch.Header.Set("Authorization", "Bearer "+adminTok)
		valRec := httptest.NewRecorder()
		handler.ServeHTTP(valRec, valPatch)
		if valRec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid status code = %d, want %d; body=%s", valRec.Code, http.StatusUnprocessableEntity, valRec.Body.String())
		}
		var valBody struct {
			Error  string            `json:"error"`
			Fields map[string]string `json:"fields"`
		}
		if err := json.NewDecoder(valRec.Body).Decode(&valBody); err != nil {
			t.Fatalf("decode 422 failed: %v", err)
		}
		if _, ok := valBody.Fields["status"]; !ok {
			t.Errorf("expected fields.status in 422 response, got %+v", valBody)
		}
	})

	t.Run("POST /v1/orders returns 422 with field-level errors on bad values", func(t *testing.T) {
		tok := testAuthToken(t, app)
		payload := `{"customer":"  ","phone":"123","area":"","items":[{"dish_id":0,"quantity":0}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
		}

		var body struct {
			Error  string            `json:"error"`
			Fields map[string]string `json:"fields"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode 422 json: %v", err)
		}
		for _, expectedKey := range []string{"customer", "phone", "area", "items[0].dish_id", "items[0].quantity"} {
			if _, ok := body.Fields[expectedKey]; !ok {
				t.Errorf("expected field error for %q, got %v", expectedKey, body.Fields)
			}
		}
	})

	t.Run("POST /v1/orders returns 400 on malformed JSON or unknown fields", func(t *testing.T) {
		tok := testAuthToken(t, app)
		for _, badBody := range []string{"", "{bad", `{"customer":"Abebe","unknown":1}`} {
			req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(badBody))
			req.Header.Set("Authorization", "Bearer "+tok)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("body %q: status = %d, want %d", badBody, rec.Code, http.StatusBadRequest)
			}
		}
	})

	t.Run("POST /v1/orders unknown dish returns 404", func(t *testing.T) {
		tok := testAuthToken(t, app)
		payload := `{"customer":"Abebe","phone":"0911223344","area":"Bole","items":[{"dish_id":999,"quantity":1}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusNotFound, rec.Body.String())
		}
	})
}

func TestCatchAllAndMethodNotAllowedEnvelopes(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/v1/no-such-route", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/v1/health", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec2.Code, http.StatusMethodNotAllowed)
	}
}

func TestConcurrentOrdersAndDishes(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	tok := testAuthToken(t, app)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/v1/dishes?sort=-price_santim&page=1&page_size=5", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("GET /v1/dishes status = %d", rec.Code)
			}
		}()
		go func() {
			defer wg.Done()
			payload := `{"customer":"Tester","phone":"0911223344","area":"Bole","items":[{"dish_id":2,"quantity":1}]}`
			req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
			req.Header.Set("Authorization", "Bearer "+tok)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusCreated {
				t.Errorf("POST /v1/orders status = %d", rec.Code)
			}
		}()
	}
	wg.Wait()
}
