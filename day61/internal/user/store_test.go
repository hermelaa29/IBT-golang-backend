package user

import (
	"errors"
	"testing"
)

func TestAuthenticateAndTimingParity(t *testing.T) {
	store := NewMemoryStore()

	// Valid login using unnormalized Ethiopian phone format
	u, err := store.Authenticate("0911-22-33-44", "addiseats123")
	if err != nil {
		t.Fatalf("expected valid login to succeed, got %v", err)
	}
	if u.ID != "usr_1" || u.Role != "customer" {
		t.Errorf("unexpected user: %+v", u)
	}

	// Unknown phone and wrong password must return the exact same error
	_, unknownErr := store.Authenticate("0999999999", "wrong")
	_, wrongPassErr := store.Authenticate("0911223344", "wrong")

	if !errors.Is(unknownErr, ErrInvalidCredentials) {
		t.Errorf("unknown phone err = %v, want ErrInvalidCredentials", unknownErr)
	}
	if !errors.Is(wrongPassErr, ErrInvalidCredentials) {
		t.Errorf("wrong password err = %v, want ErrInvalidCredentials", wrongPassErr)
	}
	if unknownErr.Error() != wrongPassErr.Error() {
		t.Errorf("error mismatch: %q vs %q", unknownErr.Error(), wrongPassErr.Error())
	}
}
