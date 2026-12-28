// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package room

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/protocol"
)

func mustGenIdentity(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519.GenerateKey failed: %v", err)
	}
	return pub, priv
}

func dialAndJoinRoom(t *testing.T, addr string, guestPriv ed25519.PrivateKey, hostPub ed25519.PublicKey, passcode string) (*Client, error) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return nil, err
	}
	hs, err := protocol.PerformHandshake(conn, false, guestPriv)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	hello, err := protocol.ReadSessionHello(hs.Session)
	if err != nil {
		_ = hs.Session.Close()
		return nil, err
	}
	if hello.Mode != protocol.ModeRoom {
		_ = hs.Session.Close()
		return nil, errors.New("expected ModeRoom")
	}
	var passBytes []byte
	if passcode != "" {
		passBytes = []byte(passcode)
	}
	client, err := Join(hs.Session, guestPriv, hostPub, hello.KnockRequired, passBytes, 0, 0)
	if err != nil {
		_ = hs.Session.Close()
		return nil, err
	}
	return client, nil
}

func waitHubEvent(t *testing.T, h *Hub, want HubEventKind) HubEvent {
	t.Helper()
	deadline := time.After(4 * time.Second)
	for {
		select {
		case ev, ok := <-h.Events():
			if !ok {
				t.Fatalf("hub events closed while waiting for %v", want)
			}
			if ev.Kind == want {
				return ev
			}
		case <-deadline:
			t.Fatalf("timed out waiting for HubEvent %v", want)
		}
	}
}

func waitClientEvent(t *testing.T, c *Client, want ClientEventKind) ClientEvent {
	t.Helper()
	deadline := time.After(4 * time.Second)
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				t.Fatalf("client events closed while waiting for %v", want)
			}
			if ev.Kind == want {
				return ev
			}
		case <-deadline:
			t.Fatalf("timed out waiting for ClientEvent %v", want)
		}
	}
}

func TestRoomMultiPeerFanOutKnockAdmitKickAndEvaporate(t *testing.T) {
	hostPub, hostPriv := mustGenIdentity(t)
	alicePub, alicePriv := mustGenIdentity(t)
	bobPub, bobPriv := mustGenIdentity(t)
	_, intruderPriv := mustGenIdentity(t)

	hub, err := NewHub(HubConfig{
		HostIdentity: hostPriv,
		MaxPeers:     3, // Host + Alice + Bob
		Passcode:     []byte("opsec-knock-42"),
	})
	if err != nil {
		t.Fatalf("NewHub failed: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()
	go hub.Serve(ln)
	defer hub.Close("test cleanup", true)

	// 1. Intruder with wrong knock passcode is rejected silently without creating a lobby request.
	if c, err := dialAndJoinRoom(t, ln.Addr().String(), intruderPriv, hostPub, "wrong-pass"); err == nil {
		c.Close()
		t.Fatalf("expected intruder with wrong knock passcode to be rejected")
	} else if !strings.Contains(err.Error(), "passcode") {
		t.Fatalf("expected passcode rejection error, got %v", err)
	}
	if hub.PendingCount() != 0 {
		t.Fatalf("wrong passcode should not enqueue lobby request; got pending=%d", hub.PendingCount())
	}

	// 2. Alice dials with valid passcode -> enters lobby -> Host admits Alice.
	aliceDone := make(chan *Client, 1)
	aliceErr := make(chan error, 1)
	go func() {
		c, err := dialAndJoinRoom(t, ln.Addr().String(), alicePriv, hostPub, "opsec-knock-42")
		if err != nil {
			aliceErr <- err
			return
		}
		aliceDone <- c
	}()

	reqA := waitHubEvent(t, hub, HubEventJoinRequest)
	if reqA.PeerAddress != OnionIDFromPub(alicePub) {
		t.Fatalf("join request onion = %s, want %s", reqA.PeerAddress, OnionIDFromPub(alicePub))
	}
	if _, err := hub.Admit(reqA.PeerAddress[:8], nil); err != nil {
		t.Fatalf("Admit Alice failed: %v", err)
	}
	var alice *Client
	select {
	case err := <-aliceErr:
		t.Fatalf("Alice join failed: %v", err)
	case alice = <-aliceDone:
		defer alice.Close()
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for Alice welcome")
	}

	// 3. Bob dials with valid passcode -> Host admits Bob; Alice receives signed RosterJoined.
	bobDone := make(chan *Client, 1)
	bobErr := make(chan error, 1)
	go func() {
		c, err := dialAndJoinRoom(t, ln.Addr().String(), bobPriv, hostPub, "opsec-knock-42")
		if err != nil {
			bobErr <- err
			return
		}
		bobDone <- c
	}()

	reqB := waitHubEvent(t, hub, HubEventJoinRequest)
	if reqB.PeerAddress != OnionIDFromPub(bobPub) {
		t.Fatalf("join request B onion = %s, want %s", reqB.PeerAddress, OnionIDFromPub(bobPub))
	}
	if _, err := hub.Admit("all", nil); err != nil {
		t.Fatalf("Admit all (Bob) failed: %v", err)
	}
	var bob *Client
	select {
	case err := <-bobErr:
		t.Fatalf("Bob join failed: %v", err)
	case bob = <-bobDone:
		defer bob.Close()
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for Bob welcome")
	}

	rosterEv := waitClientEvent(t, alice, ClientEventRoster)
	if rosterEv.RosterEvent != RosterJoined || len(rosterEv.Roster) != 3 {
		t.Fatalf("Alice roster update = (%v, len=%d), want RosterJoined/3", rosterEv.RosterEvent, len(rosterEv.Roster))
	}

	// 4. Room is now at capacity (3/3): extra caller gets immediate ErrRoomFull (VEIL-FULL-v1).
	_, extraPriv := mustGenIdentity(t)
	if c, err := dialAndJoinRoom(t, ln.Addr().String(), extraPriv, hostPub, "opsec-knock-42"); !errors.Is(err, protocol.ErrRoomFull) {
		if c != nil {
			c.Close()
		}
		t.Fatalf("expected ErrRoomFull at 3/3 capacity, got %v", err)
	}

	// 5. Alice sends an author-signed message -> Host and Bob both receive & verify it.
	if _, err := alice.SendMessage("hello war room from Alice"); err != nil {
		t.Fatalf("Alice SendMessage failed: %v", err)
	}
	hostMsg := waitHubEvent(t, hub, HubEventChatMessage)
	if hostMsg.Env.Body != "hello war room from Alice" || hostMsg.PeerAddress != OnionIDFromPub(alicePub) {
		t.Fatalf("Host received unexpected message: %+v", hostMsg)
	}
	bobMsg := waitClientEvent(t, bob, ClientEventChat)
	if bobMsg.Env.Body != "hello war room from Alice" || bobMsg.AuthorID != OnionIDFromPub(alicePub) {
		t.Fatalf("Bob received unexpected message: %+v", bobMsg)
	}

	// 6. Host sends a signed message -> Alice and Bob both verify it.
	if _, err := hub.SendHostMessage("welcome everyone"); err != nil {
		t.Fatalf("SendHostMessage failed: %v", err)
	}
	if ev := waitClientEvent(t, alice, ClientEventChat); ev.Env.Body != "welcome everyone" || ev.AuthorID != OnionIDFromPub(hostPub) {
		t.Fatalf("Alice got wrong host message: %+v", ev)
	}
	if ev := waitClientEvent(t, bob, ClientEventChat); ev.Env.Body != "welcome everyone" || ev.AuthorID != OnionIDFromPub(hostPub) {
		t.Fatalf("Bob got wrong host message: %+v", ev)
	}

	// 7. Host kicks Bob -> Bob disconnects with kick notice, Alice receives signed RosterKicked.
	if _, err := hub.Kick(OnionIDFromPub(bobPub)[:8], nil); err != nil {
		t.Fatalf("Kick Bob failed: %v", err)
	}
	bobClosed := waitClientEvent(t, bob, ClientEventClosed)
	if !strings.Contains(strings.ToLower(bobClosed.Reason), "kicked") {
		t.Fatalf("expected kicked reason for Bob, got %q", bobClosed.Reason)
	}
	aliceKickRoster := waitClientEvent(t, alice, ClientEventRoster)
	if aliceKickRoster.RosterEvent != RosterKicked || len(aliceKickRoster.Roster) != 2 {
		t.Fatalf("Alice expected RosterKicked/2, got %v/%d", aliceKickRoster.RosterEvent, len(aliceKickRoster.Roster))
	}

	// 8. Bob rejoins with a new JoinEpoch and sends seq=1 -> Alice accepts cleanly (no false replay!).
	bobRejoinDone := make(chan *Client, 1)
	go func() {
		c, err := dialAndJoinRoom(t, ln.Addr().String(), bobPriv, hostPub, "opsec-knock-42")
		if err == nil {
			bobRejoinDone <- c
		}
	}()
	reqB2 := waitHubEvent(t, hub, HubEventJoinRequest)
	if _, err := hub.Admit(reqB2.PeerAddress[:8], nil); err != nil {
		t.Fatalf("re-admit Bob failed: %v", err)
	}
	bob2 := <-bobRejoinDone
	defer bob2.Close()
	_ = waitClientEvent(t, alice, ClientEventRoster)

	if _, err := bob2.SendMessage("back after rejoin"); err != nil {
		t.Fatalf("Bob2 SendMessage failed: %v", err)
	}
	if ev := waitClientEvent(t, alice, ClientEventChat); ev.Env.Body != "back after rejoin" {
		t.Fatalf("Alice failed accepting Bob's post-rejoin message: %+v", ev)
	}

	// 9. Host closes room (/panic or exit) -> remaining guests evaporate cleanly.
	hub.Close("Host closed the room", false)
	evA := waitClientEvent(t, alice, ClientEventClosed)
	evB2 := waitClientEvent(t, bob2, ClientEventClosed)
	if evA.Reason == "" || evB2.Reason == "" {
		t.Fatalf("expected non-empty room close notices: alice=%q bob=%q", evA.Reason, evB2.Reason)
	}
}

func TestAdversarialHostForgeryAndReplayDetectedByGuest(t *testing.T) {
	hostPub, hostPriv := mustGenIdentity(t)
	alicePub, alicePriv := mustGenIdentity(t)
	bobPub, bobPriv := mustGenIdentity(t)

	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	sResCh := make(chan *protocol.HandshakeResult, 1)
	go func() {
		res, _ := protocol.PerformHandshake(sConn, true, hostPriv)
		sResCh <- res
	}()
	cRes, err := protocol.PerformHandshake(cConn, false, bobPriv)
	if err != nil {
		t.Fatalf("Bob handshake failed: %v", err)
	}
	sRes := <-sResCh
	if sRes == nil {
		t.Fatalf("Host handshake failed")
	}

	roomID := make([]byte, RoomIDSize)
	_, _ = rand.Read(roomID)
	members := []Member{
		{PubKey: hostPub, JoinEpoch: 0, IsHost: true},
		{PubKey: alicePub, JoinEpoch: 1},
		{PubKey: bobPub, JoinEpoch: 2},
	}
	welcomeUpd := &RosterUpdate{
		RoomID:     roomID,
		RosterSeq:  2,
		Event:      RosterWelcome,
		SubjectPub: bobPub,
		Members:    members,
	}
	if err := SignRoster(hostPriv, welcomeUpd); err != nil {
		t.Fatalf("SignRoster failed: %v", err)
	}
	welcomeBytes, _ := json.Marshal(WelcomePayload{
		RoomID:    roomID,
		HostPub:   hostPub,
		MaxPeers:  4,
		JoinEpoch: 2,
		Roster:    welcomeUpd,
	})

	go func() {
		_ = sRes.Session.SendFrame(protocol.MsgTypeRoomWelcome, welcomeBytes)
	}()

	bob, err := Join(cRes.Session, bobPriv, hostPub, false, nil, 0, 0)
	if err != nil {
		t.Fatalf("Bob Join failed: %v", err)
	}
	defer bob.Close()

	// 1. Legitimate Alice message (seq=1) passes cleanly.
	aliceEnv, err := SignChat(alicePriv, roomID, 1, 1, "original alice text")
	if err != nil {
		t.Fatalf("SignChat failed: %v", err)
	}
	legitBytes, _ := json.Marshal(aliceEnv)
	if err := sRes.Session.SendFrame(protocol.MsgTypeRoomChat, legitBytes); err != nil {
		t.Fatalf("send legit chat failed: %v", err)
	}
	ev := waitClientEvent(t, bob, ClientEventChat)
	if ev.Env.Body != "original alice text" {
		t.Fatalf("expected original alice text, got %q", ev.Env.Body)
	}

	// 2. Malicious Host modifies 1 byte of Alice's message body -> Bob MUST raise ClientEventTamper!
	tamperedEnv := *aliceEnv
	tamperedEnv.Seq = 2
	tamperedEnv.Body = "forged by host!"
	tamperedBytes, _ := json.Marshal(&tamperedEnv)
	if err := sRes.Session.SendFrame(protocol.MsgTypeRoomChat, tamperedBytes); err != nil {
		t.Fatalf("send tampered chat failed: %v", err)
	}
	tamperEv := waitClientEvent(t, bob, ClientEventTamper)
	if !strings.Contains(tamperEv.Text, "signature verification FAILED") {
		t.Fatalf("expected signature failure tamper alert, got %q", tamperEv.Text)
	}

	// 3. Malicious Host replays Alice's authentic seq=1 envelope -> Bob MUST raise ClientEventTamper!
	if err := sRes.Session.SendFrame(protocol.MsgTypeRoomChat, legitBytes); err != nil {
		t.Fatalf("send replayed chat failed: %v", err)
	}
	replayEv := waitClientEvent(t, bob, ClientEventTamper)
	if !strings.Contains(replayEv.Text, "replayed") {
		t.Fatalf("expected replay tamper alert, got %q", replayEv.Text)
	}

	// 4. Malicious Host injects message signed by an outsider not in the verified roster -> rejected!
	_, outsiderPriv := mustGenIdentity(t)
	outsiderEnv, _ := SignChat(outsiderPriv, roomID, 3, 1, "i am not in roster")
	outsiderBytes, _ := json.Marshal(outsiderEnv)
	if err := sRes.Session.SendFrame(protocol.MsgTypeRoomChat, outsiderBytes); err != nil {
		t.Fatalf("send outsider chat failed: %v", err)
	}
	nonMemberEv := waitClientEvent(t, bob, ClientEventTamper)
	if !strings.Contains(nonMemberEv.Text, "not in the verified active roster") {
		t.Fatalf("expected non-roster tamper alert, got %q", nonMemberEv.Text)
	}
}

func TestStalledPeerDoesNotFreezeRoomBroadcast(t *testing.T) {
	hostPub, hostPriv := mustGenIdentity(t)
	_, fastPriv := mustGenIdentity(t)
	_, slowPriv := mustGenIdentity(t)

	hub, err := NewHub(HubConfig{
		HostIdentity: hostPriv,
		MaxPeers:     4,
		AutoAcceptFunc: func(string, string) (bool, bool) {
			return true, false
		},
	})
	if err != nil {
		t.Fatalf("NewHub failed: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()
	go hub.Serve(ln)
	defer hub.Close("cleanup", true)

	fast, err := dialAndJoinRoom(t, ln.Addr().String(), fastPriv, hostPub, "")
	if err != nil {
		t.Fatalf("fast guest join failed: %v", err)
	}
	defer fast.Close()

	// Connect a slow peer that completes handshake/hello and never reads another byte.
	slowConn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("slow dial failed: %v", err)
	}
	defer slowConn.Close()
	slowHS, err := protocol.PerformHandshake(slowConn, false, slowPriv)
	if err != nil {
		t.Fatalf("slow handshake failed: %v", err)
	}
	if _, err := protocol.ReadSessionHello(slowHS.Session); err != nil {
		t.Fatalf("slow hello failed: %v", err)
	}
	_ = waitHubEvent(t, hub, HubEventMemberJoined)

	// Send a burst of messages from Host: must complete promptly without blocking on slowConn,
	// and fast guest must receive them cleanly.
	start := time.Now()
	const burst = 10
	for i := 0; i < burst; i++ {
		if _, err := hub.SendHostMessage("burst-msg"); err != nil {
			t.Fatalf("SendHostMessage %d failed: %v", i, err)
		}
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("SendHostMessage blocked on slow peer (%v)", elapsed)
	}

	for i := 0; i < burst; i++ {
		ev := waitClientEvent(t, fast, ClientEventChat)
		if ev.Env.Body != "burst-msg" {
			t.Fatalf("fast guest received unexpected body %q", ev.Env.Body)
		}
	}
}
