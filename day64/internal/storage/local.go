package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrInvalidKey is returned when a storage key attempts path traversal or is malformed.
	ErrInvalidKey = errors.New("invalid storage key")
	// ErrNotFound is returned when the requested object key does not exist.
	ErrNotFound = errors.New("object not found")
)

// Store defines an abstract blob storage contract for dish images.
type Store interface {
	Save(key string, r io.Reader) error
	Open(key string) (io.ReadCloser, error)
	Delete(key string) error
}

// LocalStore stores blobs on the local filesystem strictly contained within root.
type LocalStore struct {
	root string
}

// NewLocalStore initializes a LocalStore rooted at dir, creating it if needed.
func NewLocalStore(dir string) (*LocalStore, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, err
	}
	return &LocalStore{root: abs}, nil
}

// Save writes the contents of r to key inside the upload directory.
func (s *LocalStore) Save(key string, r io.Reader) error {
	target, err := s.safePath(key)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(s.root, ".upload-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, r); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Open opens key for reading from the upload directory.
func (s *LocalStore) Open(key string) (io.ReadCloser, error) {
	target, err := s.safePath(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return f, nil
}

// Delete removes key from the upload directory (idempotent if already absent).
func (s *LocalStore) Delete(key string) error {
	target, err := s.safePath(key)
	if err != nil {
		return err
	}
	err = os.Remove(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *LocalStore) safePath(key string) (string, error) {
	if key == "" || key == "." || key == ".." || strings.ContainsAny(key, `/\`) {
		return "", ErrInvalidKey
	}
	cleaned := filepath.Clean(key)
	if filepath.Base(cleaned) != key {
		return "", ErrInvalidKey
	}
	target := filepath.Join(s.root, cleaned)
	rel, err := filepath.Rel(s.root, target)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", ErrInvalidKey
	}
	return target, nil
}
