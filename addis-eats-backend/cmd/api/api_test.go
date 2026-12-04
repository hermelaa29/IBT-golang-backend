package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"addis-eats-api/internal/menu"
)

func newTestApp() *application {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := menu.NewMemoryStore()
	return &application{
		logger: logger,
		store:  store,
	}
}

func TestHealthEndpoint(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to parse json response: %v", err)
	}

	if body["status"] != "available" {
		t.Errorf("expected status 'available', got %v", body["status"])
	}
}

func TestMenuListEndpoint(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/menu", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body struct {
		Dishes []menu.Dish `json:"dishes"`
		Count  int         `json:"count"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to parse json response: %v", err)
	}

	if len(body.Dishes) != 8 {
		t.Errorf("expected 8 dishes, got %d", len(body.Dishes))
	}
	if body.Count != 8 {
		t.Errorf("expected count 8, got %d", body.Count)
	}
}

func TestMenuItemEndpoint(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("Valid Dish ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/menu/1", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
		}

		var body struct {
			Dish menu.Dish `json:"dish"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		if body.Dish.Name != "Shiro Tegabino" {
			t.Errorf("expected 'Shiro Tegabino', got %q", body.Dish.Name)
		}
	})

	t.Run("Non-existent Dish ID 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/menu/999", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}

		var body map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}

		if body["error"] != "dish not found" {
			t.Errorf("expected error 'dish not found', got %v", body["error"])
		}
	})

	t.Run("Malformed Dish ID 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/menu/abc", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}

		var body map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}

		if _, ok := body["error"]; !ok {
			t.Errorf("expected top-level 'error' key in response, got %v", body)
		}
	})

	t.Run("Method Not Allowed 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/health", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})
}

func TestInternalPackageImportsEnsuresNoNetHttp(t *testing.T) {
	internalDir := filepath.Join("..", "..", "internal")
	err := filepath.Walk(internalDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(path, ".go") {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(content), `"net/http"`) {
				t.Errorf("file %s must NOT import net/http", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("failed walking internal/ directory: %v", err)
	}
}

func TestConcurrentStoreReads(t *testing.T) {
	store := menu.NewMemoryStore()
	var wg sync.WaitGroup

	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = store.All()
		}()
		go func(id int) {
			defer wg.Done()
			_, _ = store.ByID((id % 8) + 1)
		}(i)
	}

	wg.Wait()
}
