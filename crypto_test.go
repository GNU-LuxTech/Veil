package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
)

func TestDeriveKeyBytesDeterministicAndSalted(t *testing.T) {
	saltA := bytes.Repeat([]byte{0x01}, saltSize)
	saltB := bytes.Repeat([]byte{0x02}, saltSize)
	pass := []byte("correct horse battery staple")

	k1 := deriveKeyBytes(pass, saltA)
	k2 := deriveKeyBytes(pass, saltA)
	k3 := deriveKeyBytes(pass, saltB)

	if len(k1) != 32 {
		t.Fatalf("derived key len = %d, want 32", len(k1))
	}
	if !bytes.Equal(k1, k2) {
		t.Fatalf("same passphrase+salt must derive identical key")
	}
	if bytes.Equal(k1, k3) {
		t.Fatalf("different salts must derive different keys")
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
