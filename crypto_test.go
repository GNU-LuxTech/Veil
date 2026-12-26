package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"
)

func TestEncryptDecryptIdentityRoundTrip(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}

	const pass = "correct horse battery staple"
	encrypted, err := encryptIdentity(priv, pass)
	if err != nil {
		t.Fatalf("encryptIdentity failed: %v", err)
	}

	wantLen := saltSize + nonceSize + ed25519.PrivateKeySize + chacha20poly1305.Overhead
	if len(encrypted) != wantLen {
		t.Fatalf("encrypted length = %d, want %d", len(encrypted), wantLen)
	}

	got, err := decryptIdentity(encrypted, pass)
	if err != nil {
		t.Fatalf("decryptIdentity failed: %v", err)
	}
	if !bytes.Equal(got, priv) {
		t.Fatalf("decrypted private key mismatch")
	}
}

func TestDecryptIdentityWrongPassphrase(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}

	encrypted, err := encryptIdentity(priv, "right-pass")
	if err != nil {
		t.Fatalf("encryptIdentity failed: %v", err)
	}

	if _, err := decryptIdentity(encrypted, "wrong-pass"); err == nil {
		t.Fatalf("expected error for wrong passphrase, got nil")
	}
}

func TestDecryptIdentityTamperedCiphertext(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}

	const pass = "tamper-test-pass"
	encrypted, err := encryptIdentity(priv, pass)
	if err != nil {
		t.Fatalf("encryptIdentity failed: %v", err)
	}

	// Flip a byte in salt, nonce, ciphertext, and authentication tag.
	positions := []struct {
		name string
		idx  int
	}{
		{"salt", 0},
		{"nonce", saltSize},
		{"ciphertext", saltSize + nonceSize},
		{"tag", len(encrypted) - 1},
	}

	for _, pos := range positions {
		t.Run(pos.name, func(t *testing.T) {
			corrupted := append([]byte(nil), encrypted...)
			corrupted[pos.idx] ^= 0x01
			if _, err := decryptIdentity(corrupted, pass); err == nil {
				t.Fatalf("expected decryption error after flipping byte in %s", pos.name)
			}
		})
	}
}

func TestGenerateSASSymmetryAndDomainSeparation(t *testing.T) {
	pubA, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey A failed: %v", err)
	}
	pubB, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey B failed: %v", err)
	}

	secret := bytes.Repeat([]byte{0x42}, 32)
	sasAB, fpAB := generateSAS(pubA, pubB, secret)
	sasBA, fpBA := generateSAS(pubB, pubA, secret)

	if sasAB != sasBA {
		t.Fatalf("SAS not symmetric: %q vs %q", sasAB, sasBA)
	}
	if fpAB != fpBA {
		t.Fatalf("fingerprint not symmetric: %q vs %q", fpAB, fpBA)
	}
	if gotTokens := len(strings.Split(sasAB, " - ")); gotTokens != 4 {
		t.Fatalf("expected 4 SAS tokens, got %d (%q)", gotTokens, sasAB)
	}
	if len(fpAB) != 19 { // XXXX-XXXX-XXXX-XXXX (8 bytes = 16 hex chars + 3 dashes)
		t.Fatalf("unexpected fingerprint format %q (len=%d)", fpAB, len(fpAB))
	}

	diffSecret := bytes.Repeat([]byte{0x43}, 32)
	sasDiff, fpDiff := generateSAS(pubA, pubB, diffSecret)
	if sasAB == sasDiff && fpAB == fpDiff {
		t.Fatalf("expected different SAS/fingerprint for different shared secret")
	}
}
