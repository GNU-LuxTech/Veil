package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	saltSize  = 16
	nonceSize = 24
)

// deriveKeyBytes derives a 32-byte KEK from passphrase bytes using Argon2id.
func deriveKeyBytes(passphrase, salt []byte) []byte {
	// Argon2id parameters: Time=3, Memory=64MB, Threads=4, KeyLen=32
	return argon2.IDKey(passphrase, salt, 3, 64*1024, 4, 32)
}

// natoAlphabet maps 36 indices (0-35) to NATO words and digits 0-9.
var natoAlphabet = []string{
	"ALPHA", "BRAVO", "CHARLIE", "DELTA", "ECHO", "FOXTROT",
	"GOLF", "HOTEL", "INDIA", "JULIETT", "KILO", "LIMA",
	"MIKE", "NOVEMBER", "OSCAR", "PAPA", "QUEBEC", "ROMEO",
	"SIERRA", "TANGO", "UNIFORM", "VICTOR", "WHISKEY", "XRAY",
	"YANKEE", "ZULU", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9",
}

// generateSAS computes a deterministic 4-token NATO Short Authentication String (SAS)
// and an 8-byte (16 hex char) formatted fingerprint from the two Ed25519 public keys and shared secret.
func generateSAS(pubKey1, pubKey2 ed25519.PublicKey, secret []byte) (sasCode string, hexFingerprint string) {
	// Sort public keys deterministically so both sides get identical SAS regardless of who initiated.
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

	// Pick 4 tokens using 4 byte offsets modulo 36.
	w1 := natoAlphabet[int(digest[0])%len(natoAlphabet)]
	w2 := natoAlphabet[int(digest[1])%len(natoAlphabet)]
	w3 := natoAlphabet[int(digest[2])%len(natoAlphabet)]
	w4 := natoAlphabet[int(digest[3])%len(natoAlphabet)]

	sasCode = fmt.Sprintf("%s - %s - %s - %s", w1, w2, w3, w4)
	hexFingerprint = fmt.Sprintf("%X-%X-%X-%X", digest[4:6], digest[6:8], digest[8:10], digest[10:12])
	return sasCode, hexFingerprint
}
