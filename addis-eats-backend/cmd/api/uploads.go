package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path/filepath"
	"strconv"

	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/storage"
	"addis-eats-api/internal/validator"
)

const (
	maxDishImageBytes = 5 << 20 // 5 MB
	minImageDim       = 100
	maxImageDim       = 4096
)

// uploadDishImageHandler validates real content type and dimensions, writes the file under a
// generated key, updates the dish record, and deletes any old image key only after commit.
func (app *application) uploadDishImageHandler(w http.ResponseWriter, r *http.Request) {
	claims, ok := app.claimsFromContext(r)
	if !ok {
		app.handleError(w, r, errUnauthorized)
		return
	}
	id, err := app.readID(r)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	dish, err := app.dishes.ByID(id)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if !canUploadDishImage(claims, dish) {
		app.handleError(w, r, menu.ErrNotFound)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxDishImageBytes+4096)
	if err := r.ParseMultipartForm(maxDishImageBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			app.handleError(w, r, errPayloadTooLarge)
			return
		}
		app.handleError(w, r, fmt.Errorf("%w: invalid multipart form", errBadRequest))
		return
	}

	// Never use header.Filename as a path or write it to logs.
	file, _, err := r.FormFile("image")
	if err != nil {
		v := validator.New()
		v.AddError("image", "must be provided in multipart form")
		app.handleError(w, r, v.Err())
		return
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxDishImageBytes+1))
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if len(data) > maxDishImageBytes {
		app.handleError(w, r, errPayloadTooLarge)
		return
	}

	ext, err := validateImageBytes(data)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	newKey, err := generateImageKey(id, ext)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	// Two-system ordering: 1) write file, 2) update record, 3) delete old key.
	if err := app.uploads.Save(newKey, bytes.NewReader(data)); err != nil {
		app.handleError(w, r, err)
		return
	}

	imageURL := "/v1/dishes/" + strconv.Itoa(id) + "/image"
	updated, oldKey, err := app.dishes.SetImage(id, newKey, imageURL)
	if err != nil {
		_ = app.uploads.Delete(newKey)
		app.handleError(w, r, err)
		return
	}
	if oldKey != "" && oldKey != newKey {
		_ = app.uploads.Delete(oldKey)
	}

	app.ok(w, r, envelope{"dish": updated}, nil)
}

// getDishImageHandler serves a dish's uploaded image safely by dish ID.
func (app *application) getDishImageHandler(w http.ResponseWriter, r *http.Request) {
	id, err := app.readID(r)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	dish, err := app.dishes.ByID(id)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if !canViewDish(nil, dish) || dish.ImageKey == "" {
		app.handleError(w, r, storage.ErrNotFound)
		return
	}

	rc, err := app.uploads.Open(dish.ImageKey)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	defer func() { _ = rc.Close() }()

	contentType := "image/png"
	if filepath.Ext(dish.ImageKey) == ".jpg" {
		contentType = "image/jpeg"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

func validateImageBytes(data []byte) (string, error) {
	v := validator.New()
	ct := http.DetectContentType(data)
	var ext string
	switch ct {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	default:
		v.AddError("image", "must be a valid JPEG or PNG image")
		return "", v.Err()
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		v.AddError("image", "must be a valid decodable image")
		return "", v.Err()
	}
	if cfg.Width < minImageDim || cfg.Height < minImageDim || cfg.Width > maxImageDim || cfg.Height > maxImageDim {
		v.AddError("image", "must have dimensions between 100x100 and 4096x4096 pixels")
		return "", v.Err()
	}
	return ext, nil
}

func generateImageKey(dishID int, ext string) (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("dish_%d_%s%s", dishID, hex.EncodeToString(b), ext), nil
}
