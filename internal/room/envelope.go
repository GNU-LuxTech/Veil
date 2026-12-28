// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package room

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/cretz/bine/torutil"
	torutil_ed25519 "github.com/cretz/bine/torutil/ed25519"
)

const (
	MinPeers        = 2
	MaxPeersLimit   = 8
	DefaultMaxPeers = 8
	MaxPendingLobby = 8
	MaxBodyBytes    = 4096
	RoomIDSize      = 32

	domainRoomMsg    = "VEIL-ROOM-MSG-v1"
	domainRoomRoster = "VEIL-ROOM-ROSTER-v1"
	domainKnock      = "VEIL-KNOCK-v1"
)

var (
	ErrInvalidEnvelope  = errors.New("invalid room message envelope")
	ErrInvalidSignature = errors.New("invalid Ed25519 signature")
	ErrRoomIDMismatch   = errors.New("room ID mismatch")
	ErrReplayDetected   = errors.New("replayed or out-of-order message sequence")
	ErrNotInRoster      = errors.New("message author is not in the active room roster")
	ErrBodyTooLarge     = errors.New("message exceeds maximum length")
)

// RosterEventType identifies why a Host-signed roster snapshot was emitted.
type RosterEventType uint8

const (
	RosterWelcome RosterEventType = 1
	RosterJoined  RosterEventType = 2
	RosterLeft    RosterEventType = 3
	RosterKicked  RosterEventType = 4
)

// Member represents a verified participant in an Ephemeral Group Room.
// Only the Ed25519 public key is transmitted; the Tor v3 .onion ID derives deterministically from it.
type Member struct {
	PubKey    []byte `json:"pub"`
	JoinEpoch uint64 `json:"epoch"`
	IsHost    bool   `json:"is_host,omitempty"`
}

// OnionID derives the member's 56-character Tor v3 onion service ID from PubKey.
func (m Member) OnionID() string {
	if len(m.PubKey) != ed25519.PublicKeySize {
		return ""
	}
	return torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(m.PubKey))
}

// PubB64 returns the base64-encoded Ed25519 public key used for TOFU contact pinning.
func (m Member) PubB64() string {
	return base64.StdEncoding.EncodeToString(m.PubKey)
}

// Fingerprint returns the deterministic VEIL-ID-FP-v1 NATO code and hex fingerprint for this member.
func (m Member) Fingerprint() (string, string) {
	if len(m.PubKey) != ed25519.PublicKeySize {
		return "", ""
	}
	return crypto.IdentityFingerprint(ed25519.PublicKey(m.PubKey))
}

// OnionIDFromPub derives the 56-char Tor v3 onion ID from a raw Ed25519 public key.
func OnionIDFromPub(pub ed25519.PublicKey) string {
	if len(pub) != ed25519.PublicKeySize {
		return ""
	}
	return torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(pub))
}

// ChatEnvelope carries an author-signed group chat message relayed through the Star Hub.
type ChatEnvelope struct {
	RoomID    []byte `json:"room_id"`
	AuthorPub []byte `json:"author_pub"`
	JoinEpoch uint64 `json:"epoch"`
	Seq       uint64 `json:"seq"`
	Body      string `json:"body"`
	Sig       []byte `json:"sig"`
}

// RosterUpdate is a Host-signed snapshot of all active room members.
type RosterUpdate struct {
	RoomID     []byte          `json:"room_id"`
	RosterSeq  uint64          `json:"roster_seq"`
	Event      RosterEventType `json:"event"`
	SubjectPub []byte          `json:"subject_pub,omitempty"`
	Reason     string          `json:"reason,omitempty"`
	Members    []Member        `json:"members"`
	HostSig    []byte          `json:"host_sig"`
}

// WelcomePayload is sent by the Host to an admitted guest inside MsgTypeRoomWelcome.
type WelcomePayload struct {
	RoomID    []byte        `json:"room_id"`
	HostPub   []byte        `json:"host_pub"`
	MaxPeers  int           `json:"max_peers"`
	JoinEpoch uint64        `json:"join_epoch"`
	Roster    *RosterUpdate `json:"roster"`
}

// KnockPayload carries the domain-separated hash of the optional room passcode inside AEAD.
type KnockPayload struct {
	Token []byte `json:"token"`
}

// ClosedPayload notifies room participants why the room or their connection ended.
type ClosedPayload struct {
	Reason string `json:"reason"`
}

// HashKnockPasscode computes SHA-256("VEIL-KNOCK-v1" || passcode).
// Returns nil if passcode is empty (open lobby without passcode).
func HashKnockPasscode(passcode []byte) []byte {
	trimmed := bytes.TrimSpace(passcode)
	if len(trimmed) == 0 {
		return nil
	}
	h := sha256.New()
	h.Write([]byte(domainKnock))
	h.Write(trimmed)
	return h.Sum(nil)
}

// VerifyKnockToken performs a constant-time comparison against the Host's expected knock hash.
func VerifyKnockToken(expectedHash, provided []byte) bool {
	if len(expectedHash) != sha256.Size || len(provided) != sha256.Size {
		return false
	}
	return subtle.ConstantTimeCompare(expectedHash, provided) == 1
}

// msgSigningBytes builds the canonical length-prefixed preimage for VEIL-ROOM-MSG-v1.
func msgSigningBytes(roomID, authorPub []byte, joinEpoch, seq uint64, body string) []byte {
	bodyBytes := []byte(body)
	buf := make([]byte, 0, len(domainRoomMsg)+RoomIDSize+ed25519.PublicKeySize+8+8+4+len(bodyBytes))
	buf = append(buf, domainRoomMsg...)
	buf = append(buf, roomID...)
	buf = append(buf, authorPub...)
	buf = binary.BigEndian.AppendUint64(buf, joinEpoch)
	buf = binary.BigEndian.AppendUint64(buf, seq)
	buf = binary.BigEndian.AppendUint32(buf, uint32(len(bodyBytes)))
	buf = append(buf, bodyBytes...)
	return buf
}

// SignChat constructs and signs an author-authenticated room message envelope.
func SignChat(authorPriv ed25519.PrivateKey, roomID []byte, joinEpoch, seq uint64, body string) (*ChatEnvelope, error) {
	if len(authorPriv) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("%w: invalid author private key", ErrInvalidEnvelope)
	}
	if len(roomID) != RoomIDSize {
		return nil, fmt.Errorf("%w: invalid room ID length %d", ErrInvalidEnvelope, len(roomID))
	}
	if seq == 0 {
		return nil, fmt.Errorf("%w: sequence must be >= 1", ErrInvalidEnvelope)
	}
	if len(body) > MaxBodyBytes {
		return nil, fmt.Errorf("%w: %d > %d", ErrBodyTooLarge, len(body), MaxBodyBytes)
	}
	authorPub := append([]byte(nil), authorPriv.Public().(ed25519.PublicKey)...)
	roomCopy := append([]byte(nil), roomID...)
	preimage := msgSigningBytes(roomCopy, authorPub, joinEpoch, seq, body)
	sig := ed25519.Sign(authorPriv, preimage)
	return &ChatEnvelope{
		RoomID:    roomCopy,
		AuthorPub: authorPub,
		JoinEpoch: joinEpoch,
		Seq:       seq,
		Body:      body,
		Sig:       sig,
	}, nil
}

// VerifyChat validates structural bounds, roomID binding, and the Ed25519 author signature.
func VerifyChat(env *ChatEnvelope, expectedRoomID []byte) error {
	if env == nil {
		return ErrInvalidEnvelope
	}
	if len(env.RoomID) != RoomIDSize || len(expectedRoomID) != RoomIDSize {
		return fmt.Errorf("%w: invalid room ID size", ErrInvalidEnvelope)
	}
	if !bytes.Equal(env.RoomID, expectedRoomID) {
		return ErrRoomIDMismatch
	}
	if len(env.AuthorPub) != ed25519.PublicKeySize || len(env.Sig) != ed25519.SignatureSize {
		return fmt.Errorf("%w: invalid key or signature size", ErrInvalidEnvelope)
	}
	if env.Seq == 0 {
		return fmt.Errorf("%w: zero sequence", ErrInvalidEnvelope)
	}
	if len(env.Body) > MaxBodyBytes {
		return ErrBodyTooLarge
	}
	preimage := msgSigningBytes(env.RoomID, env.AuthorPub, env.JoinEpoch, env.Seq, env.Body)
	if !ed25519.Verify(ed25519.PublicKey(env.AuthorPub), preimage, env.Sig) {
		return ErrInvalidSignature
	}
	return nil
}

// rosterSigningBytes builds the canonical length-prefixed preimage for VEIL-ROOM-ROSTER-v1.
func rosterSigningBytes(upd *RosterUpdate) []byte {
	reasonBytes := []byte(upd.Reason)
	buf := make([]byte, 0, len(domainRoomRoster)+RoomIDSize+8+1+2+len(upd.SubjectPub)+2+len(reasonBytes)+2+len(upd.Members)*41)
	buf = append(buf, domainRoomRoster...)
	buf = append(buf, upd.RoomID...)
	buf = binary.BigEndian.AppendUint64(buf, upd.RosterSeq)
	buf = append(buf, byte(upd.Event))
	buf = binary.BigEndian.AppendUint16(buf, uint16(len(upd.SubjectPub)))
	buf = append(buf, upd.SubjectPub...)
	buf = binary.BigEndian.AppendUint16(buf, uint16(len(reasonBytes)))
	buf = append(buf, reasonBytes...)
	buf = binary.BigEndian.AppendUint16(buf, uint16(len(upd.Members)))
	for _, m := range upd.Members {
		buf = append(buf, m.PubKey...)
		buf = binary.BigEndian.AppendUint64(buf, m.JoinEpoch)
		if m.IsHost {
			buf = append(buf, 1)
		} else {
			buf = append(buf, 0)
		}
	}
	return buf
}

// SignRoster signs a RosterUpdate using the Host's Ed25519 identity key.
func SignRoster(hostPriv ed25519.PrivateKey, upd *RosterUpdate) error {
	if len(hostPriv) != ed25519.PrivateKeySize {
		return fmt.Errorf("%w: invalid host private key", ErrInvalidEnvelope)
	}
	if upd == nil || len(upd.RoomID) != RoomIDSize {
		return fmt.Errorf("%w: invalid roster update", ErrInvalidEnvelope)
	}
	for _, m := range upd.Members {
		if len(m.PubKey) != ed25519.PublicKeySize {
			return fmt.Errorf("%w: invalid member public key", ErrInvalidEnvelope)
		}
	}
	upd.HostSig = ed25519.Sign(hostPriv, rosterSigningBytes(upd))
	return nil
}

// VerifyRoster validates the Host's Ed25519 signature and structural integrity of a RosterUpdate.
func VerifyRoster(upd *RosterUpdate, hostPub ed25519.PublicKey, expectedRoomID []byte) error {
	if upd == nil || len(hostPub) != ed25519.PublicKeySize {
		return ErrInvalidEnvelope
	}
	if len(upd.RoomID) != RoomIDSize || len(expectedRoomID) != RoomIDSize {
		return fmt.Errorf("%w: invalid room ID size", ErrInvalidEnvelope)
	}
	if !bytes.Equal(upd.RoomID, expectedRoomID) {
		return ErrRoomIDMismatch
	}
	if len(upd.HostSig) != ed25519.SignatureSize {
		return fmt.Errorf("%w: invalid host signature size", ErrInvalidEnvelope)
	}
	if len(upd.Members) == 0 || len(upd.Members) > MaxPeersLimit {
		return fmt.Errorf("%w: invalid member count %d", ErrInvalidEnvelope, len(upd.Members))
	}
	for _, m := range upd.Members {
		if len(m.PubKey) != ed25519.PublicKeySize {
			return fmt.Errorf("%w: invalid member pubkey size", ErrInvalidEnvelope)
		}
	}
	if !ed25519.Verify(hostPub, rosterSigningBytes(upd), upd.HostSig) {
		return ErrInvalidSignature
	}
	return nil
}

type authorCursor struct {
	epoch uint64
	seq   uint64
}

// seqTracker enforces strictly monotonic (joinEpoch, seq) ordering per author public key.
// Using (joinEpoch, seq) allows late joiners and peer rejoins while still blocking replays.
type seqTracker struct {
	last map[string]authorCursor
}

func newSeqTracker() *seqTracker {
	return &seqTracker{last: make(map[string]authorCursor)}
}

func (st *seqTracker) accept(authorPub []byte, joinEpoch, seq uint64) bool {
	if seq == 0 {
		return false
	}
	key := string(authorPub)
	if prev, ok := st.last[key]; ok {
		if joinEpoch < prev.epoch || (joinEpoch == prev.epoch && seq <= prev.seq) {
			return false
		}
	}
	st.last[key] = authorCursor{epoch: joinEpoch, seq: seq}
	return true
}

func (st *seqTracker) wipe() {
	for k := range st.last {
		delete(st.last, k)
	}
}

// ClampMaxPeers restricts a room participant cap to [MinPeers, MaxPeersLimit].
func ClampMaxPeers(n int) int {
	if n < MinPeers {
		return DefaultMaxPeers
	}
	if n > MaxPeersLimit {
		return MaxPeersLimit
	}
	return n
}

// MatchesPeerQuery reports whether query matches a peer's onion ID prefix or saved nickname (case-insensitive).
func MatchesPeerQuery(query, onionID, nick string) bool {
	q := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(query, ".onion")))
	if q == "" {
		return false
	}
	if nick != "" && strings.EqualFold(strings.TrimSpace(nick), q) {
		return true
	}
	id := strings.ToLower(strings.TrimSuffix(onionID, ".onion"))
	return id == q || (len(q) >= 4 && strings.HasPrefix(id, q))
}
