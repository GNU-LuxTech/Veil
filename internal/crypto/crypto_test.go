// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package crypto

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
)

func TestDeriveKeyBytesDeterministicAndSalted(t *testing.T) {
	saltA := bytes.Repeat([]byte{0x01}, SaltSize)
	saltB := bytes.Repeat([]byte{0x02}, SaltSize)
	pass := []byte("correct horse battery staple")

	k1 := DeriveKeyBytes(pass, saltA)
	k2 := DeriveKeyBytes(pass, saltA)
	k3 := DeriveKeyBytes(pass, saltB)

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
	sasAB, fpAB := GenerateSAS(pubA, pubB, secret)
	sasBA, fpBA := GenerateSAS(pubB, pubA, secret)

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
	sasDiff, fpDiff := GenerateSAS(pubA, pubB, diffSecret)
	if sasAB == sasDiff && fpAB == fpDiff {
		t.Fatalf("expected different SAS/fingerprint for different shared secret")
	}
}

func TestDirectionalHKDFRejectsReflection(t *testing.T) {
	cEdPub, _, _ := ed25519.GenerateKey(rand.Reader)
	sEdPub, _, _ := ed25519.GenerateKey(rand.Reader)
	cX := bytes.Repeat([]byte{0x11}, 32)
	sX := bytes.Repeat([]byte{0x22}, 32)
	secret := bytes.Repeat([]byte{0xAA}, 32)

	cSend, cRecv, err := DeriveSessionKeys(secret, cX, sX, cEdPub, sEdPub, false)
	if err != nil {
		t.Fatalf("client DeriveSessionKeys failed: %v", err)
	}
	sSend, sRecv, err := DeriveSessionKeys(secret, sX, cX, sEdPub, cEdPub, true)
	if err != nil {
		t.Fatalf("server DeriveSessionKeys failed: %v", err)
	}

	nonce := bytes.Repeat([]byte{0x05}, cSend.NonceSize())
	ct := cSend.Seal(nil, nonce, []byte("client->server"), nil)

	// Server receives cleanly.
	if pt, err := sRecv.Open(nil, nonce, ct, nil); err != nil || string(pt) != "client->server" {
		t.Fatalf("server failed to open client frame: %v", err)
	}
	// Reflecting the client's own frame back into cRecv MUST fail.
	if _, err := cRecv.Open(nil, nonce, ct, nil); err == nil {
		t.Fatalf("reflection attack succeeded: cRecv opened frame sealed by cSend")
	}
	// Server->Client frame must not open under sRecv.
	sCT := sSend.Seal(nil, nonce, []byte("server->client"), nil)
	if _, err := sRecv.Open(nil, nonce, sCT, nil); err == nil {
		t.Fatalf("reflection attack succeeded: sRecv opened frame sealed by sSend")
	}
	if pt, err := cRecv.Open(nil, nonce, sCT, nil); err != nil || string(pt) != "server->client" {
		t.Fatalf("client failed to open server frame: %v", err)
	}
}

func TestIdentityFingerprintDeterministicAndDistinct(t *testing.T) {
	pubA, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey A failed: %v", err)
	}
	pubB, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey B failed: %v", err)
	}

	nato1, fp1 := IdentityFingerprint(pubA)
	nato2, fp2 := IdentityFingerprint(pubA)
	if nato1 != nato2 || fp1 != fp2 {
		t.Fatalf("IdentityFingerprint not deterministic: (%q,%q) vs (%q,%q)", nato1, fp1, nato2, fp2)
	}
	if len(strings.Split(nato1, " - ")) != 4 {
		t.Fatalf("expected 4 NATO tokens, got %q", nato1)
	}
	if len(fp1) != 19 {
		t.Fatalf("unexpected fingerprint format %q (len=%d)", fp1, len(fp1))
	}

	natoB, fpB := IdentityFingerprint(pubB)
	if nato1 == natoB && fp1 == fpB {
		t.Fatalf("distinct Ed25519 keys produced identical identity fingerprint")
	}
}
