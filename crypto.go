package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	saltSize  = 16
	nonceSize = 24
)

// deriveKey derives a 32-byte key from the passphrase using Argon2id.
func deriveKey(passphrase string, salt []byte) []byte {
	// Argon2id parameters: Time=3, Memory=64MB, Threads=4, KeyLen=32
	return argon2.IDKey([]byte(passphrase), salt, 3, 64*1024, 4, 32)
}

// encryptIdentity encrypts the 64-byte private key using the passphrase.
// Output format: [16-byte salt] | [24-byte nonce] | [encrypted payload + 16-byte tag]
func encryptIdentity(privKey ed25519.PrivateKey, passphrase string) ([]byte, error) {
	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("failed to generate salt: %w", err)
	}

	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}

	key := deriveKey(passphrase, salt)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}

	ciphertext := aead.Seal(nil, nonce, privKey, nil)

	payload := make([]byte, len(salt)+len(nonce)+len(ciphertext))
	copy(payload[0:saltSize], salt)
	copy(payload[saltSize:saltSize+nonceSize], nonce)
	copy(payload[saltSize+nonceSize:], ciphertext)

	return payload, nil
}

// decryptIdentity decrypts the encrypted payload using the passphrase.
func decryptIdentity(payload []byte, passphrase string) (ed25519.PrivateKey, error) {
	minSize := saltSize + nonceSize + ed25519.PrivateKeySize + chacha20poly1305.Overhead
	if len(payload) < minSize {
		return nil, errors.New("invalid or corrupted identity file size")
	}

	salt := payload[0:saltSize]
	nonce := payload[saltSize : saltSize+nonceSize]
	ciphertext := payload[saltSize+nonceSize:]

	key := deriveKey(passphrase, salt)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}

	privKeyBytes, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, errors.New("incorrect passphrase or corrupted identity key")
	}

	if len(privKeyBytes) != ed25519.PrivateKeySize {
		return nil, errors.New("decrypted key size is invalid")
	}

	return ed25519.PrivateKey(privKeyBytes), nil
}

// natoAlphabet maps 36 indices (0-35) to NATO words and digits 0-9.
var natoAlphabet = []string{
	"ALPHA", "BRAVO", "CHARLIE", "DELTA", "ECHO", "FOXTROT",
	"GOLF", "HOTEL", "INDIA", "JULIETT", "KILO", "LIMA",
	"MIKE", "NOVEMBER", "OSCAR", "PAPA", "QUEBEC", "ROMEO",
	"SIERRA", "TANGO", "UNIFORM", "VICTOR", "WHISKEY", "XRAY",
	"YANKEE", "ZULU", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9",
}

// generateSAS computes a deterministic 4-word NATO Short Authentication String (SAS)
// and an 8-character hex fingerprint from the two Ed25519 public keys and shared secret.
func generateSAS(pubKey1, pubKey2 ed25519.PublicKey, secret []byte) (sasCode string, hexFingerprint string) {
	// Sort public keys deterministically so both sides get identical SAS regardless of who initiated
	k1 := []byte(pubKey1)
	k2 := []byte(pubKey2)
	if string(k1) > string(k2) {
		k1, k2 = k2, k1
	}

	h := sha256.New()
	h.Write([]byte("VEIL-SAS-v1"))
	h.Write(k1)
	h.Write(k2)
	h.Write(secret)
	digest := h.Sum(nil)

	// Pick 4 words using 4 byte offsets modulo 36
	w1 := natoAlphabet[int(digest[0])%len(natoAlphabet)]
	w2 := natoAlphabet[int(digest[1])%len(natoAlphabet)]
	w3 := natoAlphabet[int(digest[2])%len(natoAlphabet)]
	w4 := natoAlphabet[int(digest[3])%len(natoAlphabet)]

	sasCode = fmt.Sprintf("%s - %s - %s - %s", w1, w2, w3, w4)
	hexFingerprint = fmt.Sprintf("%X-%X-%X-%X", digest[4:6], digest[6:8], digest[8:10], digest[10:12])
	return sasCode, hexFingerprint
}
