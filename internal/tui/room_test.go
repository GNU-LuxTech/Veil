// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/protocol"
	"github.com/GNU-LuxTech/Veil/internal/room"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestHostRoomOptionsModalAndRowBudget(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// Select "Host a Room (Lobby)" from Main Menu.
	found := false
	for idx, item := range m.list.Items() {
		if mi, ok := item.(menuItem); ok && mi == "Host a Room (Lobby)" {
			m.list.Select(idx)
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Host a Room (Lobby) missing from Main Menu")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateSessionOptions || !m.roomMode || !m.roomIsHost {
		t.Fatalf("expected StateSessionOptions in Host Room mode, got state=%v room=%v host=%v", m.state, m.roomMode, m.roomIsHost)
	}

	// Tab to Max Participants row (focus=1), adjust 8 -> 6 via Left arrow.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = updated.(uiModel)
	if m.roomMaxPeers != 6 {
		t.Fatalf("expected roomMaxPeers=6, got %d", m.roomMaxPeers)
	}

	// Tab to optional passcode input (focus=2) and type a knock passcode.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	if m.roomOptFocus != 2 || !m.roomPassInput.Focused() {
		t.Fatalf("expected focus on roomPassInput")
	}
	m.roomPassInput.SetValue("secret-lobby")

	// Verify exact row budgets across standard viewports.
	for _, size := range [][2]int{{80, 24}, {100, 28}, {120, 34}} {
		w, h := size[0], size[1]
		updated, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		m = updated.(uiModel)
		view := m.View()
		if rows := strings.Count(view, "\n") + 1; rows != h {
			t.Fatalf("Host Room Options (%dx%d) rendered %d rows, want exact %d", w, h, rows, h)
		}
		for _, want := range []string{"Host Room Options", "6 peers", "Room Passcode"} {
			if !strings.Contains(view, want) {
				t.Fatalf("Host Room Options (%dx%d) missing %q:\n%s", w, h, want, view)
			}
		}
	}

	// Enter launches room session and captures roomPassBuf while clearing the textinput.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateLoading || cmd == nil {
		t.Fatalf("expected StateLoading after Enter on Host Room Options")
	}
	if string(m.roomPassBuf) != "secret-lobby" || m.roomPassInput.Value() != "" {
		t.Fatalf("expected roomPassBuf='secret-lobby' and input cleared, got buf=%q val=%q", string(m.roomPassBuf), m.roomPassInput.Value())
	}
}

func TestRoomKnockCardRenderValidationAndCancel(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	m.peerAddress = "hostonion1234567890"
	m.roomMode = true
	m.roomIsHost = false
	m.roomKnockRequired = true
	m.state = StateRoomKnock
	m.roomPassInput.Focus()

	for _, size := range [][2]int{{80, 24}, {100, 28}, {120, 34}} {
		w, h := size[0], size[1]
		updated, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		m = updated.(uiModel)
		view := m.View()
		if rows := strings.Count(view, "\n") + 1; rows != h {
			t.Fatalf("StateRoomKnock (%dx%d) rendered %d rows, want exact %d", w, h, rows, h)
		}
		for _, want := range []string{"Room Passcode", "LOCKED LOBBY", "NO WARRANTY"} {
			if !strings.Contains(view, want) {
				t.Fatalf("StateRoomKnock (%dx%d) missing %q:\n%s", w, h, want, view)
			}
		}
	}

	// Empty Enter shows inline validation error and stays in StateRoomKnock.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateRoomKnock || m.roomKnockErr == "" {
		t.Fatalf("expected inline error on empty knock passcode")
	}

	// Esc cancels cleanly back to Main Menu and clears roomMode flags.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(uiModel)
	if m.state != StateMainMenu || m.roomMode || m.roomIsHost {
		t.Fatalf("expected Esc on StateRoomKnock to return to StateMainMenu with roomMode cleared, got state=%v room=%v host=%v",
			m.state, m.roomMode, m.roomIsHost)
	}
}

func TestRoomChatExactRowBudgetAt80x24(t *testing.T) {
	for _, drawerOpen := range []bool{false, true} {
		for _, isHost := range []bool{true, false} {
			m := initialModel(map[string]vault.Contact{}, false)
			m.roomMode = true
			m.roomIsHost = isHost
			m.roomMaxPeers = 8
			m.roomLocked = true
			m.roomPendingCount = 3
			m.peerAddress = "xergprunqc72ab34cd56ef78gh90ij12kl34mn56op78qr90stuvn57a"
			m.peerNick = "Alice"
			m.peerVerified = true
			m.showVerboseDrawer = drawerOpen
			m.enterChatReset()
			updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			m = updated.(uiModel)

			view := m.View()
			if rows := strings.Count(view, "\n") + 1; rows != 24 {
				t.Fatalf("Room StateChat (isHost=%v drawer=%v 80x24) rendered %d rows, want exact 24:\n%s",
					isHost, drawerOpen, rows, view)
			}
			if !strings.Contains(view, "ROOM (") {
				t.Fatalf("Room StateChat (isHost=%v) missing ROOM header:\n%s", isHost, view)
			}
		}
	}
}

func TestRoomTUICommandsModerationVerificationAndPanicWipe(t *testing.T) {
	withTempVeilDir(t)

	hostPub, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	alicePub, alicePriv, _ := ed25519.GenerateKey(rand.Reader)
	bobPub, bobPriv, _ := ed25519.GenerateKey(rand.Reader)

	hub, err := room.NewHub(room.HubConfig{
		HostIdentity: hostPriv,
		MaxPeers:     4,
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

	// Host UI model in StateChat hosting the room.
	hostM := initialModel(map[string]vault.Contact{}, false)
	hostM.rootKey = bytes.Repeat([]byte{0x33}, vault.KeySize)
	hostM.myIdentity = hostPriv
	hostM.roomMode = true
	hostM.roomIsHost = true
	hostM.roomHub = hub
	hostM.roomMaxPeers = 4
	hostM.roomRoster = hub.Roster()
	hostM.enterChatReset()
	updated, _ := hostM.Update(tea.WindowSizeMsg{Width: 110, Height: 28})
	hostM = updated.(uiModel)

	runCmd := func(m uiModel, cmd string) uiModel {
		m.textarea.SetValue(cmd)
		u, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		return u.(uiModel)
	}

	// Dial Alice and Bob into the lobby.
	dialGuest := func(priv ed25519.PrivateKey) (<-chan *room.Client, <-chan error) {
		cCh := make(chan *room.Client, 1)
		eCh := make(chan error, 1)
		go func() {
			conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
			if err != nil {
				eCh <- err
				return
			}
			hs, err := protocol.PerformHandshake(conn, false, priv)
			if err != nil {
				_ = conn.Close()
				eCh <- err
				return
			}
			if _, err := protocol.ReadSessionHello(hs.Session); err != nil {
				_ = hs.Session.Close()
				eCh <- err
				return
			}
			c, err := room.Join(hs.Session, priv, hostPub, false, nil, 0, 0)
			if err != nil {
				_ = hs.Session.Close()
				eCh <- err
				return
			}
			cCh <- c
		}()
		return cCh, eCh
	}

	aliceCh, aliceErr := dialGuest(alicePriv)
	ev1 := <-hub.Events()
	hostM.handleHubEvent(ev1)
	if hostM.roomPendingCount != 1 {
		t.Fatalf("expected 1 pending request, got %d", hostM.roomPendingCount)
	}
	if !strings.Contains(hostM.View(), "1 PENDING") {
		t.Fatalf("expected pending badge in Host Chat Box header:\n%s", hostM.View())
	}

	// /who displays pending lobby request and active Host roster.
	hostM = runCmd(hostM, "/who")
	if !strings.Contains(strings.Join(hostM.messages, "\n"), "Pending Lobby Requests (1)") {
		t.Fatalf("/who did not list pending lobby request")
	}

	// /admit Alice by onion prefix.
	aliceID := room.OnionIDFromPub(alicePub)
	hostM = runCmd(hostM, "/admit "+aliceID[:8])
	evJoined := <-hub.Events()
	hostM.handleHubEvent(evJoined)

	var aliceClient *room.Client
	select {
	case err := <-aliceErr:
		t.Fatalf("Alice join failed: %v", err)
	case aliceClient = <-aliceCh:
		defer aliceClient.Close()
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for Alice client")
	}

	// Dial Bob, then admit Bob too so Alice can inspect Bob's VEIL-ID-FP-v1 identity fingerprint.
	bobCh, bobErr := dialGuest(bobPriv)
	evBobReq := <-hub.Events()
	hostM.handleHubEvent(evBobReq)
	hostM = runCmd(hostM, "/admit all")
	evBobJoin := <-hub.Events()
	hostM.handleHubEvent(evBobJoin)

	var bobClient *room.Client
	select {
	case err := <-bobErr:
		t.Fatalf("Bob join failed: %v", err)
	case bobClient = <-bobCh:
		defer bobClient.Close()
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for Bob client")
	}
	// Consume Alice's RosterJoined event for Bob.
	aliceRosterEv := <-aliceClient.Events()

	// Build Alice's Guest TUI model and verify guest-to-guest /add, /sas <bob>, and /send guard.
	guestM := initialModel(map[string]vault.Contact{}, false)
	guestM.rootKey = bytes.Repeat([]byte{0x44}, vault.KeySize)
	guestM.myIdentity = alicePriv
	guestM.peerAddress = room.OnionIDFromPub(hostPub)
	guestM.roomMode = true
	guestM.roomIsHost = false
	guestM.roomClient = aliceClient
	guestM.roomHostPub = hostPub
	guestM.roomRoster = aliceRosterEv.Roster
	guestM.enterChatReset()
	updated, _ = guestM.Update(tea.WindowSizeMsg{Width: 110, Height: 28})
	guestM = updated.(uiModel)

	// /send in room shows friendly Option A guard.
	guestM = runCmd(guestM, "/send ./secret.txt")
	if !strings.Contains(strings.Join(guestM.messages, "\n"), "File transfers in group rooms coming soon") {
		t.Fatalf("expected Option A /send guard notice in room mode")
	}

	// /add <bob-prefix> Bob pins Bob's Ed25519 key in encrypted contacts.json.
	bobID := room.OnionIDFromPub(bobPub)
	guestM = runCmd(guestM, "/add "+bobID[:8]+" Bob")
	savedBob := vault.LookupContact(guestM.contacts, bobID)
	if savedBob == nil || savedBob.Name != "Bob" || savedBob.PubKey != roomPubB64(bobPub) {
		t.Fatalf("expected Bob pinned in guest contacts, got %+v", savedBob)
	}

	// /sas Bob opens VEIL-ID-FP-v1 identity fingerprint modal and confirms Verified=true.
	guestM = runCmd(guestM, "/sas Bob")
	if !guestM.showSASModal || !guestM.sasTargetIsIdentityFP {
		t.Fatalf("expected guest-to-guest identity fingerprint modal")
	}
	if !strings.Contains(guestM.View(), "VEIL-ID-FP-v1") {
		t.Fatalf("expected VEIL-ID-FP-v1 header in guest-to-guest SAS modal")
	}
	updated, _ = guestM.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	guestM = updated.(uiModel)
	if !guestM.contacts["bob"].Verified {
		t.Fatalf("expected Bob marked Verified=true after confirming VEIL-ID-FP-v1 modal")
	}

	// Host tests /lock, /unlock, /kick Bob, and /panic evaporation.
	hostM = runCmd(hostM, "/lock")
	if !hostM.roomLocked || !hub.IsLocked() || !strings.Contains(hostM.View(), "[LOCKED]") {
		t.Fatalf("expected room locked with [LOCKED] header badge")
	}
	hostM = runCmd(hostM, "/unlock")
	if hostM.roomLocked || hub.IsLocked() {
		t.Fatalf("expected room unlocked after /unlock")
	}

	hostM = runCmd(hostM, "/kick "+bobID[:8])
	evKick := <-hub.Events()
	hostM.handleHubEvent(evKick)
	if len(hostM.roomRoster) != 2 {
		t.Fatalf("expected 2 members left after kicking Bob, got %d", len(hostM.roomRoster))
	}

	// Host /panic wipes Hub RAM and closes remaining guests cleanly.
	var panicBuf bytes.Buffer
	prevExit, prevOut, prevClip := panicExitFunc, panicOut, panicClearClipboardFunc
	panicExitFunc = func(int) {}
	panicOut = &panicBuf
	panicClearClipboardFunc = func() error { return nil }
	t.Cleanup(func() {
		panicExitFunc, panicOut, panicClearClipboardFunc = prevExit, prevOut, prevClip
	})

	executePanic(&hostM)
	if hostM.roomHub != nil || hostM.roomMode || len(hostM.roomRoster) != 0 {
		t.Fatalf("expected executePanic to close and wipe roomHub state")
	}
}
