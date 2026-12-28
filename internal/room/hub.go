// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package room

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/protocol"
)

const (
	peerSendQueueCap  = 64
	handshakeTimeout  = 20 * time.Second
	knockReadTimeout  = 60 * time.Second
	lobbyIdleTimeout  = 5 * time.Minute
	peerWriteTimeout  = 25 * time.Second
)

// HubEventKind classifies asynchronous events emitted by the Host Star Hub to the UI.
type HubEventKind int

const (
	HubEventJoinRequest HubEventKind = iota
	HubEventMemberJoined
	HubEventMemberLeft
	HubEventChatMessage
	HubEventTamperWarning
	HubEventSystem
	HubEventClosed
)

// HubEvent notifies the Host UI about lobby requests, roster changes, verified room messages, and alerts.
type HubEvent struct {
	Kind           HubEventKind
	PeerAddress    string
	PeerPub        ed25519.PublicKey
	PeerPubB64     string
	SASCode        string
	HexFingerprint string
	KeyMismatch    bool
	AutoAdmitted   bool
	Kicked         bool
	Reason         string
	Env            *ChatEnvelope
	Roster         []Member
	PendingCount   int
	Text           string
}

// PendingPeer summarizes a guest currently waiting in the Host's admission lobby.
type PendingPeer struct {
	PeerAddress    string
	PeerPub        ed25519.PublicKey
	PeerPubB64     string
	SASCode        string
	HexFingerprint string
	KeyMismatch    bool
	RequestedAt    time.Time
}

// HubConfig configures a new Host-side Ephemeral Group Room Star Hub.
type HubConfig struct {
	HostIdentity   ed25519.PrivateKey
	MaxPeers       int
	Passcode       []byte // optional; hashed immediately and wiped
	AutoAcceptFunc func(peerAddress, peerPubB64 string) (autoAdmit bool, keyMismatch bool)
	CoverMin       time.Duration // 0 disables cover traffic (useful for deterministic unit tests)
	CoverMax       time.Duration
}

type outboundFrame struct {
	msgType byte
	payload []byte
}

type pendingEntry struct {
	id             string // onion ID
	pub            ed25519.PublicKey
	pubB64         string
	sasCode        string
	hexFingerprint string
	keyMismatch    bool
	sess           *protocol.SessionConn
	requestedAt    time.Time
	timer          *time.Timer
}

type activePeer struct {
	member         Member
	id             string
	pubB64         string
	sasCode        string
	hexFingerprint string
	sess           *protocol.SessionConn
	sendCh         chan outboundFrame
	closeOnce      sync.Once
}

func (p *activePeer) closeSend() {
	p.closeOnce.Do(func() {
		close(p.sendCh)
	})
}

// Hub is the RAM-only Host Star Hub managing lobby admission, signed rosters,
// Ed25519-verified message fan-out, and per-peer non-blocking delivery over Tor.
type Hub struct {
	hostPriv   ed25519.PrivateKey
	hostPub    ed25519.PublicKey
	hostID     string
	roomID     []byte
	knockHash  []byte
	maxPeers   int
	autoAccept func(peerAddress, peerPubB64 string) (bool, bool)
	coverMin   time.Duration
	coverMax   time.Duration

	mu        sync.Mutex
	closed    bool
	locked    bool
	rosterSeq uint64
	hostSeq   uint64
	active    map[string]*activePeer   // keyed by pubB64
	pending   map[string]*pendingEntry // keyed by pubB64
	seq       *seqTracker

	events    chan HubEvent
	closeOnce sync.Once
}

// NewHub initializes a RAM-only Ephemeral Group Room Hub with a fresh 32-byte roomID.
func NewHub(cfg HubConfig) (*Hub, error) {
	if len(cfg.HostIdentity) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid host Ed25519 identity")
	}
	roomID := make([]byte, RoomIDSize)
	if _, err := io.ReadFull(rand.Reader, roomID); err != nil {
		return nil, fmt.Errorf("failed to generate room ID: %w", err)
	}
	knockHash := HashKnockPasscode(cfg.Passcode)
	crypto.WipeBytes(cfg.Passcode)

	hostPub := append(ed25519.PublicKey(nil), cfg.HostIdentity.Public().(ed25519.PublicKey)...)
	return &Hub{
		hostPriv:   cfg.HostIdentity,
		hostPub:    hostPub,
		hostID:     OnionIDFromPub(hostPub),
		roomID:     roomID,
		knockHash:  knockHash,
		maxPeers:   ClampMaxPeers(cfg.MaxPeers),
		autoAccept: cfg.AutoAcceptFunc,
		coverMin:   cfg.CoverMin,
		coverMax:   cfg.CoverMax,
		active:     make(map[string]*activePeer),
		pending:    make(map[string]*pendingEntry),
		seq:        newSeqTracker(),
		events:     make(chan HubEvent, 128),
	}, nil
}

// Events returns the read-only channel of asynchronous HubEvents for the Host UI.
func (h *Hub) Events() <-chan HubEvent {
	return h.events
}

func (h *Hub) emit(ev HubEvent) {
	h.mu.Lock()
	closed := h.closed
	h.mu.Unlock()
	if closed {
		return
	}
	select {
	case h.events <- ev:
	default:
	}
}

// RoomID returns a copy of the room's 32-byte ephemeral identifier.
func (h *Hub) RoomID() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]byte(nil), h.roomID...)
}

// HasPasscode reports whether joining guests must supply a knock passcode inside AEAD.
func (h *Hub) HasPasscode() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.knockHash) > 0
}

// MaxPeers returns the room's configured maximum participant count (including Host).
func (h *Hub) MaxPeers() int {
	return h.maxPeers
}

// MemberCount returns the current number of active participants (including Host).
func (h *Hub) MemberCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return 1 + len(h.active)
}

// PendingCount returns the current number of guests awaiting admission in the lobby.
func (h *Hub) PendingCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.pending)
}

// IsLocked reports whether the Host has locked the room against new joiners.
func (h *Hub) IsLocked() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.locked
}

// SetLocked locks or unlocks new incoming room joins.
func (h *Hub) SetLocked(locked bool) {
	h.mu.Lock()
	h.locked = locked
	h.mu.Unlock()
}

// Roster returns a sorted snapshot of all active room members (Host first, then by JoinEpoch).
func (h *Hub) Roster() []Member {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rosterLocked()
}

func (h *Hub) rosterLocked() []Member {
	members := make([]Member, 0, 1+len(h.active))
	members = append(members, Member{
		PubKey:    append([]byte(nil), h.hostPub...),
		JoinEpoch: 0,
		IsHost:    true,
	})
	guests := make([]Member, 0, len(h.active))
	for _, p := range h.active {
		guests = append(guests, Member{
			PubKey:    append([]byte(nil), p.member.PubKey...),
			JoinEpoch: p.member.JoinEpoch,
		})
	}
	sort.Slice(guests, func(i, j int) bool {
		if guests[i].JoinEpoch != guests[j].JoinEpoch {
			return guests[i].JoinEpoch < guests[j].JoinEpoch
		}
		return bytes.Compare(guests[i].PubKey, guests[j].PubKey) < 0
	})
	return append(members, guests...)
}

// Pending returns a time-ordered snapshot of all guests currently awaiting admission.
func (h *Hub) Pending() []PendingPeer {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]PendingPeer, 0, len(h.pending))
	for _, p := range h.pending {
		out = append(out, PendingPeer{
			PeerAddress:    p.id,
			PeerPub:        append(ed25519.PublicKey(nil), p.pub...),
			PeerPubB64:     p.pubB64,
			SASCode:        p.sasCode,
			HexFingerprint: p.hexFingerprint,
			KeyMismatch:    p.keyMismatch,
			RequestedAt:    p.requestedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RequestedAt.Before(out[j].RequestedAt)
	})
	return out
}

// PeerSAS returns the pairwise ECDH VEIL-SAS-v1 code & fingerprint for an active guest by pubB64.
func (h *Hub) PeerSAS(pubB64 string) (sasCode, hexFP string, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p, exists := h.active[pubB64]; exists {
		return p.sasCode, p.hexFingerprint, true
	}
	return "", "", false
}

// Serve accepts incoming connections on ln and routes them through the room knock/lobby lifecycle.
// Returns when ln closes or the Hub is closed.
func (h *Hub) Serve(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		h.mu.Lock()
		closed := h.closed
		locked := h.locked
		full := (1 + len(h.active)) >= h.maxPeers
		lobbyFull := len(h.pending) >= MaxPendingLobby
		h.mu.Unlock()

		if closed {
			_ = conn.Close()
			return
		}
		if locked || full || lobbyFull {
			diag.Info("declined incoming room connection (locked=%v full=%v lobbyFull=%v)", locked, full, lobbyFull)
			go func(c net.Conn) { _ = protocol.WriteRoomFull(c) }(conn)
			continue
		}
		go h.handleIncomingConn(conn)
	}
}

func (h *Hub) handleIncomingConn(conn net.Conn) {
	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))
	hs, err := protocol.PerformHandshake(conn, true, h.hostPriv)
	if err != nil {
		_ = conn.Close()
		diag.Warn("incoming room handshake failed: %v", err)
		return
	}
	sess := hs.Session

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = sess.Close()
		return
	}
	knockHash := append([]byte(nil), h.knockHash...)
	h.mu.Unlock()

	// Announce ModeRoom inside directional AEAD.
	if err := protocol.SendSessionHello(sess, protocol.SessionHello{
		Version:       1,
		Mode:          protocol.ModeRoom,
		KnockRequired: len(knockHash) > 0,
		MaxPeers:      h.maxPeers,
	}); err != nil {
		_ = sess.Close()
		return
	}

	// Optional AEAD knock verification: invalid passcode drops silently without interrupting Host.
	if len(knockHash) > 0 {
		_ = sess.SetReadDeadline(time.Now().Add(knockReadTimeout))
		ok := h.readAndVerifyKnock(sess, knockHash)
		crypto.WipeBytes(knockHash)
		if !ok {
			_ = protocol.SendSessionDecision(sess, false, "invalid room passcode")
			_ = sess.Close()
			diag.Warn("rejected room caller %s.onion: invalid knock passcode", hs.PeerAddress)
			return
		}
	}
	_ = sess.SetDeadline(time.Time{})

	// Check duplicate active identity or Host self-dial.
	if bytes.Equal(hs.PeerEdPub, h.hostPub) {
		_ = protocol.SendSessionDecision(sess, false, "cannot join your own room with the same identity")
		_ = sess.Close()
		return
	}

	var autoAdmit, keyMismatch bool
	if h.autoAccept != nil {
		autoAdmit, keyMismatch = h.autoAccept(hs.PeerAddress, hs.PeerPubB64)
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = sess.Close()
		return
	}
	if _, exists := h.active[hs.PeerPubB64]; exists {
		h.mu.Unlock()
		_ = protocol.SendSessionDecision(sess, false, "peer identity is already connected to this room")
		_ = sess.Close()
		return
	}
	if _, exists := h.pending[hs.PeerPubB64]; exists {
		h.mu.Unlock()
		_ = protocol.SendSessionDecision(sess, false, "join request already pending in lobby")
		_ = sess.Close()
		return
	}
	if h.locked || (1+len(h.active)) >= h.maxPeers {
		h.mu.Unlock()
		_ = protocol.SendSessionDecision(sess, false, "room is full or locked")
		_ = sess.Close()
		return
	}

	// Auto-accept saved contacts ONLY when there is no TOFU key mismatch.
	if autoAdmit && !keyMismatch {
		ev, err := h.admitLocked(&pendingEntry{
			id:             hs.PeerAddress,
			pub:            hs.PeerEdPub,
			pubB64:         hs.PeerPubB64,
			sasCode:        hs.SASCode,
			hexFingerprint: hs.HexFingerprint,
			sess:           sess,
			requestedAt:    time.Now(),
		}, true)
		h.mu.Unlock()
		if err != nil {
			_ = sess.Close()
			return
		}
		h.emit(ev)
		return
	}

	if len(h.pending) >= MaxPendingLobby {
		h.mu.Unlock()
		_ = protocol.SendSessionDecision(sess, false, "room lobby queue is full")
		_ = sess.Close()
		return
	}

	pe := &pendingEntry{
		id:             hs.PeerAddress,
		pub:            hs.PeerEdPub,
		pubB64:         hs.PeerPubB64,
		sasCode:        hs.SASCode,
		hexFingerprint: hs.HexFingerprint,
		keyMismatch:    keyMismatch,
		sess:           sess,
		requestedAt:    time.Now(),
	}
	pe.timer = time.AfterFunc(lobbyIdleTimeout, func() {
		h.expirePending(pe.pubB64)
	})
	h.pending[pe.pubB64] = pe
	pendingCount := len(h.pending)
	h.mu.Unlock()

	if keyMismatch {
		diag.Warn("SECURITY WARNING: lobby caller %s.onion failed TOFU key pin check", hs.PeerAddress)
	} else {
		diag.Info("room lobby request from %s.onion (%d pending)", hs.PeerAddress, pendingCount)
	}

	h.emit(HubEvent{
		Kind:           HubEventJoinRequest,
		PeerAddress:    pe.id,
		PeerPub:        append(ed25519.PublicKey(nil), pe.pub...),
		PeerPubB64:     pe.pubB64,
		SASCode:        pe.sasCode,
		HexFingerprint: pe.hexFingerprint,
		KeyMismatch:    pe.keyMismatch,
		PendingCount:   pendingCount,
	})
}

func (h *Hub) readAndVerifyKnock(sess *protocol.SessionConn, expectedHash []byte) bool {
	for {
		mt, payload, err := sess.ReadFrame()
		if err != nil {
			return false
		}
		if mt == protocol.MsgTypeDummy {
			continue
		}
		if mt != protocol.MsgTypeRoomKnock {
			return false
		}
		var knock KnockPayload
		if err := json.Unmarshal(payload, &knock); err != nil {
			return false
		}
		return VerifyKnockToken(expectedHash, knock.Token)
	}
}

func (h *Hub) expirePending(pubB64 string) {
	h.mu.Lock()
	pe, ok := h.pending[pubB64]
	if !ok {
		h.mu.Unlock()
		return
	}
	delete(h.pending, pubB64)
	pendingCount := len(h.pending)
	h.mu.Unlock()

	_ = protocol.SendSessionDecision(pe.sess, false, "lobby admission timed out")
	_ = pe.sess.Close()
	h.emit(HubEvent{
		Kind:         HubEventSystem,
		PendingCount: pendingCount,
		Text:         fmt.Sprintf("Lobby request from %s.onion expired.", pe.id),
	})
}

// Admit admits one matching pending lobby guest (or "all" while capacity allows).
// nameResolver optionally maps a peer's onion ID to its local saved contact nickname.
func (h *Hub) Admit(query string, nameResolver func(onionID string) string) ([]string, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("usage: /admit <name|id|all>")
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, errors.New("room is closed")
	}
	if len(h.pending) == 0 {
		h.mu.Unlock()
		return nil, errors.New("no pending join requests in lobby")
	}

	var targets []*pendingEntry
	if strings.EqualFold(q, "all") {
		for _, pe := range h.pending {
			targets = append(targets, pe)
		}
		sort.Slice(targets, func(i, j int) bool {
			return targets[i].requestedAt.Before(targets[j].requestedAt)
		})
	} else {
		for _, pe := range h.pending {
			nick := ""
			if nameResolver != nil {
				nick = nameResolver(pe.id)
			}
			if MatchesPeerQuery(q, pe.id, nick) {
				targets = append(targets, pe)
			}
		}
		if len(targets) == 0 {
			h.mu.Unlock()
			return nil, fmt.Errorf("no pending lobby request matches %q", q)
		}
		if len(targets) > 1 {
			h.mu.Unlock()
			return nil, fmt.Errorf("ambiguous match %q (%d pending peers) — use a longer .onion prefix", q, len(targets))
		}
	}

	var admitted []string
	var events []HubEvent
	for _, pe := range targets {
		if (1 + len(h.active)) >= h.maxPeers {
			if len(admitted) == 0 {
				h.mu.Unlock()
				return nil, fmt.Errorf("room is at capacity (%d/%d)", 1+len(h.active), h.maxPeers)
			}
			break
		}
		if pe.timer != nil {
			pe.timer.Stop()
		}
		delete(h.pending, pe.pubB64)
		ev, err := h.admitLocked(pe, false)
		if err != nil {
			_ = pe.sess.Close()
			continue
		}
		admitted = append(admitted, pe.id)
		events = append(events, ev)
	}
	h.mu.Unlock()

	for _, ev := range events {
		h.emit(ev)
	}
	if len(admitted) == 0 {
		return nil, errors.New("failed to admit pending peer")
	}
	return admitted, nil
}

// admitLocked registers pe as an active member, sends WelcomePayload, broadcasts signed RosterJoined,
// and launches non-blocking writer & reader goroutines. Caller must hold h.mu.
func (h *Hub) admitLocked(pe *pendingEntry, auto bool) (HubEvent, error) {
	h.rosterSeq++
	joinEpoch := h.rosterSeq

	member := Member{
		PubKey:    append([]byte(nil), pe.pub...),
		JoinEpoch: joinEpoch,
	}
	ap := &activePeer{
		member:         member,
		id:             pe.id,
		pubB64:         pe.pubB64,
		sasCode:        pe.sasCode,
		hexFingerprint: pe.hexFingerprint,
		sess:           pe.sess,
		sendCh:         make(chan outboundFrame, peerSendQueueCap),
	}
	h.active[ap.pubB64] = ap
	roster := h.rosterLocked()

	welcomeUpd := &RosterUpdate{
		RoomID:     append([]byte(nil), h.roomID...),
		RosterSeq:  joinEpoch,
		Event:      RosterWelcome,
		SubjectPub: append([]byte(nil), pe.pub...),
		Members:    roster,
	}
	if err := SignRoster(h.hostPriv, welcomeUpd); err != nil {
		delete(h.active, ap.pubB64)
		return HubEvent{}, err
	}
	welcomeBytes, err := json.Marshal(WelcomePayload{
		RoomID:    append([]byte(nil), h.roomID...),
		HostPub:   append([]byte(nil), h.hostPub...),
		MaxPeers:  h.maxPeers,
		JoinEpoch: joinEpoch,
		Roster:    welcomeUpd,
	})
	if err != nil {
		delete(h.active, ap.pubB64)
		return HubEvent{}, err
	}

	joinUpd := &RosterUpdate{
		RoomID:     append([]byte(nil), h.roomID...),
		RosterSeq:  joinEpoch,
		Event:      RosterJoined,
		SubjectPub: append([]byte(nil), pe.pub...),
		Members:    roster,
	}
	if err := SignRoster(h.hostPriv, joinUpd); err != nil {
		delete(h.active, ap.pubB64)
		return HubEvent{}, err
	}
	joinBytes, err := json.Marshal(joinUpd)
	if err != nil {
		delete(h.active, ap.pubB64)
		return HubEvent{}, err
	}

	// Queue Welcome as the very first frame for the new peer, and broadcast RosterJoined to existing peers.
	ap.sendCh <- outboundFrame{msgType: protocol.MsgTypeRoomWelcome, payload: welcomeBytes}
	for k, other := range h.active {
		if k == ap.pubB64 {
			continue
		}
		h.enqueueLocked(other, outboundFrame{msgType: protocol.MsgTypeRoomRoster, payload: joinBytes})
	}

	if h.coverMin > 0 && h.coverMax >= h.coverMin {
		ap.sess.StartCoverTraffic(h.coverMin, h.coverMax)
	}
	go h.runPeerWriter(ap)
	go h.runPeerReader(ap)

	diag.Info("admitted %s.onion into room (%d/%d members, epoch=%d)", ap.id, 1+len(h.active), h.maxPeers, joinEpoch)
	return HubEvent{
		Kind:           HubEventMemberJoined,
		PeerAddress:    ap.id,
		PeerPub:        append(ed25519.PublicKey(nil), pe.pub...),
		PeerPubB64:     ap.pubB64,
		SASCode:        ap.sasCode,
		HexFingerprint: ap.hexFingerprint,
		AutoAdmitted:   auto,
		Roster:         roster,
		PendingCount:   len(h.pending),
	}, nil
}

// Deny rejects a pending lobby guest cleanly and removes them from the lobby queue.
func (h *Hub) Deny(query string, nameResolver func(onionID string) string) (string, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return "", errors.New("usage: /deny <name|id>")
	}

	h.mu.Lock()
	var match *pendingEntry
	matches := 0
	for _, pe := range h.pending {
		nick := ""
		if nameResolver != nil {
			nick = nameResolver(pe.id)
		}
		if MatchesPeerQuery(q, pe.id, nick) {
			match = pe
			matches++
		}
	}
	if matches == 0 {
		h.mu.Unlock()
		return "", fmt.Errorf("no pending lobby request matches %q", q)
	}
	if matches > 1 {
		h.mu.Unlock()
		return "", fmt.Errorf("ambiguous match %q (%d pending peers) — use a longer .onion prefix", q, matches)
	}
	if match.timer != nil {
		match.timer.Stop()
	}
	delete(h.pending, match.pubB64)
	pendingCount := len(h.pending)
	h.mu.Unlock()

	_ = protocol.SendSessionDecision(match.sess, false, "denied by host")
	_ = match.sess.Close()
	diag.Info("denied room lobby request from %s.onion (%d pending)", match.id, pendingCount)
	return match.id, nil
}

// Kick forcefully removes an active guest, broadcasts a signed RosterKicked update,
// and closes the kicked guest's connection.
func (h *Hub) Kick(query string, nameResolver func(onionID string) string) (string, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return "", errors.New("usage: /kick <name|id>")
	}

	h.mu.Lock()
	var match *activePeer
	matches := 0
	for _, ap := range h.active {
		nick := ""
		if nameResolver != nil {
			nick = nameResolver(ap.id)
		}
		if MatchesPeerQuery(q, ap.id, nick) {
			match = ap
			matches++
		}
	}
	if matches == 0 {
		h.mu.Unlock()
		return "", fmt.Errorf("no active room member matches %q", q)
	}
	if matches > 1 {
		h.mu.Unlock()
		return "", fmt.Errorf("ambiguous match %q (%d members) — use a longer .onion prefix", q, matches)
	}
	ev := h.removeActiveLocked(match, true, "kicked by host")
	h.mu.Unlock()

	if closedBytes, err := json.Marshal(ClosedPayload{Reason: "You were kicked by the host"}); err == nil {
		_ = match.sess.SendFrame(protocol.MsgTypeRoomClosed, closedBytes)
	}
	match.closeSend()
	_ = match.sess.Close()
	h.emit(ev)
	return match.id, nil
}

func (h *Hub) removeActiveLocked(ap *activePeer, kicked bool, reason string) HubEvent {
	if _, exists := h.active[ap.pubB64]; !exists {
		return HubEvent{}
	}
	delete(h.active, ap.pubB64)
	h.rosterSeq++
	roster := h.rosterLocked()

	evType := RosterLeft
	if kicked {
		evType = RosterKicked
	}
	upd := &RosterUpdate{
		RoomID:     append([]byte(nil), h.roomID...),
		RosterSeq:  h.rosterSeq,
		Event:      evType,
		SubjectPub: append([]byte(nil), ap.member.PubKey...),
		Reason:     reason,
		Members:    roster,
	}
	if err := SignRoster(h.hostPriv, upd); err == nil {
		if payload, mErr := json.Marshal(upd); mErr == nil {
			for _, other := range h.active {
				h.enqueueLocked(other, outboundFrame{msgType: protocol.MsgTypeRoomRoster, payload: payload})
			}
		}
	}

	diag.Info("room member removed: %s.onion (kicked=%v, %d/%d remaining)", ap.id, kicked, 1+len(h.active), h.maxPeers)
	return HubEvent{
		Kind:         HubEventMemberLeft,
		PeerAddress:  ap.id,
		PeerPub:      append(ed25519.PublicKey(nil), ap.member.PubKey...),
		PeerPubB64:   ap.pubB64,
		Kicked:       kicked,
		Reason:       reason,
		Roster:       roster,
		PendingCount: len(h.pending),
	}
}

func (h *Hub) enqueueLocked(ap *activePeer, frame outboundFrame) {
	select {
	case ap.sendCh <- frame:
	default:
		// Peer outbound buffer saturated (stalled Tor circuit) — isolate and drop only this peer.
		go h.dropStalledPeer(ap)
	}
}

func (h *Hub) dropStalledPeer(ap *activePeer) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	if _, exists := h.active[ap.pubB64]; !exists {
		h.mu.Unlock()
		return
	}
	ev := h.removeActiveLocked(ap, false, "disconnected (stalled connection)")
	h.mu.Unlock()

	ap.closeSend()
	_ = ap.sess.Close()
	if ev.PeerAddress != "" {
		h.emit(ev)
	}
}

func (h *Hub) runPeerWriter(ap *activePeer) {
	for frame := range ap.sendCh {
		_ = ap.sess.SetDeadline(time.Now().Add(peerWriteTimeout))
		err := ap.sess.SendFrame(frame.msgType, frame.payload)
		_ = ap.sess.SetDeadline(time.Time{})
		if err != nil {
			h.dropStalledPeer(ap)
			return
		}
	}
}

func (h *Hub) runPeerReader(ap *activePeer) {
	for {
		mt, payload, err := ap.sess.ReadFrame()
		if err != nil {
			if errors.Is(err, protocol.ErrFrameTampered) {
				h.emit(HubEvent{
					Kind:        HubEventTamperWarning,
					PeerAddress: ap.id,
					Text:        fmt.Sprintf("⚠ Decryption failed on frame from %s.onion — tampering detected?", ap.id),
				})
				continue
			}
			h.mu.Lock()
			var ev HubEvent
			if !h.closed {
				if _, exists := h.active[ap.pubB64]; exists {
					ev = h.removeActiveLocked(ap, false, "disconnected")
				}
			}
			h.mu.Unlock()
			ap.closeSend()
			_ = ap.sess.Close()
			if ev.PeerAddress != "" {
				h.emit(ev)
			}
			return
		}

		switch mt {
		case protocol.MsgTypeDummy:
			continue
		case protocol.MsgTypeRoomChat:
			h.handleIncomingGuestChat(ap, payload)
		}
	}
}

func (h *Hub) handleIncomingGuestChat(sender *activePeer, rawPayload []byte) {
	var env ChatEnvelope
	if err := json.Unmarshal(rawPayload, &env); err != nil {
		h.emit(HubEvent{
			Kind:        HubEventTamperWarning,
			PeerAddress: sender.id,
			Text:        fmt.Sprintf("⚠ Dropped malformed room message from %s.onion", sender.id),
		})
		return
	}
	// Enforce sender key & joinEpoch match the authenticated transport peer.
	if !bytes.Equal(env.AuthorPub, sender.member.PubKey) || env.JoinEpoch != sender.member.JoinEpoch {
		diag.Warn("blocked spoofed author/epoch in room message from %s.onion", sender.id)
		h.emit(HubEvent{
			Kind:        HubEventTamperWarning,
			PeerAddress: sender.id,
			Text:        fmt.Sprintf("⚠ BLOCKED SPOOFED MESSAGE from %s.onion (author key or epoch mismatch)!", sender.id),
		})
		return
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	if err := VerifyChat(&env, h.roomID); err != nil {
		h.mu.Unlock()
		diag.Warn("blocked invalid room message signature from %s.onion: %v", sender.id, err)
		h.emit(HubEvent{
			Kind:        HubEventTamperWarning,
			PeerAddress: sender.id,
			Text:        fmt.Sprintf("⚠ BLOCKED INVALID SIGNATURE from %s.onion (%v)!", sender.id, err),
		})
		return
	}
	if !h.seq.accept(env.AuthorPub, env.JoinEpoch, env.Seq) {
		h.mu.Unlock()
		diag.Warn("blocked replayed room message seq=%d from %s.onion", env.Seq, sender.id)
		h.emit(HubEvent{
			Kind:        HubEventTamperWarning,
			PeerAddress: sender.id,
			Text:        fmt.Sprintf("⚠ BLOCKED REPLAYED MESSAGE from %s.onion (seq=%d)!", sender.id, env.Seq),
		})
		return
	}

	// Relay exact original author-signed envelope bytes to every other active guest (non-blocking).
	relayCopy := append([]byte(nil), rawPayload...)
	for k, other := range h.active {
		if k == sender.pubB64 {
			continue
		}
		h.enqueueLocked(other, outboundFrame{msgType: protocol.MsgTypeRoomChat, payload: relayCopy})
	}
	h.mu.Unlock()

	h.emit(HubEvent{
		Kind:        HubEventChatMessage,
		PeerAddress: sender.id,
		PeerPub:     append(ed25519.PublicKey(nil), env.AuthorPub...),
		PeerPubB64:  base64.StdEncoding.EncodeToString(env.AuthorPub),
		Env:         &env,
	})
}

// SendHostMessage signs a room message with the Host's Ed25519 key and fans it out to all guests.
func (h *Hub) SendHostMessage(body string) (*ChatEnvelope, error) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, errors.New("room is closed")
	}
	h.hostSeq++
	seq := h.hostSeq
	env, err := SignChat(h.hostPriv, h.roomID, 0, seq, body)
	if err != nil {
		h.mu.Unlock()
		return nil, err
	}
	payload, err := json.Marshal(env)
	if err != nil {
		h.mu.Unlock()
		return nil, err
	}
	for _, peer := range h.active {
		h.enqueueLocked(peer, outboundFrame{msgType: protocol.MsgTypeRoomChat, payload: payload})
	}
	h.mu.Unlock()
	return env, nil
}

// Close shuts down the Star Hub, closes all active and pending peer streams, and wipes RAM state.
// When silent is false, peers receive a brief RoomClosed notice before disconnect; /panic and /nuke
// pass silent=true for zero-delay teardown.
func (h *Hub) Close(reason string, silent bool) {
	h.closeOnce.Do(func() {
		h.mu.Lock()
		h.closed = true
		activePeers := make([]*activePeer, 0, len(h.active))
		for k, p := range h.active {
			activePeers = append(activePeers, p)
			delete(h.active, k)
		}
		pendingPeers := make([]*pendingEntry, 0, len(h.pending))
		for k, pe := range h.pending {
			if pe.timer != nil {
				pe.timer.Stop()
			}
			pendingPeers = append(pendingPeers, pe)
			delete(h.pending, k)
		}
		crypto.WipeBytes(h.roomID)
		crypto.WipeBytes(h.knockHash)
		h.seq.wipe()
		h.mu.Unlock()

		var closedBytes []byte
		if !silent {
			if reason == "" {
				reason = "Host closed the room"
			}
			closedBytes, _ = json.Marshal(ClosedPayload{Reason: reason})
		}

		for _, p := range activePeers {
			if !silent && len(closedBytes) > 0 {
				_ = p.sess.SetDeadline(time.Now().Add(1500 * time.Millisecond))
				_ = p.sess.SendFrame(protocol.MsgTypeRoomClosed, closedBytes)
			}
			p.closeSend()
			_ = p.sess.Close()
		}
		for _, pe := range pendingPeers {
			if !silent {
				_ = pe.sess.SetDeadline(time.Now().Add(1500 * time.Millisecond))
				_ = protocol.SendSessionDecision(pe.sess, false, reason)
			}
			_ = pe.sess.Close()
		}

		close(h.events)
	})
}
