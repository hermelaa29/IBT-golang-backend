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

	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if body["status"] != "available" {
		t.Errorf("status = %v, want 'available'", body["status"])
	}
}

func TestMenuEndpoints(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("GET /v1/dishes returns 8 dishes with meta block", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}

		var body struct {
			Dishes []menu.Dish `json:"dishes"`
			Meta   struct {
				Count int    `json:"count"`
				Sort  string `json:"sort"`
			} `json:"meta"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if len(body.Dishes) != 8 || body.Meta.Count != 8 {
			t.Errorf("got %d dishes (meta.count=%d), want 8", len(body.Dishes), body.Meta.Count)
		}
		if body.Meta.Sort != "id" {
			t.Errorf("meta.sort = %q, want 'id'", body.Meta.Sort)
		}
	})

	t.Run("GET /v1/dishes filters and sorts by query string", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes?category=vegetarian&fasting=true&sort=-price_santim", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
		}

		var body struct {
			Dishes []menu.Dish `json:"dishes"`
			Meta   struct {
				Count int    `json:"count"`
				Sort  string `json:"sort"`
			} `json:"meta"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if body.Meta.Count != 3 || len(body.Dishes) != 3 {
			t.Fatalf("got %d dishes, want 3 vegetarian fasting dishes", len(body.Dishes))
		}
		if body.Meta.Sort != "-price_santim" {
			t.Errorf("meta.sort = %q, want '-price_santim'", body.Meta.Sort)
		}
		for i := 1; i < len(body.Dishes); i++ {
			if body.Dishes[i-1].PriceSantim < body.Dishes[i].PriceSantim {
				t.Errorf("dishes not sorted descending by price_santim: %v", body.Dishes)
			}
		}
	})

	t.Run("GET /v1/dishes rejects invalid bool and invalid sort", func(t *testing.T) {
		for _, target := range []string{"/v1/dishes?fasting=maybe", "/v1/dishes?available=nope", "/v1/dishes?sort=unknown"} {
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

	t.Run("GET /v1/dishes/1 returns Shiro Tegabino", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes/1", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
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

		var body map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if body["error"] != "dish not found" {
			t.Errorf("error = %v, want 'dish not found'", body["error"])
		}
	})

	t.Run("GET /v1/dishes/abc returns 400 envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes/abc", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}

		var body map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if _, ok := body["error"]; !ok {
			t.Errorf("expected 'error' key in envelope, got %v", body)
		}
	})
}

func TestOrderEndpoints(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("POST /v1/orders then GET /v1/orders/{id}", func(t *testing.T) {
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

		var raw struct {
			Order struct {
				ID          string `json:"id"`
				Status      string `json:"status"`
				TotalSantim int    `json:"total_santim"`
				CreatedAt   string `json:"created_at"`
			} `json:"order"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&raw); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if raw.Order.TotalSantim != 48600 {
			t.Errorf("total_santim = %d, want 48600", raw.Order.TotalSantim)
		}
		if raw.Order.Status != "pending" {
			t.Errorf("status = %q, want 'pending'", raw.Order.Status)
		}
		if _, err := time.Parse(time.RFC3339, raw.Order.CreatedAt); err != nil {
			t.Errorf("created_at %q is not valid RFC 3339: %v", raw.Order.CreatedAt, err)
		}

		getReq := httptest.NewRequest(http.MethodGet, loc, nil)
		getRec := httptest.NewRecorder()
		handler.ServeHTTP(getRec, getReq)

		if getRec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d; body=%s", loc, getRec.Code, http.StatusOK, getRec.Body.String())
		}

		var fetched struct {
			Order order.Order `json:"order"`
		}
		if err := json.NewDecoder(getRec.Body).Decode(&fetched); err != nil {
			t.Fatalf("failed to decode GET order json: %v", err)
		}
		if fetched.Order.ID != raw.Order.ID {
			t.Errorf("fetched id = %q, want %q", fetched.Order.ID, raw.Order.ID)
		}
	})

	t.Run("GET /v1/orders/ord_missing returns 404 envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/orders/ord_missing", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
		var env map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if env["error"] != "order not found" {
			t.Errorf("error = %v, want 'order not found'", env["error"])
		}
	})

	t.Run("POST /orders invalid payload returns 400 envelope", func(t *testing.T) {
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
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusBadRequest {
					t.Errorf("status = %d, want %d; body=%s", rec.Code, http.StatusBadRequest, rec.Body.String())
				}
			})
		}
	})

	t.Run("POST /v1/orders unknown dish returns 404 envelope", func(t *testing.T) {
		payload := `{"customer":"Abebe","items":[{"dish_id":999,"quantity":1}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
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

	t.Run("Unrouted path returns 404 JSON envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/no-such-route", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, want 'application/json'", ct)
		}
		var env map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if _, ok := env["error"]; !ok {
			t.Errorf("expected 'error' key in envelope, got %v", env)
		}
	})

	t.Run("Method not allowed returns 405 JSON envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/health", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
		var env map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if env["error"] != "method not allowed" {
			t.Errorf("error = %v, want 'method not allowed'", env["error"])
		}
	})
}

func TestConcurrentOrdersAndMenu(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/v1/dishes?sort=-price_santim", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("GET /menu status = %d", rec.Code)
			}
		}()
		go func() {
			defer wg.Done()
			payload := `{"customer":"Tester","items":[{"dish_id":2,"quantity":1}]}`
			req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusCreated {
				t.Errorf("POST /orders status = %d", rec.Code)
			}
		}()
	}
	wg.Wait()
}
