// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/room"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// contactNickForOnion returns the saved contact nickname for onionID, or "" if unsaved.
func (m *uiModel) contactNickForOnion(onionID string) string {
	if c := vault.LookupContact(m.contacts, onionID); c != nil {
		return c.Name
	}
	return ""
}

// roomPeerDisplay resolves a room member's display label and TOFU status against local contacts.
func (m *uiModel) roomPeerDisplay(onionID, pubB64 string) (label string, verified bool, mismatch bool) {
	if c := vault.LookupContact(m.contacts, onionID); c != nil {
		if c.PubKey != "" && pubB64 != "" && c.PubKey != pubB64 {
			return c.Name + " [⚠ KEY MISMATCH]", false, true
		}
		if c.Verified {
			return c.Name, true, false
		}
		return c.Name, false, false
	}
	short := strings.TrimSuffix(onionID, ".onion")
	if len(short) > 8 {
		short = short[:8]
	}
	return short, false, false
}

// startHostedRoom boots the Star Hub on the newly created Tor v3 onion service and enters StateChat immediately.
func (m *uiModel) startHostedRoom() tea.Cmd {
	autoAccept := m.autoAccept
	// Copy contacts snapshot for thread-safe auto-accept lookup inside Hub goroutines.
	contactsSnap := make(map[string]vault.Contact, len(m.contacts))
	for k, v := range m.contacts {
		contactsSnap[k] = v
	}

	hub, err := room.NewHub(room.HubConfig{
		HostIdentity: m.myIdentity,
		MaxPeers:     m.roomMaxPeers,
		Passcode:     m.roomPassBuf, // hashed and wiped inside NewHub
		AutoAcceptFunc: func(peerAddress, peerPubB64 string) (bool, bool) {
			c := vault.LookupContact(contactsSnap, peerAddress)
			if c == nil {
				return false, false
			}
			mismatch := c.PubKey != "" && c.PubKey != peerPubB64
			if mismatch {
				return false, true
			}
			return autoAccept, false
		},
		CoverMin: 3 * time.Second,
		CoverMax: 12 * time.Second,
	})
	m.roomPassBuf = nil
	if err != nil {
		m.state = StateFatalError
		m.fatalError = "Failed to initialize group room hub: " + err.Error()
		return nil
	}

	m.roomHub = hub
	m.roomRoster = hub.Roster()
	m.roomPendingCount = 0
	m.roomLocked = false
	go hub.Serve(m.onion)

	m.messages = []string{}
	m.msgMeta = nil
	m.enterChatReset()

	roomAddr := m.ownOnionAddress()
	passNote := "open lobby (manual /admit)"
	if hub.HasPasscode() {
		passNote = "passcode protected (AEAD knock)"
	}
	m.appendBannerLine(cmdStyle.Render(fmt.Sprintf("✓ Ephemeral Group Room LIVE (1/%d · %s)", hub.MaxPeers(), passNote)))
	m.appendBannerLine("Room address: " + roomAddr + "  (run /copy to copy safely)")
	m.appendBannerLine("Moderation: /who · /admit <peer|all> · /deny <peer> · /kick <peer> · /lock · /sas <peer>")
	if m.autoAccept {
		m.appendBannerLine(InfoStyle.Render("Auto-accept active: saved contacts without key mismatches join automatically."))
	}
	m.refreshChatViewport()
	diag.Info("ephemeral group room live at %s (max=%d, passcode=%v)", roomAddr, hub.MaxPeers(), hub.HasPasscode())

	cmds := []tea.Cmd{waitForHubEvent(hub), checkCaptureSoftwareCmd(), textarea.Blink}
	if m.autoLockAfter > 0 {
		cmds = append(cmds, autoLockTickCmd())
	}
	if diag.IsEnabled() && m.t != nil {
		cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
	}
	return tea.Batch(cmds...)
}

// handleRoomDialed transitions a Guest who just discovered ModeRoom on the dialed host.
func (m *uiModel) handleRoomDialed(msg roomDialedMsg) tea.Cmd {
	m.conn = msg.conn
	m.sess = msg.sess
	m.peerAddress = msg.peerAddress
	m.sasCode = msg.sasCode
	m.hexFingerprint = msg.hexFingerprint
	m.peerPubB64 = msg.peerPubB64
	m.roomMode = true
	m.roomIsHost = false
	m.roomHostPub = append(ed25519.PublicKey(nil), msg.hostPub...)
	m.roomMaxPeers = room.ClampMaxPeers(msg.maxPeers)
	m.roomKnockRequired = msg.knockRequired
	m.roomHostSASCode = msg.sasCode
	m.roomHostHexFP = msg.hexFingerprint
	m.keyMismatchDetected = false
	m.peerVerified = false
	m.copyStatusMsg = ""

	if c := vault.LookupContact(m.contacts, m.peerAddress); c != nil {
		m.peerNick = c.Name
		if c.PubKey != "" && c.PubKey != m.peerPubB64 {
			m.keyMismatchDetected = true
			m.state = StateKeyMismatchWarning
			m.recalcLayout()
			diag.Warn("SECURITY WARNING: room host Ed25519 key does not match pinned contact %q", c.Name)
			return nil
		}
		if c.Verified && (c.PubKey == "" || c.PubKey == m.peerPubB64) {
			m.peerVerified = true
		}
	}

	return m.proceedRoomGuestJoin()
}

// proceedRoomGuestJoin either prompts for a room passcode (StateRoomKnock) or waits for Host admission.
func (m *uiModel) proceedRoomGuestJoin() tea.Cmd {
	if m.roomKnockRequired {
		m.roomPassInput.SetValue("")
		m.roomPassInput.Placeholder = "Enter room passcode..."
		m.roomPassInput.Focus()
		m.roomKnockErr = ""
		m.state = StateRoomKnock
		m.recalcLayout()
		return textinput.Blink
	}

	hostLabel := shortOnion(m.peerAddress)
	if m.peerNick != "" {
		hostLabel = m.peerNick + " (" + hostLabel + ")"
	}
	m.state = StateLoading
	m.loadingMsg = "Connected to room host " + hostLabel + "\nWaiting for host to admit you..."
	m.recalcLayout()
	return tea.Batch(m.spinner.Tick, joinRoomCmd(m.sess, m.myIdentity, m.roomHostPub, false, nil))
}

func (m uiModel) updateRoomKnock(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.Type {
		case tea.KeyEsc:
			m.roomPassInput.SetValue("")
			m.roomKnockErr = ""
			m.leaveSessionToMainMenu(InfoStyle.Render("Cancelled room join and returned to Main Menu."))
			return m, nil

		case tea.KeyEnter:
			pass := strings.TrimSpace(m.roomPassInput.Value())
			m.roomPassInput.SetValue("")
			if pass == "" {
				m.roomKnockErr = "Passcode cannot be empty."
				return m, nil
			}
			m.roomKnockErr = ""
			m.roomPassInput.Blur()
			m.state = StateLoading
			m.loadingMsg = "Verifying room passcode & waiting for host admission..."
			m.recalcLayout()
			return m, tea.Batch(
				m.spinner.Tick,
				joinRoomCmd(m.sess, m.myIdentity, m.roomHostPub, true, []byte(pass)),
			)
		}
	}

	var cmd tea.Cmd
	m.roomPassInput, cmd = m.roomPassInput.Update(msg)
	return m, cmd
}

func (m uiModel) renderRoomKnockCard() string {
	innerW := m.cardInnerWidth(passphraseCardWidth)
	hostLabel := shortOnion(m.peerAddress)
	if m.peerNick != "" {
		hostLabel = m.peerNick + " (" + hostLabel + ")"
	}
	parts := []string{
		lipgloss.NewStyle().Width(innerW).Render(InfoStyle.Render("Room Host: ") + cmdStyle.Render(hostLabel)),
		"",
		lipgloss.NewStyle().Width(innerW).Render("This room requires a knock passcode (verified inside AEAD):"),
		"",
		renderNestedInputBox(m.roomPassInput.View(), innerW, true),
	}
	if m.roomKnockErr != "" {
		parts = append(parts, "", ErrorStyle.Copy().Width(innerW).Render(m.roomKnockErr))
	}
	badge := InfoStyle.Render("LOCKED LOBBY")
	return m.renderCenteredCard(
		passphraseCardWidth,
		"Room Passcode",
		badge,
		strings.Join(parts, "\n"),
		"[Enter] knock & join · [Esc] cancel · [F12] panic",
	)
}

func (m *uiModel) handleRoomJoined(msg roomJoinedMsg) tea.Cmd {
	m.roomClient = msg.client
	m.roomRoster = msg.roster
	m.roomMode = true
	m.roomIsHost = false
	m.messages = []string{}
	m.msgMeta = nil
	m.enterChatReset()

	hostLabel := shortOnion(m.peerAddress)
	if m.peerNick != "" {
		hostLabel = m.peerNick + " (" + hostLabel + ")"
	}
	m.appendBannerLine(cmdStyle.Render(fmt.Sprintf("✓ Joined Ephemeral Group Room (%d/%d) hosted by %s",
		len(m.roomRoster), m.roomClient.MaxPeers(), hostLabel)))
	if m.peerVerified {
		m.appendBannerLine(cmdStyle.Render("✓ Host identity: VERIFIED (pinned key matches)"))
	} else {
		m.appendBannerLine(fmt.Sprintf("Host NATO SAS: %s | Fingerprint: %s  (/sas to verify)", m.roomHostSASCode, m.roomHostHexFP))
	}
	m.appendBannerLine("Commands: /who · /sas [member] · /add <member> <nick> · /copy · /clear · /help")

	// Surface any TOFU key mismatches for fellow guests right on join.
	myPub := m.myIdentity.Public().(ed25519.PublicKey)
	for _, mem := range m.roomRoster {
		if mem.IsHost || bytes.Equal(mem.PubKey, myPub) {
			continue
		}
		id := mem.OnionID()
		if lbl, _, mismatch := m.roomPeerDisplay(id, mem.PubB64()); mismatch {
			m.appendSystem(ErrorStyle.Render(fmt.Sprintf("⚠  ⚠  ⚠   TOFU KEY MISMATCH in room roster: %s (%s)!   ⚠  ⚠  ⚠", lbl, shortOnion(id))))
		}
	}

	m.refreshChatViewport()
	m.triggerBell()
	cmds := []tea.Cmd{waitForClientEvent(m.roomClient), checkCaptureSoftwareCmd(), textarea.Blink}
	if m.autoLockAfter > 0 {
		cmds = append(cmds, autoLockTickCmd())
	}
	if diag.IsEnabled() && m.t != nil {
		cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
	}
	return tea.Batch(cmds...)
}

func (m *uiModel) handleHubEvent(ev room.HubEvent) {
	switch ev.Kind {
	case room.HubEventJoinRequest:
		m.triggerBell()
		m.roomPendingCount = ev.PendingCount
		lbl, verified, _ := m.roomPeerDisplay(ev.PeerAddress, ev.PeerPubB64)
		admitHint := ev.PeerAddress[:8]
		if nick := m.contactNickForOnion(ev.PeerAddress); nick != "" {
			admitHint = strings.ToLower(nick)
		}
		if ev.KeyMismatch {
			m.appendSystem(ErrorStyle.Render(fmt.Sprintf(
				"⚠  ⚠  ⚠   KEY MISMATCH on lobby request from %s (%s) — do NOT admit unless verified! (/deny %s or /admit %s)   ⚠  ⚠  ⚠",
				lbl, shortOnion(ev.PeerAddress), admitHint, admitHint,
			)))
		} else {
			tag := ""
			if verified {
				tag = " [✓ VERIFIED]"
			}
			m.appendSystem(PromptStyle.Render(fmt.Sprintf(
				"Incoming join request from %s%s (%s) — type /admit %s or /deny %s",
				lbl, tag, shortOnion(ev.PeerAddress), admitHint, admitHint,
			)))
		}

	case room.HubEventMemberJoined:
		m.roomRoster = ev.Roster
		m.roomPendingCount = ev.PendingCount
		lbl, verified, _ := m.roomPeerDisplay(ev.PeerAddress, ev.PeerPubB64)
		suffix := ""
		if ev.AutoAdmitted {
			suffix = " (auto-accepted)"
		} else if verified {
			suffix = " [✓ VERIFIED]"
		}
		m.appendSystem(cmdStyle.Render(fmt.Sprintf(
			"✓ %s joined the room%s (%d/%d)",
			lbl, suffix, len(ev.Roster), m.roomHub.MaxPeers(),
		)))

	case room.HubEventMemberLeft:
		m.roomRoster = ev.Roster
		m.roomPendingCount = ev.PendingCount
		lbl, _, _ := m.roomPeerDisplay(ev.PeerAddress, ev.PeerPubB64)
		if ev.Kicked {
			m.appendSystem(PromptStyle.Render(fmt.Sprintf("✗ Kicked %s from the room (%d/%d)", lbl, len(ev.Roster), m.roomHub.MaxPeers())))
		} else {
			m.appendSystem(InfoStyle.Render(fmt.Sprintf("• %s left the room (%d/%d)", lbl, len(ev.Roster), m.roomHub.MaxPeers())))
		}

	case room.HubEventChatMessage:
		if ev.Env == nil {
			return
		}
		m.triggerBell()
		lbl, _, mismatch := m.roomPeerDisplay(ev.PeerAddress, ev.PeerPubB64)
		m.appendChatMessage(lbl, ev.Env.Body, false, mismatch, ev.PeerAddress)

	case room.HubEventTamperWarning:
		m.appendSystem(ErrorStyle.Render(ev.Text))

	case room.HubEventSystem:
		m.roomPendingCount = ev.PendingCount
		m.appendSystem(ev.Text)
	}
	m.refreshChatViewport()
}

func (m *uiModel) handleClientEvent(ev room.ClientEvent) {
	switch ev.Kind {
	case room.ClientEventRoster:
		m.roomRoster = ev.Roster
		lbl, verified, mismatch := m.roomPeerDisplay(ev.SubjectID, ev.SubjectPubB64)
		switch ev.RosterEvent {
		case room.RosterJoined:
			if mismatch {
				m.appendSystem(ErrorStyle.Render(fmt.Sprintf("⚠  ⚠  ⚠   %s joined with a KEY MISMATCH (%s)!   ⚠  ⚠  ⚠", lbl, shortOnion(ev.SubjectID))))
			} else {
				tag := ""
				if verified {
					tag = " [✓ VERIFIED]"
				}
				m.appendSystem(cmdStyle.Render(fmt.Sprintf("• %s%s joined the room (%d/%d)", lbl, tag, len(ev.Roster), m.roomClient.MaxPeers())))
			}
		case room.RosterKicked:
			m.appendSystem(PromptStyle.Render(fmt.Sprintf("• %s was kicked by the host (%d/%d)", lbl, len(ev.Roster), m.roomClient.MaxPeers())))
		case room.RosterLeft:
			m.appendSystem(InfoStyle.Render(fmt.Sprintf("• %s left the room (%d/%d)", lbl, len(ev.Roster), m.roomClient.MaxPeers())))
		}

	case room.ClientEventChat:
		if ev.Env == nil {
			return
		}
		m.triggerBell()
		lbl, _, mismatch := m.roomPeerDisplay(ev.AuthorID, ev.AuthorPubB64)
		if bytes.Equal(ev.Env.AuthorPub, m.roomHostPub) {
			lbl += " [HOST]"
		}
		m.appendChatMessage(lbl, ev.Env.Body, false, mismatch, ev.AuthorID)

	case room.ClientEventTamper:
		m.appendSystem(ErrorStyle.Render(ev.Text))

	case room.ClientEventClosed:
		reason := ev.Reason
		if reason == "" {
			reason = "Host closed the room"
		}
		m.appendSystem(ErrorStyle.Render("[" + reason + "]"))
		if m.roomClient != nil {
			m.roomClient.Close()
			m.roomClient = nil
		}
	}
	m.refreshChatViewport()
}

// resolveRoomMember locates a non-self member in m.roomRoster by "host", saved nickname, or .onion prefix.
func (m *uiModel) resolveRoomMember(query string) (*room.Member, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("specify a member nickname, 'host', or .onion prefix (see /who)")
	}
	var myPub ed25519.PublicKey
	if len(m.myIdentity) == ed25519.PrivateKeySize {
		myPub = m.myIdentity.Public().(ed25519.PublicKey)
	}

	var matches []room.Member
	for _, mem := range m.roomRoster {
		if len(myPub) > 0 && bytes.Equal(mem.PubKey, myPub) {
			continue
		}
		if strings.EqualFold(q, "host") && mem.IsHost {
			matches = append(matches, mem)
			continue
		}
		id := mem.OnionID()
		nick := m.contactNickForOnion(id)
		if room.MatchesPeerQuery(q, id, nick) {
			matches = append(matches, mem)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("no room member matches %q (run /who to list active members)", q)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("ambiguous match %q (%d members) — use a longer .onion prefix", q, len(matches))
	}
	res := matches[0]
	return &res, nil
}

// formatWhoReport formats the /who table of active members (and Host pending lobby requests).
func (m *uiModel) formatWhoReport() string {
	maxP := m.roomMaxPeers
	if m.roomHub != nil {
		maxP = m.roomHub.MaxPeers()
	} else if m.roomClient != nil {
		maxP = m.roomClient.MaxPeers()
	}
	var myPub ed25519.PublicKey
	if len(m.myIdentity) == ed25519.PrivateKeySize {
		myPub = m.myIdentity.Public().(ed25519.PublicKey)
	}

	var b strings.Builder
	lockTag := ""
	if m.roomLocked {
		lockTag = " · LOCKED"
	}
	b.WriteString(fmt.Sprintf("Room Roster (%d/%d%s):\n", len(m.roomRoster), maxP, lockTag))

	for i, mem := range m.roomRoster {
		id := mem.OnionID()
		pubB64 := mem.PubB64()
		_, hexFP := mem.Fingerprint()

		isSelf := len(myPub) > 0 && bytes.Equal(mem.PubKey, myPub)
		role := "PEER"
		if mem.IsHost {
			role = "HOST"
		}
		if isSelf {
			if mem.IsHost {
				role = "HOST/YOU"
			} else {
				role = "YOU"
			}
		}

		status := "(unknown)"
		name := shortOnion(id)
		if isSelf {
			status = ""
		} else if c := vault.LookupContact(m.contacts, id); c != nil {
			name = c.Name + " (" + shortOnion(id) + ")"
			switch {
			case c.PubKey != "" && c.PubKey != pubB64:
				status = "[⚠ KEY MISMATCH]"
			case c.Verified:
				status = "[✓ VERIFIED]"
			default:
				status = "(saved · unverified)"
			}
		}

		line := fmt.Sprintf("  %d. [%-8s] %s  FP:%s", i+1, role, name, hexFP)
		if status != "" {
			line += "  " + status
		}
		b.WriteString(line + "\n")
	}

	if m.roomIsHost && m.roomHub != nil {
		pending := m.roomHub.Pending()
		if len(pending) > 0 {
			b.WriteString(fmt.Sprintf("\nPending Lobby Requests (%d):\n", len(pending)))
			for _, p := range pending {
				lbl, _, mismatch := m.roomPeerDisplay(p.PeerAddress, p.PeerPubB64)
				warn := ""
				if mismatch {
					warn = " [⚠ KEY MISMATCH]"
				}
				b.WriteString(fmt.Sprintf("  • %s (%s)%s  — /admit %s  |  /deny %s\n",
					lbl, shortOnion(p.PeerAddress), warn, p.PeerAddress[:8], p.PeerAddress[:8]))
			}
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

// openRoomSASModal configures the interactive verification modal for a specific room member.
func (m *uiModel) openRoomSASModal(mem *room.Member) {
	id := mem.OnionID()
	pubB64 := mem.PubB64()
	nick := m.contactNickForOnion(id)

	m.sasTargetAddress = id
	m.sasTargetPubB64 = pubB64
	m.sasTargetLabel = shortOnion(id)
	if nick != "" {
		m.sasTargetLabel = nick + " (" + shortOnion(id) + ")"
	}

	// Use pairwise ECDH VEIL-SAS-v1 when verifying directly with the Host (or Host verifying a guest);
	// use deterministic Ed25519 identity fingerprint (VEIL-ID-FP-v1) for guest-to-guest verification.
	if m.roomIsHost && m.roomHub != nil {
		if sas, fp, ok := m.roomHub.PeerSAS(pubB64); ok {
			m.sasCode = sas
			m.hexFingerprint = fp
			m.sasTargetIsIdentityFP = false
			m.showSASModal = true
			return
		}
	}
	if !m.roomIsHost && mem.IsHost && m.roomHostSASCode != "" {
		m.sasCode = m.roomHostSASCode
		m.hexFingerprint = m.roomHostHexFP
		m.sasTargetIsIdentityFP = false
		m.showSASModal = true
		return
	}

	nato, fp := mem.Fingerprint()
	m.sasCode = nato
	m.hexFingerprint = fp
	m.sasTargetIsIdentityFP = true
	m.showSASModal = true
}

// handleRoomSlashCommand processes group-room-specific slash commands inside StateChat.
func (m *uiModel) handleRoomSlashCommand(content string, tiCmd tea.Cmd) (bool, tea.Cmd) {
	if !m.roomMode {
		return false, nil
	}

	if content == "/who" {
		m.appendSystemBlock(m.formatWhoReport())
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/admit" || strings.HasPrefix(content, "/admit ") {
		if !m.roomIsHost || m.roomHub == nil {
			m.appendSystem(ErrorStyle.Render("Only the room host can run /admit."))
			m.refreshChatViewport()
			return true, tiCmd
		}
		arg := strings.TrimSpace(strings.TrimPrefix(content, "/admit"))
		admitted, err := m.roomHub.Admit(arg, m.contactNickForOnion)
		if err != nil {
			m.appendSystem(ErrorStyle.Render("Admit failed: " + err.Error()))
		} else {
			m.roomPendingCount = m.roomHub.PendingCount()
			if len(admitted) > 1 {
				m.appendSystem(cmdStyle.Render(fmt.Sprintf("✓ Admitted %d pending peers.", len(admitted))))
			}
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/deny" || strings.HasPrefix(content, "/deny ") {
		if !m.roomIsHost || m.roomHub == nil {
			m.appendSystem(ErrorStyle.Render("Only the room host can run /deny."))
			m.refreshChatViewport()
			return true, tiCmd
		}
		arg := strings.TrimSpace(strings.TrimPrefix(content, "/deny"))
		deniedID, err := m.roomHub.Deny(arg, m.contactNickForOnion)
		if err != nil {
			m.appendSystem(ErrorStyle.Render("Deny failed: " + err.Error()))
		} else {
			m.roomPendingCount = m.roomHub.PendingCount()
			m.appendSystem(InfoStyle.Render("Denied join request from " + shortOnion(deniedID) + "."))
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/kick" || strings.HasPrefix(content, "/kick ") {
		if !m.roomIsHost || m.roomHub == nil {
			m.appendSystem(ErrorStyle.Render("Only the room host can run /kick."))
			m.refreshChatViewport()
			return true, tiCmd
		}
		arg := strings.TrimSpace(strings.TrimPrefix(content, "/kick"))
		if _, err := m.roomHub.Kick(arg, m.contactNickForOnion); err != nil {
			m.appendSystem(ErrorStyle.Render("Kick failed: " + err.Error()))
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/lock" || content == "/unlock" {
		if !m.roomIsHost || m.roomHub == nil {
			m.appendSystem(ErrorStyle.Render("Only the room host can lock or unlock the room."))
			m.refreshChatViewport()
			return true, tiCmd
		}
		lock := content == "/lock"
		m.roomHub.SetLocked(lock)
		m.roomLocked = lock
		if lock {
			m.appendSystem(PromptStyle.Render("🔒 Room LOCKED — new callers will be rejected immediately until /unlock."))
		} else {
			m.appendSystem(cmdStyle.Render("🔓 Room UNLOCKED — new callers may knock to join."))
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/sas" || content == "/verify" || strings.HasPrefix(content, "/sas ") || strings.HasPrefix(content, "/verify ") {
		arg := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(content, "/sas"), "/verify"))
		if arg == "" {
			if !m.roomIsHost {
				arg = "host"
			} else {
				// If Host has exactly 1 active guest, verify them directly; otherwise prompt.
				var guests []room.Member
				for _, mem := range m.roomRoster {
					if !mem.IsHost {
						guests = append(guests, mem)
					}
				}
				if len(guests) == 1 {
					m.openRoomSASModal(&guests[0])
					return true, tiCmd
				}
				m.appendSystem("Usage: /sas <member>  (run /who to list active members)")
				m.refreshChatViewport()
				return true, tiCmd
			}
		}
		mem, err := m.resolveRoomMember(arg)
		if err != nil {
			m.appendSystem(ErrorStyle.Render(err.Error()))
			m.refreshChatViewport()
			return true, tiCmd
		}
		m.openRoomSASModal(mem)
		return true, tiCmd
	}

	if content == "/add" || strings.HasPrefix(content, "/add ") {
		rest := strings.TrimSpace(strings.TrimPrefix(content, "/add"))
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			m.appendSystem("Usage: /add <member|host> <nickname>  (run /who to see member IDs)")
			m.refreshChatViewport()
			return true, tiCmd
		}
		targetQuery := fields[0]
		nickname := strings.TrimSpace(strings.Join(fields[1:], " "))
		mem, err := m.resolveRoomMember(targetQuery)
		if err != nil {
			m.appendSystem(ErrorStyle.Render(err.Error()))
			m.refreshChatViewport()
			return true, tiCmd
		}
		id := mem.OnionID()
		pubB64 := mem.PubB64()
		if err := vault.AddContact(m.activeVaultKey(), nickname, id, pubB64, false); err != nil {
			m.appendSystem("Error saving contact: " + err.Error())
		} else {
			m.contacts[strings.ToLower(nickname)] = vault.Contact{Name: nickname, Address: id, PubKey: pubB64, Verified: false}
			if !m.roomIsHost && mem.IsHost {
				m.peerNick = nickname
			}
			suffix := ""
			if m.isActiveBurner() {
				suffix = " (RAM only — burner mode)"
			}
			m.appendSystem(cmdStyle.Render("✓ Contact saved: \"" + nickname + "\" → " + shortOnion(id) + suffix + " (run /sas " + nickname + " to verify)"))
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/send" || strings.HasPrefix(content, "/send ") || content == "/accept" || content == "/reject" {
		m.appendSystem(InfoStyle.Render("File transfers in group rooms coming soon — use 1:1 mode for /send."))
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/copy" {
		var addr string
		if m.roomIsHost {
			addr = m.ownOnionAddress()
		} else if m.peerAddress != "" {
			addr = m.peerAddress + ".onion"
		}
		if addr == "" {
			m.appendSystem(ErrorStyle.Render("No room .onion address available to copy."))
		} else if err := copyClipboardFunc(addr); err != nil {
			m.appendSystem(ErrorStyle.Render("Clipboard copy failed: " + err.Error()))
		} else {
			m.appendSystem(cmdStyle.Render("✓ Copied room .onion address safely (Win+V & Cloud Clipboard excluded)."))
			diag.Info("copied room .onion address safely to clipboard")
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	return false, nil
}

// cleanupRoomSession closes any active Hub or Client cleanly and scrubs in-memory room secrets.
func (m *uiModel) cleanupRoomSession(silent bool) {
	if m.roomHub != nil {
		m.roomHub.Close("Host closed the room", silent)
		m.roomHub = nil
	}
	if m.roomClient != nil {
		m.roomClient.Close()
		m.roomClient = nil
	}
	crypto.WipeBytes(m.roomPassBuf)
	m.roomPassBuf = nil
	crypto.WipeBytes(m.roomHostPub)
	m.roomHostPub = nil
	m.roomRoster = nil
	m.roomPendingCount = 0
	m.roomLocked = false
	m.roomKnockRequired = false
	m.roomHostSASCode = ""
	m.roomHostHexFP = ""
	m.roomKnockErr = ""
	m.roomPassInput.SetValue("")
	m.sasTargetAddress = ""
	m.sasTargetPubB64 = ""
	m.sasTargetLabel = ""
	m.sasTargetIsIdentityFP = false
	m.roomMode = false
	m.roomIsHost = false
}

// roomPubB64 returns the base64-encoded Ed25519 public key helper (used by tests & SAS).
func roomPubB64(pub ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(pub)
}
