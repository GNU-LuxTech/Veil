// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package protocol

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/cretz/bine/torutil"
	torutil_ed25519 "github.com/cretz/bine/torutil/ed25519"
)

// BusySentinel is sent by a 1:1 host before closing any extra incoming connection while
// already handling a prompt or active session (12 bytes — cannot collide with a 128B handshake).
var BusySentinel = []byte("VEIL-BUSY-v1")

// FullSentinel is sent by a group room host before closing an incoming connection when
// the room is locked, at maximum capacity, or its lobby queue is saturated (12 bytes).
var FullSentinel = []byte("VEIL-FULL-v1")

// ErrHostBusy indicates the target 1:1 host is already in another active session or prompt.
var ErrHostBusy = errors.New("host is busy in another active session")

// ErrRoomFull indicates the target group room is full, locked, or its lobby queue is saturated.
var ErrRoomFull = errors.New("room is full or locked")

func writeSentinel(conn net.Conn, sentinel []byte) error {
	if conn == nil {
		return nil
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	_, err := conn.Write(sentinel)
	if cw, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
		_, _ = io.CopyN(io.Discard, conn, 256)
	}
	_ = conn.Close()
	return err
}

// WriteHostBusy notifies an extra incoming caller that the 1:1 host is busy and closes conn.
// On TCP connections it half-closes the write side and drains bounded in-flight bytes briefly
// so a TCP RST does not discard BusySentinel from the caller's receive buffer.
func WriteHostBusy(conn net.Conn) error {
	return writeSentinel(conn, BusySentinel)
}

// WriteRoomFull notifies an incoming caller that the room is full or locked and closes conn.
func WriteRoomFull(conn net.Conn) error {
	return writeSentinel(conn, FullSentinel)
}

// HandshakeResult contains the authenticated peer metadata and initialized encrypted session.
type HandshakeResult struct {
	PeerAddress    string
	Session        *SessionConn
	SASCode        string
	HexFingerprint string
	PeerPubB64     string
	PeerEdPub      ed25519.PublicKey
}

// PerformHandshake runs the signed ephemeral X25519 + Ed25519 handshake, derives directional
// XChaCha20-Poly1305 session keys via HKDF-SHA256, and computes the deterministic NATO SAS.
func PerformHandshake(conn net.Conn, isServer bool, myIdentity ed25519.PrivateKey) (*HandshakeResult, error) {
	role := "client"
	if isServer {
		role = "server"
	}
	diag.Debug("--- handshake start (role: %s) ---", role)

	// Step 1: Generate ephemeral X25519 keypair for this session.
	// This key exists only in RAM and is never written to disk.
	diag.Debug("generating ephemeral X25519 keypair")
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate ecdh key: %w", err)
	}
	pub := priv.PublicKey().Bytes()
	diag.Debug("ephemeral X25519 pub: %s (showing 8 bytes only)", diag.ShortHex(pub, 8))

	myEdPub := myIdentity.Public().(ed25519.PublicKey)

	// Step 2: Sign our X25519 public key with our long-term Ed25519 identity key.
	// This proves to the peer that the ephemeral key belongs to our onion identity.
	diag.Debug("signing ephemeral key with Ed25519 identity key")
	signature := ed25519.Sign(myIdentity, pub)
	diag.Debug("Ed25519 identity pub: %s (showing 8 bytes only)", diag.ShortHex(myEdPub, 8))

	payload := append(pub, myEdPub...)
	payload = append(payload, signature...)
	peerPayload := make([]byte, 128)

	// Step 3: Exchange handshake payloads (128 bytes each: X25519 pub + Ed25519 pub + Ed25519 sig).
	diag.Debug("exchanging handshake payload (128 bytes: X25519 pub + Ed25519 pub + Ed25519 sig)")
	if isServer {
		if _, err := io.ReadFull(conn, peerPayload); err != nil {
			return nil, fmt.Errorf("failed to read peer payload: %w", err)
		}
		if _, err := conn.Write(payload); err != nil {
			return nil, fmt.Errorf("failed to send payload: %w", err)
		}
	} else {
		_, writeErr := conn.Write(payload)
		n, readErr := io.ReadFull(conn, peerPayload)
		if n >= len(BusySentinel) && bytes.Equal(peerPayload[:len(BusySentinel)], BusySentinel) {
			return nil, ErrHostBusy
		}
		if n >= len(FullSentinel) && bytes.Equal(peerPayload[:len(FullSentinel)], FullSentinel) {
			return nil, ErrRoomFull
		}
		if writeErr != nil {
			return nil, fmt.Errorf("failed to send payload: %w", writeErr)
		}
		if readErr != nil {
			return nil, fmt.Errorf("failed to read peer payload: %w", readErr)
		}
	}
	diag.Debug("handshake payload exchanged")

	peerX25519Pub := peerPayload[0:32]
	peerEdPub := peerPayload[32:64]
	peerSig := peerPayload[64:128]

	// Step 4: Verify peer's Ed25519 signature over their X25519 public key.
	// If this fails, the peer cannot prove ownership of their onion identity.
	diag.Debug("verifying peer Ed25519 signature over their X25519 key")
	if !ed25519.Verify(ed25519.PublicKey(peerEdPub), peerX25519Pub, peerSig) {
		return nil, fmt.Errorf("invalid identity signature from peer")
	}
	diag.Debug("peer Ed25519 signature: VALID")
	diag.Debug("peer Ed25519 pub: %s (showing 8 bytes only)", diag.ShortHex(peerEdPub, 8))

	peerKey, err := ecdh.X25519().NewPublicKey(peerX25519Pub)
	if err != nil {
		return nil, fmt.Errorf("invalid peer public key: %w", err)
	}

	// Step 5: Perform X25519 ECDH to derive a shared secret.
	// The raw secret is never logged and is wiped immediately after key/SAS derivation.
	diag.Debug("performing X25519 ECDH key exchange")
	secret, err := priv.ECDH(peerKey)
	if err != nil {
		return nil, fmt.Errorf("ecdh failed: %w", err)
	}
	defer crypto.WipeBytes(secret)
	diag.Debug("ECDH shared secret derived (raw secret not shown)")

	// Step 6: Derive transcript-bound directional XChaCha20-Poly1305 session ciphers via HKDF-SHA256.
	sendAEAD, recvAEAD, err := crypto.DeriveSessionKeys(secret, pub, peerX25519Pub, myEdPub, ed25519.PublicKey(peerEdPub), isServer)
	if err != nil {
		return nil, err
	}
	diag.Debug("directional session ciphers derived via HKDF-SHA256 (key material not shown)")
	diag.Debug("session cipher: XChaCha20-Poly1305 initialized (nonce size: %d bytes, padded framing active)", sendAEAD.NonceSize())

	peerAddress := torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(peerEdPub))

	// Step 7: Generate the Short Authentication String (SAS) for out-of-band verification.
	sasCode, hexFingerprint := crypto.GenerateSAS(myEdPub, ed25519.PublicKey(peerEdPub), secret)
	peerPubB64 := base64.StdEncoding.EncodeToString(peerEdPub)
	diag.Debug("SAS fingerprint: %s", hexFingerprint)
	diag.Debug("NATO SAS code:   %s", sasCode)
	diag.Debug("peer onion:      %s.onion", peerAddress)
	diag.Debug("--- handshake complete ---")

	peerEdCopy := append(ed25519.PublicKey(nil), peerEdPub...)
	return &HandshakeResult{
		PeerAddress:    peerAddress,
		Session:        NewSessionConn(conn, sendAEAD, recvAEAD),
		SASCode:        sasCode,
		HexFingerprint: hexFingerprint,
		PeerPubB64:     peerPubB64,
		PeerEdPub:      peerEdCopy,
	}, nil
}
