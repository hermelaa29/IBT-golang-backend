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

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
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

	t.Run("GET /menu returns 8 dishes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/menu", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}

		var body struct {
			Dishes []menu.Dish `json:"dishes"`
			Count  int         `json:"count"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if len(body.Dishes) != 8 || body.Count != 8 {
			t.Errorf("got %d dishes (count=%d), want 8", len(body.Dishes), body.Count)
		}
	})

	t.Run("GET /menu/1 returns Shiro Tegabino", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/menu/1", nil)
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

	t.Run("GET /menu/999 returns 404 envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/menu/999", nil)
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

	t.Run("GET /menu/abc returns 400 envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/menu/abc", nil)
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

func TestCreateOrderEndpoint(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("POST /orders creates order with 201, Location, and server-computed santim", func(t *testing.T) {
		payload := `{"customer":"Abebe Bikila","items":[{"dish_id":1,"quantity":2},{"dish_id":5,"quantity":1}]}`
		req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusCreated, rec.Body.String())
		}

		loc := rec.Header().Get("Location")
		if !strings.HasPrefix(loc, "/orders/ord_") {
			t.Errorf("Location header = %q, want prefix '/orders/ord_'", loc)
		}

		var body struct {
			Order order.Order `json:"order"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}

		if body.Order.ID == "" || !strings.HasPrefix(body.Order.ID, "ord_") {
			t.Errorf("order.id = %q, want non-empty 'ord_...' id", body.Order.ID)
		}
		if loc != "/orders/"+body.Order.ID {
			t.Errorf("Location = %q, want '/orders/%s'", loc, body.Order.ID)
		}
		// 2 * 14550 + 1 * 19500 = 48600
		if body.Order.TotalSantim != 48600 {
			t.Errorf("total_santim = %d, want 48600", body.Order.TotalSantim)
		}
		if body.Order.Status != "pending" {
			t.Errorf("status = %q, want 'pending'", body.Order.Status)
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
				req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusBadRequest {
					t.Errorf("status = %d, want %d; body=%s", rec.Code, http.StatusBadRequest, rec.Body.String())
				}

				var env map[string]any
				if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
					t.Fatalf("failed to decode json: %v", err)
				}
				if _, ok := env["error"]; !ok {
					t.Errorf("expected 'error' key in envelope, got %v", env)
				}
			})
		}
	})

	t.Run("POST /orders unknown dish returns 404 envelope", func(t *testing.T) {
		payload := `{"customer":"Abebe","items":[{"dish_id":999,"quantity":1}]}`
		req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusNotFound, rec.Body.String())
		}

		var env map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if _, ok := env["error"]; !ok {
			t.Errorf("expected 'error' key in envelope, got %v", env)
		}
	})
}

func TestMethodNotAllowedEnvelope(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/health", nil)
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
}

func TestConcurrentOrdersAndMenu(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/menu", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("GET /menu status = %d", rec.Code)
			}
		}()
		go func() {
			defer wg.Done()
			payload := `{"customer":"Tester","items":[{"dish_id":2,"quantity":1}]}`
			req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(payload))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusCreated {
				t.Errorf("POST /orders status = %d", rec.Code)
			}
		}()
	}
	wg.Wait()
}
