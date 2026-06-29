// Package crypto provides AES-256-GCM encryption for secret_ref at rest.
// Uses only the Go standard library (no third-party dependencies).
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

const encPrefix = "enc:"

var (
	ErrInvalidKey    = errors.New("crypto: key must be 32 bytes for AES-256")
	ErrInvalidFormat = errors.New("crypto: invalid encrypted format")
)

// Encrypt encrypts plaintext using AES-256-GCM with a random 12-byte nonce.
// The return value is base64-encoded "enc:" + nonce + ciphertext.
// key must be exactly 32 bytes.
func Encrypt(key []byte, plaintext string) (string, error) {
	if len(key) != 32 {
		return "", ErrInvalidKey
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("crypto: aes.NewCipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("crypto: cipher.NewGCM: %w", err)
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("crypto: rand.Read: %w", err)
	}

	ciphertext := aead.Seal(nil, nonce, []byte(plaintext), nil)
	combined := append(nonce, ciphertext...)
	return encPrefix + base64.StdEncoding.EncodeToString(combined), nil
}

// Decrypt decrypts a value produced by Encrypt. It strips the "enc:" prefix,
// decodes base64, extracts the nonce (first 12 bytes) and ciphertext,
// and returns the plaintext.
// key must be exactly 32 bytes.
func Decrypt(key []byte, encoded string) (string, error) {
	if len(key) != 32 {
		return "", ErrInvalidKey
	}

	if len(encoded) < len(encPrefix) || encoded[:len(encPrefix)] != encPrefix {
		return "", ErrInvalidFormat
	}

	data, err := base64.StdEncoding.DecodeString(encoded[len(encPrefix):])
	if err != nil {
		return "", fmt.Errorf("crypto: base64 decode: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("crypto: aes.NewCipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("crypto: cipher.NewGCM: %w", err)
	}

	if len(data) < aead.NonceSize() {
		return "", ErrInvalidFormat
	}

	nonce := data[:aead.NonceSize()]
	ciphertext := data[aead.NonceSize():]

	plaintext, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("crypto: decrypt: %w", err)
	}

	return string(plaintext), nil
}
