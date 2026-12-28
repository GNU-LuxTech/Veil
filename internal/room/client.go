// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package room

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/protocol"
)

// ClientEventKind classifies events delivered to a Guest's TUI.
type ClientEventKind int

const (
	ClientEventRoster ClientEventKind = iota
	ClientEventChat
	ClientEventTamper
	ClientEventClosed
)

// ClientEvent carries verified room updates, chat messages, or tamper warnings to the Guest TUI.
type ClientEvent struct {
	Kind          ClientEventKind
	RosterEvent   RosterEventType
	SubjectID     string
	SubjectPub    ed25519.PublicKey
	SubjectPubB64 string
	Reason        string
	Roster        []Member
	Env           *ChatEnvelope
	AuthorID      string
	AuthorPubB64  string
	Text          string
}

// Client manages a Guest's authenticated, verified Ephemeral Group Room session.
type Client struct {
	sess     *protocol.SessionConn
	myPriv   ed25519.PrivateKey
	myPub    ed25519.PublicKey
	hostPub  ed25519.PublicKey
	hostID   string
	roomID   []byte
	maxPeers int
	epoch    uint64

	mu            sync.Mutex
	closed        bool
	mySeq         uint64
	lastRosterSeq uint64
	roster        []Member
	activeSet     map[string]Member // keyed by raw 32-byte pubkey string
	seq           *seqTracker

	events    chan ClientEvent
	closeOnce sync.Once
}

// Join performs the guest-side knock (when knockPasscode is non-empty), waits for Host admission
// (MsgTypeRoomWelcome or rejection via MsgTypeSessionControl), verifies the Host-signed roster,
// and launches the background verified reader loop.
func Join(
	sess *protocol.SessionConn,
	myPriv ed25519.PrivateKey,
	hostPub ed25519.PublicKey,
	knockRequired bool,
	knockPasscode []byte,
	coverMin, coverMax time.Duration,
) (*Client, error) {
	defer crypto.WipeBytes(knockPasscode)

	if sess == nil || len(myPriv) != ed25519.PrivateKeySize || len(hostPub) != ed25519.PublicKeySize {
		return nil, errors.New("invalid room join parameters")
	}

	if knockRequired {
		token := HashKnockPasscode(knockPasscode)
		if len(token) == 0 {
			return nil, errors.New("room passcode cannot be empty")
		}
		payload, err := json.Marshal(KnockPayload{Token: token})
		crypto.WipeBytes(token)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal knock payload: %w", err)
		}
		if err := sess.SendFrame(protocol.MsgTypeRoomKnock, payload); err != nil {
			return nil, fmt.Errorf("failed to send room knock: %w", err)
		}
	}

	// Wait for Host admission (Welcome) or rejection (SessionControl).
	var welcome WelcomePayload
	for {
		mt, payload, err := sess.ReadFrame()
		if err != nil {
			return nil, fmt.Errorf("disconnected while waiting for room admission: %w", err)
		}
		if mt == protocol.MsgTypeDummy {
			continue
		}
		if mt == protocol.MsgTypeSessionControl {
			var dec protocol.SessionDecision
			if uErr := json.Unmarshal(payload, &dec); uErr == nil && dec.Reason != "" {
				return nil, errors.New(dec.Reason)
			}
			return nil, errors.New("room join rejected by host")
		}
		if mt == protocol.MsgTypeRoomClosed {
			var cp ClosedPayload
			if uErr := json.Unmarshal(payload, &cp); uErr == nil && cp.Reason != "" {
				return nil, errors.New(cp.Reason)
			}
			return nil, errors.New("host closed the room")
		}
		if mt != protocol.MsgTypeRoomWelcome {
			return nil, fmt.Errorf("unexpected frame 0x%02x while waiting for room welcome", mt)
		}
		if err := json.Unmarshal(payload, &welcome); err != nil {
			return nil, fmt.Errorf("invalid room welcome payload: %w", err)
		}
		break
	}

	// Cryptographically verify Welcome against the Host Ed25519 key established during handshake.
	if len(welcome.RoomID) != RoomIDSize {
		return nil, errors.New("invalid room ID in welcome")
	}
	if !bytes.Equal(welcome.HostPub, hostPub) {
		return nil, errors.New("welcome host key does not match authenticated peer")
	}
	if err := VerifyRoster(welcome.Roster, hostPub, welcome.RoomID); err != nil {
		return nil, fmt.Errorf("invalid host roster signature in welcome: %w", err)
	}

	myPub := append(ed25519.PublicKey(nil), myPriv.Public().(ed25519.PublicKey)...)
	activeSet := make(map[string]Member, len(welcome.Roster.Members))
	foundSelf := false
	for _, m := range welcome.Roster.Members {
		activeSet[string(m.PubKey)] = m
		if bytes.Equal(m.PubKey, myPub) && m.JoinEpoch == welcome.JoinEpoch {
			foundSelf = true
		}
	}
	if !foundSelf {
		return nil, errors.New("welcome roster does not include local identity at assigned join epoch")
	}

	c := &Client{
		sess:          sess,
		myPriv:        myPriv,
		myPub:         myPub,
		hostPub:       append(ed25519.PublicKey(nil), hostPub...),
		hostID:        OnionIDFromPub(hostPub),
		roomID:        append([]byte(nil), welcome.RoomID...),
		maxPeers:      ClampMaxPeers(welcome.MaxPeers),
		epoch:         welcome.JoinEpoch,
		lastRosterSeq: welcome.Roster.RosterSeq,
		roster:        cloneMembers(welcome.Roster.Members),
		activeSet:     activeSet,
		seq:           newSeqTracker(),
		events:        make(chan ClientEvent, 128),
	}

	if coverMin > 0 && coverMax >= coverMin {
		sess.StartCoverTraffic(coverMin, coverMax)
	}
	go c.readLoop()
	return c, nil
}

// Events returns the read-only channel of verified room events for the Guest UI.
func (c *Client) Events() <-chan ClientEvent {
	return c.events
}

// Roster returns a snapshot copy of the currently verified active room members.
func (c *Client) Roster() []Member {
	c.mu.Lock()
	defer c.mu.Unlock()
	return cloneMembers(c.roster)
}

// MemberCount returns the active participant count.
func (c *Client) MemberCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.roster)
}

// MaxPeers returns the room capacity announced by the Host.
func (c *Client) MaxPeers() int {
	return c.maxPeers
}

// HostID returns the Host's 56-char Tor v3 onion ID.
func (c *Client) HostID() string {
	return c.hostID
}

// HostPub returns a copy of the Host's verified Ed25519 public key.
func (c *Client) HostPub() ed25519.PublicKey {
	return append(ed25519.PublicKey(nil), c.hostPub...)
}

// RoomID returns a copy of the 32-byte room ID.
func (c *Client) RoomID() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.roomID...)
}

// SendMessage signs a chat message with the Guest's Ed25519 key and sends it to the Host for fan-out.
func (c *Client) SendMessage(body string) (*ChatEnvelope, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("room client is closed")
	}
	c.mySeq++
	seq := c.mySeq
	env, err := SignChat(c.myPriv, c.roomID, c.epoch, seq, body)
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	if err := c.sess.SendFrame(protocol.MsgTypeRoomChat, payload); err != nil {
		return nil, err
	}
	return env, nil
}

func (c *Client) emit(ev ClientEvent) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return
	}
	select {
	case c.events <- ev:
	default:
	}
}

func (c *Client) readLoop() {
	for {
		mt, payload, err := c.sess.ReadFrame()
		if err != nil {
			if errors.Is(err, protocol.ErrFrameTampered) {
				c.emit(ClientEvent{
					Kind: ClientEventTamper,
					Text: "[Decryption failed — tampering detected?]",
				})
				continue
			}
			c.sess.StopCoverTraffic()
			c.emit(ClientEvent{
				Kind:   ClientEventClosed,
				Reason: "Host closed the room",
			})
			c.Close()
			return
		}

		switch mt {
		case protocol.MsgTypeDummy:
			continue

		case protocol.MsgTypeRoomRoster:
			c.handleRosterUpdate(payload)

		case protocol.MsgTypeRoomChat:
			c.handleIncomingChat(payload)

		case protocol.MsgTypeRoomClosed:
			reason := "Host closed the room"
			var cp ClosedPayload
			if json.Unmarshal(payload, &cp) == nil && cp.Reason != "" {
				reason = cp.Reason
			}
			c.sess.StopCoverTraffic()
			c.emit(ClientEvent{
				Kind:   ClientEventClosed,
				Reason: reason,
			})
			c.Close()
			return
		}
	}
}

func (c *Client) handleRosterUpdate(payload []byte) {
	var upd RosterUpdate
	if err := json.Unmarshal(payload, &upd); err != nil {
		c.emit(ClientEvent{
			Kind: ClientEventTamper,
			Text: "⚠ TAMPER ALERT: malformed room roster update from host!",
		})
		return
	}

	c.mu.Lock()
	if err := VerifyRoster(&upd, c.hostPub, c.roomID); err != nil {
		c.mu.Unlock()
		diag.Warn("guest rejected invalid host roster signature: %v", err)
		c.emit(ClientEvent{
			Kind: ClientEventTamper,
			Text: fmt.Sprintf("⚠ TAMPER ALERT: invalid host signature on roster update (%v)!", err),
		})
		return
	}
	if upd.RosterSeq <= c.lastRosterSeq {
		c.mu.Unlock()
		diag.Warn("guest rejected replayed roster seq=%d (last=%d)", upd.RosterSeq, c.lastRosterSeq)
		c.emit(ClientEvent{
			Kind: ClientEventTamper,
			Text: fmt.Sprintf("⚠ TAMPER ALERT: replayed or out-of-order roster update (seq=%d)!", upd.RosterSeq),
		})
		return
	}

	c.lastRosterSeq = upd.RosterSeq
	c.roster = cloneMembers(upd.Members)
	nextSet := make(map[string]Member, len(upd.Members))
	for _, m := range upd.Members {
		nextSet[string(m.PubKey)] = m
	}
	c.activeSet = nextSet
	rosterCopy := cloneMembers(c.roster)
	c.mu.Unlock()

	subjID := ""
	subjB64 := ""
	if len(upd.SubjectPub) == ed25519.PublicKeySize {
		subjID = OnionIDFromPub(ed25519.PublicKey(upd.SubjectPub))
		subjB64 = base64.StdEncoding.EncodeToString(upd.SubjectPub)
	}
	c.emit(ClientEvent{
		Kind:          ClientEventRoster,
		RosterEvent:   upd.Event,
		SubjectID:     subjID,
		SubjectPub:    append(ed25519.PublicKey(nil), upd.SubjectPub...),
		SubjectPubB64: subjB64,
		Reason:        upd.Reason,
		Roster:        rosterCopy,
	})
}

func (c *Client) handleIncomingChat(payload []byte) {
	var env ChatEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		c.emit(ClientEvent{
			Kind: ClientEventTamper,
			Text: "⚠ TAMPER ALERT: malformed room message envelope!",
		})
		return
	}

	c.mu.Lock()
	if err := VerifyChat(&env, c.roomID); err != nil {
		c.mu.Unlock()
		diag.Warn("guest rejected tampered room message: %v", err)
		c.emit(ClientEvent{
			Kind: ClientEventTamper,
			Text: fmt.Sprintf("⚠ TAMPER ALERT: Ed25519 author signature verification FAILED (%v) — message rejected!", err),
		})
		return
	}
	member, inRoster := c.activeSet[string(env.AuthorPub)]
	if !inRoster || member.JoinEpoch != env.JoinEpoch {
		c.mu.Unlock()
		diag.Warn("guest rejected room message from non-active roster member or wrong epoch")
		c.emit(ClientEvent{
			Kind: ClientEventTamper,
			Text: "⚠ TAMPER ALERT: received message from a key/epoch not in the verified active roster!",
		})
		return
	}
	if !c.seq.accept(env.AuthorPub, env.JoinEpoch, env.Seq) {
		c.mu.Unlock()
		diag.Warn("guest rejected replayed/reordered room message seq=%d", env.Seq)
		c.emit(ClientEvent{
			Kind: ClientEventTamper,
			Text: fmt.Sprintf("⚠ TAMPER ALERT: replayed or reordered message detected (seq=%d) — message rejected!", env.Seq),
		})
		return
	}
	c.mu.Unlock()

	authorID := OnionIDFromPub(ed25519.PublicKey(env.AuthorPub))
	c.emit(ClientEvent{
		Kind:         ClientEventChat,
		Env:          &env,
		AuthorID:     authorID,
		AuthorPubB64: base64.StdEncoding.EncodeToString(env.AuthorPub),
	})
}

// Close tears down the guest connection and wipes in-memory room state.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		crypto.WipeBytes(c.roomID)
		c.seq.wipe()
		for k := range c.activeSet {
			delete(c.activeSet, k)
		}
		c.roster = nil
		c.mu.Unlock()

		_ = c.sess.Close()
		close(c.events)
	})
}

func cloneMembers(in []Member) []Member {
	out := make([]Member, len(in))
	for i, m := range in {
		out[i] = Member{
			PubKey:    append([]byte(nil), m.PubKey...),
			JoinEpoch: m.JoinEpoch,
			IsHost:    m.IsHost,
		}
	}
	return out
}
