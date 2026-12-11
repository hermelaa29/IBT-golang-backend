package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNewManagerRequiresSecret(t *testing.T) {
	if _, err := NewManager(""); !errors.Is(err, ErrMissingSecret) {
		t.Fatalf("err = %v, want ErrMissingSecret", err)
	}
	if _, err := NewManager("   "); !errors.Is(err, ErrMissingSecret) {
		t.Fatalf("err = %v, want ErrMissingSecret", err)
	}
	if _, err := NewManager("super-secret-key-for-tests"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIssueAndVerifyAccessToken(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	mgr, err := NewManager("test-secret-key-32-bytes-minimum")
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.now = func() time.Time { return now }

	token, err := mgr.IssueAccessToken("usr_1", "customer")
	if err != nil {
		t.Fatalf("IssueAccessToken failed: %v", err)
	}

	claims, err := mgr.VerifyAccessToken(token)
	if err != nil {
		t.Fatalf("VerifyAccessToken failed: %v", err)
	}
	if claims.Subject != "usr_1" || claims.Role != "customer" {
		t.Errorf("unexpected claims: %+v", claims)
	}
	if claims.Issuer != Issuer || claims.Audience != Audience {
		t.Errorf("pinned iss/aud mismatch: %+v", claims)
	}

	// Expired token must fail
	mgr.now = func() time.Time { return now.Add(DefaultAccessTTL + time.Second) }
	if _, err := mgr.VerifyAccessToken(token); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken for expired token, got %v", err)
	}
}

func TestVerifyRejectsAlgNoneAndWrongIssuerOrAudience(t *testing.T) {
	mgr, _ := NewManager("test-secret-key")

	// Craft alg=none token
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	clm := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"usr_1","role":"admin","iss":"addis-eats-api","aud":"addis-eats-clients","exp":9999999999}`))
	if _, err := mgr.VerifyAccessToken(hdr + "." + clm + "."); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken for alg=none, got %v", err)
	}

	// Wrong secret
	otherMgr, _ := NewManager("different-secret")
	tok, _ := otherMgr.IssueAccessToken("usr_1", "customer")
	if _, err := mgr.VerifyAccessToken(tok); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken for wrong signature, got %v", err)
	}

	// Wrong issuer
	badIssMgr, _ := NewManager("test-secret-key")
	badIssMgr.issuer = "evil-issuer"
	badIssTok, _ := badIssMgr.IssueAccessToken("usr_1", "customer")
	if _, err := mgr.VerifyAccessToken(badIssTok); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken for wrong issuer, got %v", err)
	}

	// Wrong audience
	badAudMgr, _ := NewManager("test-secret-key")
	badAudMgr.audience = "other-audience"
	badAudTok, _ := badAudMgr.IssueAccessToken("usr_1", "customer")
	if _, err := mgr.VerifyAccessToken(badAudTok); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken for wrong audience, got %v", err)
	}
}

func TestRefreshStoreSingleUseAndHashing(t *testing.T) {
	store := NewMemoryRefreshStore()
	raw, hash, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}
	if raw == hash || strings.Contains(hash, raw) {
		t.Fatal("refresh token hash must not equal raw token")
	}

	if err := store.Save(hash, "usr_1", "customer", time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	rec, err := store.Consume(raw)
	if err != nil {
		t.Fatalf("first Consume failed: %v", err)
	}
	if rec.UserID != "usr_1" || rec.Role != "customer" {
		t.Errorf("unexpected record: %+v", rec)
	}

	// Second consume of same token must fail (single-use rotation)
	if _, err := store.Consume(raw); !errors.Is(err, ErrTokenReused) {
		t.Errorf("second Consume err = %v, want ErrTokenReused", err)
	}

	// Ensure raw token marshaled JSON never accidentally embeds hash
	b, _ := json.Marshal(rec)
	if strings.Contains(string(b), raw) {
		t.Errorf("record must never store raw token")
	}
}
