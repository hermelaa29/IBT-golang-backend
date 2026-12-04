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

	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
)

func newTestApp() *application {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	dishes := menu.NewMemoryStore()
	orders := order.NewMemoryStore(dishes)
	return &application{
		logger: logger,
		dishes: dishes,
		orders: orders,
	}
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

	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if body["status"] != "available" {
		t.Errorf("status = %v, want 'available'", body["status"])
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
		if body.Meta.Page != 1 || body.Meta.PageSize != 20 || body.Meta.TotalPages != 1 || body.Meta.Sort != "id" {
			t.Errorf("unexpected meta: %+v", body.Meta)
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
		if body.Meta.Total != 3 || body.Meta.Count != 1 || body.Meta.Page != 2 || body.Meta.PageSize != 2 || body.Meta.TotalPages != 2 {
			t.Errorf("unexpected pagination meta: %+v", body.Meta)
		}
		if len(body.Dishes) != 1 || body.Dishes[0].Name != "Misir Wat" {
			t.Errorf("expected Misir Wat on page 2, got %+v", body.Dishes)
		}
	})

	t.Run("GET /v1/dishes rejects unwhitelisted params, invalid bool, invalid sort, and out-of-bounds pagination", func(t *testing.T) {
		badTargets := []string{
			"/v1/dishes?fasting=maybe",
			"/v1/dishes?available=nope",
			"/v1/dishes?sort=unknown",
			"/v1/dishes?page=0",
			"/v1/dishes?page_size=101",
			"/v1/dishes?pageSize=10",
			"/v1/dishes?foo=bar",
		}
		for _, target := range badTargets {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s: status = %d, want %d", target, rec.Code, http.StatusBadRequest)
			}
			var env map[string]any
			if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
				t.Fatalf("%s: failed to decode json: %v", target, err)
			}
			if _, ok := env["error"]; !ok {
				t.Errorf("%s: expected 'error' envelope, got %v", target, env)
			}
		}
	})

	t.Run("GET /v1/dishes/1 returns Shiro Tegabino with Cache-Control", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes/1", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=60" {
			t.Errorf("Cache-Control = %q, want 'public, max-age=60'", cc)
		}

		var body struct {
			Dish menu.Dish `json:"dish"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if body.Dish.Name != "Shiro Tegabino" {
			t.Errorf("dish.name = %q, want 'Shiro Tegabino'", body.Dish.Name)
		}
	})

	t.Run("GET /v1/dishes/999 returns 404 envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes/999", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("GET /v1/dishes/abc returns 400 envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes/abc", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})
}

func TestOrderEndpoints(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("POST, GET, and PATCH /v1/orders/{id} including 409 on illegal transition", func(t *testing.T) {
		payload := `{"customer":"Abebe Bikila","items":[{"dish_id":1,"quantity":2},{"dish_id":5,"quantity":1}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusCreated, rec.Body.String())
		}

		loc := rec.Header().Get("Location")
		if !strings.HasPrefix(loc, "/v1/orders/ord_") {
			t.Fatalf("Location header = %q, want prefix '/v1/orders/ord_'", loc)
		}

		var created struct {
			Order struct {
				ID          string `json:"id"`
				Status      string `json:"status"`
				TotalSantim int    `json:"total_santim"`
				CreatedAt   string `json:"created_at"`
			} `json:"order"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if created.Order.TotalSantim != 48600 {
			t.Errorf("total_santim = %d, want 48600", created.Order.TotalSantim)
		}
		if _, err := time.Parse(time.RFC3339, created.Order.CreatedAt); err != nil {
			t.Errorf("created_at %q is not valid RFC 3339: %v", created.Order.CreatedAt, err)
		}

		// GET /v1/orders/{id}
		getReq := httptest.NewRequest(http.MethodGet, loc, nil)
		getRec := httptest.NewRecorder()
		handler.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", loc, getRec.Code, http.StatusOK)
		}
		if cc := getRec.Header().Get("Cache-Control"); cc != "private, no-cache" {
			t.Errorf("Cache-Control = %q, want 'private, no-cache'", cc)
		}

		// Illegal transition: pending -> delivered => 409 Conflict
		badPatch := httptest.NewRequest(http.MethodPatch, loc, strings.NewReader(`{"status":"delivered"}`))
		badRec := httptest.NewRecorder()
		handler.ServeHTTP(badRec, badPatch)
		if badRec.Code != http.StatusConflict {
			t.Fatalf("illegal transition status = %d, want %d; body=%s", badRec.Code, http.StatusConflict, badRec.Body.String())
		}

		// Valid transition: pending -> confirmed => 200 OK
		okPatch := httptest.NewRequest(http.MethodPatch, loc, strings.NewReader(`{"status":"confirmed"}`))
		okRec := httptest.NewRecorder()
		handler.ServeHTTP(okRec, okPatch)
		if okRec.Code != http.StatusOK {
			t.Fatalf("valid transition status = %d, want %d; body=%s", okRec.Code, http.StatusOK, okRec.Body.String())
		}
	})

	t.Run("PATCH /v1/orders/{id} unknown status 400 and missing order 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/v1/orders/ord_missing", strings.NewReader(`{"status":"confirmed"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("missing order status = %d, want %d", rec.Code, http.StatusNotFound)
		}

		req2 := httptest.NewRequest(http.MethodPatch, "/v1/orders/ord_missing", strings.NewReader(`{"status":"bogus"}`))
		rec2 := httptest.NewRecorder()
		handler.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusBadRequest {
			t.Errorf("unknown status = %d, want %d", rec2.Code, http.StatusBadRequest)
		}
	})

	t.Run("POST /v1/orders invalid payload returns 400 envelope", func(t *testing.T) {
		cases := []struct {
			name string
			body string
		}{
			{"empty body", ""},
			{"missing customer", `{"customer":"  ","items":[{"dish_id":1,"quantity":1}]}`},
			{"empty items", `{"customer":"Abebe","items":[]}`},
			{"zero quantity", `{"customer":"Abebe","items":[{"dish_id":1,"quantity":0}]}`},
			{"unknown field", `{"customer":"Abebe","total_santim":1,"items":[{"dish_id":1,"quantity":1}]}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(tc.body))
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
				}
			})
		}
	})

	t.Run("POST /v1/orders unknown dish returns 404 envelope", func(t *testing.T) {
		payload := `{"customer":"Abebe","items":[{"dish_id":999,"quantity":1}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestCatchAllAndMethodNotAllowedEnvelopes(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("Unrouted path returns 404 JSON envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/no-such-route", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, want 'application/json'", ct)
		}
	})

	t.Run("Method not allowed returns 405 JSON envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/health", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})
}

func TestConcurrentOrdersAndDishes(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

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
			payload := `{"customer":"Tester","items":[{"dish_id":2,"quantity":1}]}`
			req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusCreated {
				t.Errorf("POST /v1/orders status = %d", rec.Code)
			}
		}()
	}
	wg.Wait()
}
