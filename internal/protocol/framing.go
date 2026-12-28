// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package protocol

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"sync"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
)

// Message type headers
const (
	MsgTypeChat         byte = 0x00
	MsgTypeFileOffer    byte = 0x01
	MsgTypeFileResponse byte = 0x02
	MsgTypeFileChunk    byte = 0x03
	MsgTypeDummy        byte = 0x04

	// Post-handshake AEAD session control & Ephemeral Group Room frames (v1.0.0-Alpha.6)
	MsgTypeSessionHello   byte = 0x10
	MsgTypeSessionControl byte = 0x11
	MsgTypeRoomKnock      byte = 0x12
	MsgTypeRoomWelcome    byte = 0x13
	MsgTypeRoomRoster     byte = 0x14
	MsgTypeRoomChat       byte = 0x15
	MsgTypeRoomClosed     byte = 0x16
)

const (
	frameHeaderSize = 3     // [1B msgType] [2B BigEndian uint16 realLen]
	chatBucketSize  = 512   // Uniform plaintext bucket for chat, control, and dummy frames
	FileChunkSize   = 32768 // Fixed plaintext payload slot for every file chunk
)

// ErrFrameTampered indicates AEAD authentication or padded frame validation failed on a received frame.
// Unlike transport read/EOF errors, the reader reports the warning without dropping the session.
var ErrFrameTampered = errors.New("frame authentication or padding check failed")

// SessionConn wraps a live peer stream with directional XChaCha20-Poly1305 ciphers,
// padded framing, serialized writes, and optional randomized-jitter cover traffic.
type SessionConn struct {
	conn     net.Conn
	sendAEAD cipher.AEAD
	recvAEAD cipher.AEAD
	writeMu  sync.Mutex

	coverMu     sync.Mutex
	coverCancel context.CancelFunc
	coverWG     sync.WaitGroup
}

// NewSessionConn wraps conn with directional send/receive AEAD ciphers.
func NewSessionConn(conn net.Conn, sendAEAD, recvAEAD cipher.AEAD) *SessionConn {
	return &SessionConn{
		conn:     conn,
		sendAEAD: sendAEAD,
		recvAEAD: recvAEAD,
	}
}

// padPlaintext encodes [1B msgType][2B realLen][payload][CSPRNG random padding].
// File chunks are padded to a fixed 3 + 32768 = 32771 bytes; all other frames round up to 512-byte buckets.
func padPlaintext(msgType byte, payload []byte) ([]byte, error) {
	if len(payload) > math.MaxUint16 {
		return nil, fmt.Errorf("payload too large: %d bytes", len(payload))
	}

	var paddedLen int
	if msgType == MsgTypeFileChunk {
		if len(payload) > FileChunkSize {
			return nil, fmt.Errorf("file chunk exceeds max size %d: %d", FileChunkSize, len(payload))
		}
		paddedLen = frameHeaderSize + FileChunkSize
	} else {
		minLen := frameHeaderSize + len(payload)
		paddedLen = ((minLen + chatBucketSize - 1) / chatBucketSize) * chatBucketSize
	}

	pt := make([]byte, paddedLen)
	pt[0] = msgType
	binary.BigEndian.PutUint16(pt[1:3], uint16(len(payload)))
	copy(pt[3:], payload)
	if padStart := 3 + len(payload); padStart < len(pt) {
		if _, err := io.ReadFull(rand.Reader, pt[padStart:]); err != nil {
			crypto.WipeBytes(pt)
			return nil, fmt.Errorf("failed to generate random padding: %w", err)
		}
	}
	return pt, nil
}

// unpadPlaintext validates and extracts (msgType, payload) from a decrypted padded plaintext frame.
func unpadPlaintext(pt []byte) (byte, []byte, error) {
	if len(pt) < frameHeaderSize {
		return 0, nil, ErrFrameTampered
	}
	msgType := pt[0]
	realLen := int(binary.BigEndian.Uint16(pt[1:3]))
	if realLen > len(pt)-frameHeaderSize {
		return 0, nil, ErrFrameTampered
	}
	payload := make([]byte, realLen)
	copy(payload, pt[frameHeaderSize:frameHeaderSize+realLen])
	return msgType, payload, nil
}

// SendFrame pads, encrypts with sendAEAD, and writes a complete length-prefixed frame atomically.
func (sc *SessionConn) SendFrame(msgType byte, payload []byte) error {
	pt, err := padPlaintext(msgType, payload)
	if err != nil {
		return err
	}
	defer crypto.WipeBytes(pt)

	nonce := make([]byte, sc.sendAEAD.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return fmt.Errorf("failed to generate frame nonce: %w", err)
	}
	ct := sc.sendAEAD.Seal(nil, nonce, pt, nil)
	frameLen := len(nonce) + len(ct)
	if frameLen > math.MaxUint16 {
		return fmt.Errorf("encrypted frame exceeds uint16 max: %d", frameLen)
	}

	packet := make([]byte, 2+frameLen)
	binary.BigEndian.PutUint16(packet[:2], uint16(frameLen))
	copy(packet[2:], nonce)
	copy(packet[2+len(nonce):], ct)

	sc.writeMu.Lock()
	_, writeErr := sc.conn.Write(packet)
	sc.writeMu.Unlock()
	if writeErr != nil {
		return writeErr
	}

	if msgType == MsgTypeDummy {
		diag.Default.IncDummyTx()
	} else if diag.IsEnabled() {
		switch msgType {
		case MsgTypeChat:
			diag.Debug("TX chat: %dB payload → padded %dB → %dB wire (XChaCha20-Poly1305)", len(payload), len(pt), len(packet))
		case MsgTypeFileOffer:
			diag.Debug("TX file offer: %dB payload → padded %dB → %dB wire", len(payload), len(pt), len(packet))
		case MsgTypeFileResponse:
			diag.Debug("TX file response: %dB payload → padded %dB → %dB wire", len(payload), len(pt), len(packet))
		case MsgTypeSessionHello:
			diag.Debug("TX session hello: %dB payload → padded %dB → %dB wire", len(payload), len(pt), len(packet))
		case MsgTypeSessionControl:
			diag.Debug("TX session control: %dB payload → padded %dB → %dB wire", len(payload), len(pt), len(packet))
		case MsgTypeRoomKnock:
			diag.Debug("TX room knock: %dB payload → padded %dB → %dB wire", len(payload), len(pt), len(packet))
		case MsgTypeRoomWelcome:
			diag.Debug("TX room welcome: %dB payload → padded %dB → %dB wire", len(payload), len(pt), len(packet))
		case MsgTypeRoomRoster:
			diag.Debug("TX room roster: %dB payload → padded %dB → %dB wire", len(payload), len(pt), len(packet))
		case MsgTypeRoomChat:
			diag.Debug("TX room chat: %dB payload → padded %dB → %dB wire (XChaCha20-Poly1305)", len(payload), len(pt), len(packet))
		case MsgTypeRoomClosed:
			diag.Debug("TX room closed: %dB payload → padded %dB → %dB wire", len(payload), len(pt), len(packet))
		}
	}
	return nil
}

// ReadFrame reads a length-prefixed frame, verifies AEAD authentication with recvAEAD, and unpads it.
// Returns ErrFrameTampered for malformed/tampered frames, and transport errors on EOF/disconnect.
func (sc *SessionConn) ReadFrame() (byte, []byte, error) {
	lenBuf := make([]byte, 2)
	if _, err := io.ReadFull(sc.conn, lenBuf); err != nil {
		return 0, nil, err
	}
	frameLen := int(binary.BigEndian.Uint16(lenBuf))
	if frameLen == 0 {
		if diag.IsEnabled() {
			diag.Warn("RX frame rejected: zero-length frame header")
		}
		return 0, nil, ErrFrameTampered
	}

	frame := make([]byte, frameLen)
	if _, err := io.ReadFull(sc.conn, frame); err != nil {
		return 0, nil, err
	}
	ns := sc.recvAEAD.NonceSize()
	if len(frame) < ns+sc.recvAEAD.Overhead() {
		if diag.IsEnabled() {
			diag.Warn("RX frame rejected: truncated frame (%dB wire)", 2+frameLen)
		}
		return 0, nil, ErrFrameTampered
	}

	pt, err := sc.recvAEAD.Open(nil, frame[:ns], frame[ns:], nil)
	if err != nil {
		if diag.IsEnabled() {
			diag.Warn("RX frame rejected: Poly1305 MAC verification failed (%dB wire)", 2+frameLen)
		}
		return 0, nil, ErrFrameTampered
	}
	defer crypto.WipeBytes(pt)

	msgType, payload, err := unpadPlaintext(pt)
	if err != nil {
		if diag.IsEnabled() {
			diag.Warn("RX frame rejected: invalid padding header (%dB wire)", 2+frameLen)
		}
		return 0, nil, err
	}

	if msgType == MsgTypeDummy {
		diag.Default.IncDummyRx()
	} else if diag.IsEnabled() {
		switch msgType {
		case MsgTypeChat:
			diag.Debug("RX chat: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeFileOffer:
			diag.Debug("RX file offer: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeFileResponse:
			diag.Debug("RX file response: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeSessionHello:
			diag.Debug("RX session hello: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeSessionControl:
			diag.Debug("RX session control: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeRoomKnock:
			diag.Debug("RX room knock: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeRoomWelcome:
			diag.Debug("RX room welcome: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeRoomRoster:
			diag.Debug("RX room roster: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeRoomChat:
			diag.Debug("RX room chat: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		case MsgTypeRoomClosed:
			diag.Debug("RX room closed: %dB wire → unpadded %dB payload (Poly1305 MAC valid)", 2+frameLen, len(payload))
		}
	}
	return msgType, payload, nil
}

// randomDuration returns a cryptographically uniform duration in [minD, maxD].
func randomDuration(minD, maxD time.Duration) time.Duration {
	if maxD <= minD {
		return minD
	}
	span := big.NewInt(int64(maxD - minD + 1))
	n, err := rand.Int(rand.Reader, span)
	if err != nil {
		return minD
	}
	return minD + time.Duration(n.Int64())
}

// StartCoverTraffic emits padded MsgTypeDummy frames at cryptographically random intervals in [minD, maxD].
// It is idempotent and stops cleanly via StopCoverTraffic() or on any write error.
func (sc *SessionConn) StartCoverTraffic(minD, maxD time.Duration) {
	sc.coverMu.Lock()
	defer sc.coverMu.Unlock()
	if sc.coverCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	sc.coverCancel = cancel
	sc.coverWG.Add(1)
	go func() {
		defer sc.coverWG.Done()
		for {
			wait := randomDuration(minD, maxD)
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				if err := sc.SendFrame(MsgTypeDummy, nil); err != nil {
					return
				}
			}
		}
	}()
}

// StopCoverTraffic stops the background cover-traffic goroutine if active.
func (sc *SessionConn) StopCoverTraffic() {
	sc.coverMu.Lock()
	cancel := sc.coverCancel
	sc.coverCancel = nil
	sc.coverMu.Unlock()
	if cancel != nil {
		cancel()
		sc.coverWG.Wait()
	}
}

// SetDeadline sets both read and write deadlines on the underlying stream.
func (sc *SessionConn) SetDeadline(t time.Time) error {
	if sc == nil || sc.conn == nil {
		return nil
	}
	return sc.conn.SetDeadline(t)
}

// SetReadDeadline sets the read deadline on the underlying stream.
func (sc *SessionConn) SetReadDeadline(t time.Time) error {
	if sc == nil || sc.conn == nil {
		return nil
	}
	return sc.conn.SetReadDeadline(t)
}

// Close stops cover traffic and closes the underlying connection.
func (sc *SessionConn) Close() error {
	sc.StopCoverTraffic()
	if sc.conn != nil {
		return sc.conn.Close()
	}
	return nil
}
