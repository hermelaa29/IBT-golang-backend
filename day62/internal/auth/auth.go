package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	// Pinned JWT verification parameters.
	Algorithm = "HS256"
	Issuer    = "addis-eats-api"
	Audience  = "addis-eats-clients"

	DefaultAccessTTL  = 15 * time.Minute
	DefaultRefreshTTL = 7 * 24 * time.Hour
)

var (
	ErrMissingSecret = errors.New("JWT_SECRET environment variable is required")
	ErrInvalidToken  = errors.New("invalid or expired token")
	ErrTokenReused   = errors.New("refresh token already used")
)

// Claims represents the verified JWT payload.
type Claims struct {
	Subject   string `json:"sub"`
	Role      string `json:"role"`
	Issuer    string `json:"iss"`
	Audience  string `json:"aud"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

// TokenPair represents an access token and rotating refresh token returned on login/refresh.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// Manager issues and verifies HS256 JWTs with pinned algorithm, issuer, audience, and expiry.
type Manager struct {
	secret     []byte
	issuer     string
	audience   string
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

// NewManager creates a JWT Manager, refusing to initialize if secret is empty.
func NewManager(secret string) (*Manager, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, ErrMissingSecret
	}
	return &Manager{
		secret:     []byte(secret),
		issuer:     Issuer,
		audience:   Audience,
		accessTTL:  DefaultAccessTTL,
		refreshTTL: DefaultRefreshTTL,
		now:        func() time.Time { return time.Now().UTC() },
	}, nil
}

// IssueAccessToken signs a new HS256 JWT for userID and role.
func (m *Manager) IssueAccessToken(userID, role string) (string, error) {
	now := m.now()
	header := map[string]string{
		"alg": Algorithm,
		"typ": "JWT",
	}
	claims := Claims{
		Subject:   userID,
		Role:      role,
		Issuer:    m.issuer,
		Audience:  m.audience,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(m.accessTTL).Unix(),
	}

	hdrBytes, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	clmBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." +
		base64.RawURLEncoding.EncodeToString(clmBytes)
	sig := m.sign(signingInput)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifyAccessToken validates signature, pinned algorithm, issuer, audience, and expiry.
func (m *Manager) VerifyAccessToken(token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidToken
	}

	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var hdr struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if hdr.Alg != Algorithm || hdr.Typ != "JWT" {
		return Claims{}, ErrInvalidToken
	}

	signingInput := parts[0] + "." + parts[1]
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	if !hmac.Equal(sigBytes, m.sign(signingInput)) {
		return Claims{}, ErrInvalidToken
	}

	clmBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var claims Claims
	if err := json.Unmarshal(clmBytes, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}

	if claims.Subject == "" || claims.Issuer != m.issuer || claims.Audience != m.audience {
		return Claims{}, ErrInvalidToken
	}
	if m.now().Unix() >= claims.ExpiresAt {
		return Claims{}, ErrInvalidToken
	}

	return claims, nil
}

func (m *Manager) sign(input string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(input))
	return mac.Sum(nil)
}

// RefreshTTL returns the configured refresh token lifetime.
func (m *Manager) RefreshTTL() time.Duration {
	return m.refreshTTL
}

// AccessTTLSeconds returns the access token lifetime in seconds.
func (m *Manager) AccessTTLSeconds() int64 {
	return int64(m.accessTTL.Seconds())
}

// GenerateRefreshToken creates a random opaque refresh token and its SHA-256 hex digest.
func GenerateRefreshToken() (raw string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("failed to generate refresh token: %w", err)
	}
	raw = "rt_" + base64.RawURLEncoding.EncodeToString(b)
	return raw, HashRefreshToken(raw), nil
}

// HashRefreshToken returns the SHA-256 hex digest of a raw refresh token.
func HashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// RefreshRecord stores a hashed single-use refresh token.
type RefreshRecord struct {
	TokenHash string
	UserID    string
	Role      string
	ExpiresAt time.Time
	Used      bool
}

// RefreshStore defines persistence for single-use rotating refresh tokens.
type RefreshStore interface {
	Save(tokenHash, userID, role string, expiresAt time.Time) error
	Consume(rawToken string) (RefreshRecord, error)
}

// memoryRefreshStore is an in-memory RefreshStore protected by sync.RWMutex.
type memoryRefreshStore struct {
	mu      sync.RWMutex
	records map[string]RefreshRecord
	now     func() time.Time
}

// NewMemoryRefreshStore initializes a thread-safe in-memory RefreshStore.
func NewMemoryRefreshStore() RefreshStore {
	return &memoryRefreshStore{
		records: make(map[string]RefreshRecord),
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (s *memoryRefreshStore) Save(tokenHash, userID, role string, expiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.records[tokenHash] = RefreshRecord{
		TokenHash: tokenHash,
		UserID:    userID,
		Role:      role,
		ExpiresAt: expiresAt,
		Used:      false,
	}
	return nil
}

// Consume atomically validates a refresh token and marks it used (single-use).
func (s *memoryRefreshStore) Consume(rawToken string) (RefreshRecord, error) {
	if strings.TrimSpace(rawToken) == "" {
		return RefreshRecord{}, ErrInvalidToken
	}
	hash := HashRefreshToken(rawToken)

	s.mu.Lock()
	defer s.mu.Unlock()

	rec, exists := s.records[hash]
	if !exists {
		return RefreshRecord{}, ErrInvalidToken
	}
	if rec.Used {
		return RefreshRecord{}, ErrTokenReused
	}
	if s.now().After(rec.ExpiresAt) {
		return RefreshRecord{}, ErrInvalidToken
	}

	rec.Used = true
	s.records[hash] = rec
	return rec, nil
}
