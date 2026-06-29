package tokenbroker

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNewBroker_SecretTooShort(t *testing.T) {
	_, err := NewBroker("short", 15*time.Minute, nil)
	if err != ErrSecretTooShort {
		t.Fatalf("expected ErrSecretTooShort, got %v", err)
	}
}

func TestNewBroker_ValidSecret(t *testing.T) {
	b, err := NewBroker("this-is-a-secret-at-least-32-chars!!", 15*time.Minute, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b == nil {
		t.Fatal("expected non-nil broker")
	}
}

func TestSignAndVerify(t *testing.T) {
	secret := "this-is-a-secret-at-least-32-chars!!"
	ttl := 15 * time.Minute
	b, err := NewBroker(secret, ttl, nil)
	if err != nil {
		t.Fatalf("NewBroker: %v", err)
	}

	ctx := context.Background()
	serviceID := "drift"
	scope := "drift:execute"

	token, expiresAt, err := b.Sign(ctx, serviceID, scope)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}
	if time.Now().UTC().After(expiresAt) {
		t.Fatal("expiresAt should be in the future")
	}

	claims, err := b.Verify(ctx, token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.ServiceID != serviceID {
		t.Errorf("expected sub=%q, got %q", serviceID, claims.ServiceID)
	}
	if claims.Scope != scope {
		t.Errorf("expected scope=%q, got %q", scope, claims.Scope)
	}
	if claims.JTI == "" {
		t.Error("expected non-empty jti")
	}
	if claims.IssuedAt.IsZero() {
		t.Error("expected non-zero iat")
	}
	if !claims.ExpiresAt.After(claims.IssuedAt) {
		t.Error("exp should be after iat")
	}
}

func TestVerify_InvalidFormat(t *testing.T) {
	b, _ := NewBroker("this-is-a-secret-at-least-32-chars!!", 15*time.Minute, nil)
	ctx := context.Background()

	_, err := b.Verify(ctx, "not-a-jwt")
	if err != ErrInvalidFormat {
		t.Fatalf("expected ErrInvalidFormat, got %v", err)
	}
}

func TestVerify_InvalidSignature(t *testing.T) {
	secret := "this-is-a-secret-at-least-32-chars!!"
	b, _ := NewBroker(secret, 15*time.Minute, nil)
	ctx := context.Background()

	token, _, err := b.Sign(ctx, "drift", "drift:execute")
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}

	// Tamper with the payload by appending garbage
	parts := strings.Split(token, ".")
	parts[1] = parts[1] + "tampered"
	tampered := strings.Join(parts, ".")

	_, err = b.Verify(ctx, tampered)
	if err != ErrInvalidSignature {
		t.Fatalf("expected ErrInvalidSignature after tampering, got %v", err)
	}
}

func TestVerify_WrongSecret(t *testing.T) {
	b1, _ := NewBroker("this-is-a-secret-at-least-32-chars!!", 15*time.Minute, nil)
	b2, _ := NewBroker("this-is-a-different-secret-also-32", 15*time.Minute, nil)
	ctx := context.Background()

	token, _, err := b1.Sign(ctx, "drift", "drift:execute")
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}

	_, err = b2.Verify(ctx, token)
	if err != ErrInvalidSignature {
		t.Fatalf("expected ErrInvalidSignature with wrong secret, got %v", err)
	}
}

func TestVerify_Expired(t *testing.T) {
	b, _ := NewBroker("this-is-a-secret-at-least-32-chars!!", 1*time.Millisecond, nil)
	ctx := context.Background()

	token, _, err := b.Sign(ctx, "drift", "drift:execute")
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}

	time.Sleep(5 * time.Millisecond)

	_, err = b.Verify(ctx, token)
	if err != ErrTokenExpired {
		t.Fatalf("expected ErrTokenExpired, got %v", err)
	}
}

func TestJTI_Random(t *testing.T) {
	b, _ := NewBroker("this-is-a-secret-at-least-32-chars!!", 15*time.Minute, nil)
	ctx := context.Background()

	t1, _, _ := b.Sign(ctx, "a", "x")
	t2, _, _ := b.Sign(ctx, "a", "x")

	c1, _ := b.Verify(ctx, t1)
	c2, _ := b.Verify(ctx, t2)

	if c1.JTI == c2.JTI {
		t.Error("expected unique jti for each token")
	}
}
