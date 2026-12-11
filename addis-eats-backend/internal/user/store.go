package user

import (
	"errors"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"addis-eats-api/internal/validator"
)

var (
	// ErrNotFound is returned when a user ID does not exist.
	ErrNotFound = errors.New("user not found")
	// ErrInvalidCredentials is returned identically for both unknown phone and wrong password.
	ErrInvalidCredentials = errors.New("invalid phone or password")
)

// Store defines user lookup and credential verification operations.
type Store interface {
	Authenticate(phone, password string) (User, error)
	ByID(id string) (User, error)
}

// memoryStore is a thread-safe in-memory user.Store using bcrypt password hashes.
type memoryStore struct {
	mu        sync.RWMutex
	byID      map[string]User
	byPhone   map[string]User
	dummyHash []byte
}

// NewMemoryStore initializes a user store seeded with demo customer and admin accounts.
func NewMemoryStore() Store {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("dummy-timing-parity-password"), bcrypt.DefaultCost)
	custHash, _ := bcrypt.GenerateFromPassword([]byte("addiseats123"), bcrypt.DefaultCost)
	adminHash, _ := bcrypt.GenerateFromPassword([]byte("adminpass123"), bcrypt.DefaultCost)
	cust3Hash, _ := bcrypt.GenerateFromPassword([]byte("customer3pass"), bcrypt.DefaultCost)
	rest4Hash, _ := bcrypt.GenerateFromPassword([]byte("rest4pass"), bcrypt.DefaultCost)

	u1 := User{
		ID:           "usr_1",
		Name:         "Abebe Bikila",
		Phone:        validator.Phone("+251911223344"),
		Role:         "customer",
		PasswordHash: custHash,
	}
	u2 := User{
		ID:           "usr_2",
		Name:         "Admin Kitchen",
		Phone:        validator.Phone("+251922334455"),
		Role:         "admin",
		PasswordHash: adminHash,
	}
	u3 := User{
		ID:           "usr_3",
		Name:         "Tigist Assefa",
		Phone:        validator.Phone("+251933445566"),
		Role:         "customer",
		PasswordHash: cust3Hash,
	}
	u4 := User{
		ID:           "usr_4",
		Name:         "Other Restaurant",
		Phone:        validator.Phone("+251944556677"),
		Role:         "restaurant",
		PasswordHash: rest4Hash,
	}

	return &memoryStore{
		byID: map[string]User{
			u1.ID: u1,
			u2.ID: u2,
			u3.ID: u3,
			u4.ID: u4,
		},
		byPhone: map[string]User{
			string(u1.Phone): u1,
			string(u2.Phone): u2,
			string(u3.Phone): u3,
			string(u4.Phone): u4,
		},
		dummyHash: dummy,
	}
}

// Authenticate verifies phone and password with constant-work bcrypt comparison
// so unknown phone numbers and wrong passwords behave identically.
func (s *memoryStore) Authenticate(rawPhone, password string) (User, error) {
	phone, ok := validator.NormalizePhone(rawPhone)

	s.mu.RLock()
	u, exists := s.byPhone[phone]
	s.mu.RUnlock()

	if !ok || !exists {
		// Always run bcrypt comparison against dummyHash for timing parity.
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return User{}, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword(u.PasswordHash, []byte(password)); err != nil {
		return User{}, ErrInvalidCredentials
	}

	return u, nil
}

// ByID retrieves a user by ID under a read lock.
func (s *memoryStore) ByID(id string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, exists := s.byID[id]
	if !exists {
		return User{}, ErrNotFound
	}
	return u, nil
}
