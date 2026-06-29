// Package tokenbroker provides a stateless, stdlib-only token broker that
// signs and verifies HMAC-SHA256 JWT tokens for service-to-service identity.
//
// No third-party JWT libraries. No database writes.
package tokenbroker

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// ── sentinel errors ───────────────────────────────────────────────

var (
	ErrSecretTooShort   = errors.New("tokenbroker: secret must be at least 32 characters")
	ErrInvalidFormat    = errors.New("tokenbroker: token is not a valid JWT (expected header.payload.signature)")
	ErrInvalidSignature = errors.New("tokenbroker: HMAC signature verification failed")
	ErrTokenExpired     = errors.New("tokenbroker: token has expired")
	ErrInvalidJSON      = errors.New("tokenbroker: failed to parse token payload")
)

// ── types ─────────────────────────────────────────────────────────

// Broker signs and verifies HMAC-SHA256 JWT tokens.
// A nil *Broker means token brokerage is not configured — consuming code
// must handle this gracefully.
type Broker struct {
	secret []byte
	ttl    time.Duration
	logger *slog.Logger
}

// Claims represents the verified content of a token.
type Claims struct {
	ServiceID string    `json:"sub"`  // sub claim
	Scope     string    `json:"scope"` // scope claim
	ExpiresAt time.Time `json:"exp"`  // exp claim
	IssuedAt  time.Time `json:"iat"`  // iat claim
	JTI       string    `json:"jti"`  // jti claim (random unique ID)
}

// ── header ────────────────────────────────────────────────────────

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// ── constructor ───────────────────────────────────────────────────

// NewBroker creates a new Broker. secret must be at least 32 characters.
// Returns ErrSecretTooShort if the secret is too short.
func NewBroker(secret string, ttl time.Duration, logger *slog.Logger) (*Broker, error) {
	if len(secret) < 32 {
		return nil, ErrSecretTooShort
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Broker{
		secret: []byte(secret),
		ttl:    ttl,
		logger: logger,
	}, nil
}

// ── Sign ──────────────────────────────────────────────────────────

// Sign creates a signed JWT token for the given serviceID and scope.
// The returned token is in standard JWT format: base64url(header).base64url(payload).base64url(signature)
func (b *Broker) Sign(ctx context.Context, serviceID, scope string) (token string, expiresAt time.Time, err error) {
	now := time.Now().UTC()
	exp := now.Add(b.ttl)
	jti, err := randomHex(16)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("tokenbroker: generate jti: %w", err)
	}

	claims := Claims{
		ServiceID: serviceID,
		Scope:     scope,
		ExpiresAt: exp,
		IssuedAt:  now,
		JTI:       jti,
	}

	header := jwtHeader{Alg: "HS256", Typ: "JWT"}

	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("tokenbroker: marshal header: %w", err)
	}
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("tokenbroker: marshal claims: %w", err)
	}

	headerB64 := base64urlEncode(headerJSON)
	payloadB64 := base64urlEncode(payloadJSON)

	signingInput := headerB64 + "." + payloadB64
	signature := b.sign([]byte(signingInput))
	signatureB64 := base64urlEncode(signature)

	token = signingInput + "." + signatureB64
	return token, exp, nil
}

// ── Verify ────────────────────────────────────────────────────────

// Verify parses and verifies a JWT token, returning the claims if valid.
// Returns ErrInvalidFormat, ErrInvalidSignature, ErrTokenExpired, or ErrInvalidJSON.
func (b *Broker) Verify(ctx context.Context, token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidFormat
	}

	headerB64 := parts[0]
	payloadB64 := parts[1]
	signatureB64 := parts[2]

	signingInput := headerB64 + "." + payloadB64
	expectedSig := b.sign([]byte(signingInput))
	expectedSigB64 := base64urlEncode(expectedSig)

	if !hmac.Equal([]byte(signatureB64), []byte(expectedSigB64)) {
		return Claims{}, ErrInvalidSignature
	}

	payloadJSON, err := base64urlDecode(payloadB64)
	if err != nil {
		return Claims{}, ErrInvalidJSON
	}

	var claims Claims
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return Claims{}, ErrInvalidJSON
	}

	if time.Now().UTC().After(claims.ExpiresAt) {
		return Claims{}, ErrTokenExpired
	}

	return claims, nil
}

// ── internal helpers ──────────────────────────────────────────────

func (b *Broker) sign(data []byte) []byte {
	mac := hmac.New(sha256.New, b.secret)
	mac.Write(data)
	return mac.Sum(nil)
}

func base64urlEncode(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

func base64urlDecode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}

func randomHex(n int) (string, error) {
	bytes := make([]byte, n)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
