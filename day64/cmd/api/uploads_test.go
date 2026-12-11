package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
	"addis-eats-api/internal/storage"
	"addis-eats-api/internal/user"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 200, G: 80, B: 40, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	return buf.Bytes()
}

func newMultipartImageReq(t *testing.T, url, fieldName, filename string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatalf("CreateFormFile failed: %v", err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func newUploadTestApp(t *testing.T, logBuf *bytes.Buffer) (*application, string) {
	t.Helper()
	uploadDir := t.TempDir()
	uploads, err := storage.NewLocalStore(uploadDir)
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	dishes := menu.NewMemoryStore()
	tokens, _ := auth.NewManager("test-jwt-secret-key-at-least-32-bytes")
	return &application{
		logger:        slog.New(slog.NewJSONHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})),
		dishes:        dishes,
		orders:        order.NewMemoryStore(dishes),
		users:         user.NewMemoryStore(),
		uploads:       uploads,
		tokens:        tokens,
		refreshTokens: auth.NewMemoryRefreshStore(),
		corsOrigins:   []string{"http://localhost:3000"},
	}, uploadDir
}

func TestDishImageUploadChecklist8Rows(t *testing.T) {
	var logBuf bytes.Buffer
	app, uploadDir := newUploadTestApp(t, &logBuf)
	handler := app.routes()

	ownerTok, _ := app.tokens.IssueAccessToken("usr_2", "admin")
	otherRestTok, _ := app.tokens.IssueAccessToken("usr_4", "restaurant")
	custTok, _ := app.tokens.IssueAccessToken("usr_1", "customer")
	validPNG := makeTestPNG(t, 120, 120)

	t.Run("1_unauthenticated_upload_returns_401", func(t *testing.T) {
		req := newMultipartImageReq(t, "/v1/dishes/1/image", "image", "dish.png", validPNG)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("2_customer_role_upload_returns_403", func(t *testing.T) {
		req := newMultipartImageReq(t, "/v1/dishes/1/image", "image", "dish.png", validPNG)
		req.Header.Set("Authorization", "Bearer "+custTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("3_non_owning_restaurant_returns_404", func(t *testing.T) {
		req := newMultipartImageReq(t, "/v1/dishes/1/image", "image", "dish.png", validPNG)
		req.Header.Set("Authorization", "Bearer "+otherRestTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("4_fake_extension_text_file_returns_422", func(t *testing.T) {
		req := newMultipartImageReq(t, "/v1/dishes/1/image", "image", "evil.jpg", []byte("not-a-real-image-plain-text"))
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("status = %d, want 422", rec.Code)
		}
	})

	t.Run("5_too_small_dimensions_returns_422", func(t *testing.T) {
		tinyPNG := makeTestPNG(t, 20, 20)
		req := newMultipartImageReq(t, "/v1/dishes/1/image", "image", "tiny.png", tinyPNG)
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("status = %d, want 422", rec.Code)
		}
	})

	var firstKey string
	t.Run("6_valid_upload_serves_back_and_hides_client_filename", func(t *testing.T) {
		clientSecretName := "../../secret-client-name.png"
		req := newMultipartImageReq(t, "/v1/dishes/1/image", "image", clientSecretName, validPNG)
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("upload status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}

		var body struct {
			Dish menu.Dish `json:"dish"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if body.Dish.ImageURL != "/v1/dishes/1/image" {
			t.Errorf("image_url = %q, want '/v1/dishes/1/image'", body.Dish.ImageURL)
		}

		d, _ := app.dishes.ByID(1)
		firstKey = d.ImageKey
		if !strings.HasPrefix(firstKey, "dish_1_") || !strings.HasSuffix(firstKey, ".png") {
			t.Errorf("unexpected generated key: %q", firstKey)
		}
		if strings.Contains(logBuf.String(), "secret-client-name") {
			t.Errorf("client filename leaked into logs: %s", logBuf.String())
		}

		// Serve back safely by dish ID
		getReq := httptest.NewRequest(http.MethodGet, "/v1/dishes/1/image", nil)
		getRec := httptest.NewRecorder()
		handler.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET image status = %d, want 200", getRec.Code)
		}
		if ct := getRec.Header().Get("Content-Type"); ct != "image/png" {
			t.Errorf("Content-Type = %q, want 'image/png'", ct)
		}
		if nosniff := getRec.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want 'nosniff'", nosniff)
		}
		gotBytes, _ := io.ReadAll(getRec.Body)
		if !bytes.Equal(gotBytes, validPNG) {
			t.Errorf("served image bytes did not match uploaded PNG")
		}
	})

	t.Run("7_reupload_deletes_old_key_after_record_update", func(t *testing.T) {
		newPNG := makeTestPNG(t, 150, 150)
		req := newMultipartImageReq(t, "/v1/dishes/1/image", "image", "replacement.png", newPNG)
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("reupload status = %d, want 200", rec.Code)
		}

		if _, err := os.Stat(filepath.Join(uploadDir, firstKey)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected old key %q to be deleted, stat err = %v", firstKey, err)
		}
	})

	t.Run("8_get_image_for_dish_without_image_returns_404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes/2/image", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})
}
