package storage

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestLocalStoreSaveOpenDeleteAndContainment(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocalStore(dir)
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}

	payload := []byte("hello-dish-bytes")
	if err := store.Save("dish_1_abc.png", bytes.NewReader(payload)); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	rc, err := store.Open("dish_1_abc.png")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("read %q, want %q", got, payload)
	}

	if err := store.Delete("dish_1_abc.png"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := store.Open("dish_1_abc.png"); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound after delete, got %v", err)
	}

	// Path traversal keys must be rejected
	for _, badKey := range []string{"", ".", "..", "../escape.png", `..\escape.png`, "sub/dir.png"} {
		if err := store.Save(badKey, bytes.NewReader(payload)); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Save(%q) = %v, want ErrInvalidKey", badKey, err)
		}
		if _, err := store.Open(badKey); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Open(%q) = %v, want ErrInvalidKey", badKey, err)
		}
	}
}
