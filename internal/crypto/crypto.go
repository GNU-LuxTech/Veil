// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package crypto

import (
	"bytes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"fmt"
	"runtime"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	SaltSize  = 16
	NonceSize = 24

	hkdfSaltSessionV2 = "VEIL-SESSION-SALT-v2"
	hkdfInfoC2SV2     = "VEIL-SESSION-C2S-v2"
	hkdfInfoS2CV2     = "VEIL-SESSION-S2C-v2"
)

// WipeBytes overwrites a mutable byte slice in place and keeps it live so the compiler cannot elide the wipe.
func WipeBytes(b []byte) {
	if len(b) == 0 {
		return
	}
	clear(b)
	runtime.KeepAlive(b)
}

// DeriveKeyBytes derives a 32-byte KEK from passphrase bytes using Argon2id.
func DeriveKeyBytes(passphrase, salt []byte) []byte {
	// Argon2id parameters: Time=3, Memory=64MB, Threads=4, KeyLen=32
	return argon2.IDKey(passphrase, salt, 3, 64*1024, 4, 32)
}

// DeriveSessionKeys derives transcript-bound directional XChaCha20-Poly1305 AEAD ciphers
// for client-to-server (C2S) and server-to-client (S2C) traffic using stdlib HKDF-SHA256.
// Distinct directional keys prevent reflection attacks across a single session.
func DeriveSessionKeys(secret, myX25519Pub, peerX25519Pub []byte, myEdPub, peerEdPub ed25519.PublicKey, isServer bool) (sendAEAD, recvAEAD cipher.AEAD, err error) {
	e1, e2 := myX25519Pub, peerX25519Pub
	if bytes.Compare(e1, e2) > 0 {
		e1, e2 = e2, e1
	}
	id1, id2 := []byte(myEdPub), []byte(peerEdPub)
	if bytes.Compare(id1, id2) > 0 {
		id1, id2 = id2, id1
	}

	th := sha256.New()
	th.Write([]byte(hkdfSaltSessionV2))
	th.Write(e1)
	th.Write(e2)
	th.Write(id1)
	th.Write(id2)
	salt := th.Sum(nil)

	c2sKey, err := hkdf.Key(sha256.New, secret, salt, hkdfInfoC2SV2, 32)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to derive C2S session key: %w", err)
	}
	defer WipeBytes(c2sKey)

	s2cKey, err := hkdf.Key(sha256.New, secret, salt, hkdfInfoS2CV2, 32)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to derive S2C session key: %w", err)
	}
	defer WipeBytes(s2cKey)

	c2sAEAD, err := chacha20poly1305.NewX(c2sKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to initialize C2S cipher: %w", err)
	}
	s2cAEAD, err := chacha20poly1305.NewX(s2cKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to initialize S2C cipher: %w", err)
	}

	if isServer {
		return s2cAEAD, c2sAEAD, nil
	}
	return c2sAEAD, s2cAEAD, nil
}

// natoAlphabet maps 36 indices (0-35) to NATO words and digits 0-9.
var natoAlphabet = []string{
	"ALPHA", "BRAVO", "CHARLIE", "DELTA", "ECHO", "FOXTROT",
	"GOLF", "HOTEL", "INDIA", "JULIETT", "KILO", "LIMA",
	"MIKE", "NOVEMBER", "OSCAR", "PAPA", "QUEBEC", "ROMEO",
	"SIERRA", "TANGO", "UNIFORM", "VICTOR", "WHISKEY", "XRAY",
	"YANKEE", "ZULU", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9",
}

// GenerateSAS computes a deterministic 4-token NATO Short Authentication String (SAS)
// and an 8-byte (16 hex char) formatted fingerprint from the two Ed25519 public keys and shared secret.
func GenerateSAS(pubKey1, pubKey2 ed25519.PublicKey, secret []byte) (sasCode string, hexFingerprint string) {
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

// IdentityFingerprint computes a deterministic 4-token NATO phonetic code and 8-byte
// (16 hex char) formatted fingerprint for a single Ed25519 public key using domain separation
// ("VEIL-ID-FP-v1"). Used for guest-to-guest verification in group rooms where peers do not
// share a direct pairwise ECDH secret.
func IdentityFingerprint(pubKey ed25519.PublicKey) (natoCode string, hexFingerprint string) {
	h := sha256.New()
	h.Write([]byte("VEIL-ID-FP-v1"))
	h.Write(pubKey)
	digest := h.Sum(nil)

	w1 := natoAlphabet[int(digest[0])%len(natoAlphabet)]
	w2 := natoAlphabet[int(digest[1])%len(natoAlphabet)]
	w3 := natoAlphabet[int(digest[2])%len(natoAlphabet)]
	w4 := natoAlphabet[int(digest[3])%len(natoAlphabet)]

	natoCode = fmt.Sprintf("%s - %s - %s - %s", w1, w2, w3, w4)
	hexFingerprint = fmt.Sprintf("%X-%X-%X-%X", digest[4:6], digest[6:8], digest[8:10], digest[10:12])
	return natoCode, hexFingerprint
}
