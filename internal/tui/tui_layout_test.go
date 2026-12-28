// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/room"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestThreeBoxFocusCycleWithAndWithoutDrawer(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(false)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	m := initialModel(map[string]vault.Contact{}, false)
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(uiModel)

	// Without Diagnostics Drawer: Tab cycles Input <-> Chat (2 stops).
	if m.chatFocus != FocusInput || !m.textarea.Focused() {
		t.Fatalf("expected FocusInput initially")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	if m.chatFocus != FocusChat || m.textarea.Focused() {
		t.Fatalf("expected Tab -> FocusChat (textarea blurred), got focus=%v focused=%v", m.chatFocus, m.textarea.Focused())
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	if m.chatFocus != FocusInput || !m.textarea.Focused() {
		t.Fatalf("expected second Tab -> FocusInput when drawer hidden, got %v", m.chatFocus)
	}

	// Enable Diagnostics Drawer: Tab cycles Input -> Chat -> Diagnostics -> Input (3 stops).
	diag.SetEnabled(true)
	m.showVerboseDrawer = true
	m.recalcLayout()

	for _, want := range []ChatFocus{FocusChat, FocusDiagnostics, FocusInput} {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
		m = updated.(uiModel)
		if m.chatFocus != want {
			t.Fatalf("forward Tab got %v, want %v", m.chatFocus, want)
		}
	}

	// Shift+Tab cycles backward: Input -> Diagnostics -> Chat -> Input.
	for _, want := range []ChatFocus{FocusDiagnostics, FocusChat, FocusInput} {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
		m = updated.(uiModel)
		if m.chatFocus != want {
			t.Fatalf("Shift+Tab got %v, want %v", m.chatFocus, want)
		}
	}

	// Hiding drawer via Ctrl+L while FocusDiagnostics is active returns cleanly to FocusInput.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	m = updated.(uiModel)
	if m.chatFocus != FocusDiagnostics {
		t.Fatalf("expected FocusDiagnostics before Ctrl+L hide")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	if m.showVerboseDrawer || m.chatFocus != FocusInput || !m.textarea.Focused() {
		t.Fatalf("expected Ctrl+L hide from FocusDiagnostics to refocus FocusInput")
	}
}

func TestChatBoxScrollAndAutoTailPauseResume(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	m.peerAddress = "aliceonionaddr"
	m.peerNick = "Alice"
	m.peerVerified = true
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(uiModel)

	for i := 0; i < 40; i++ {
		m.messages = append(m.messages, fmt.Sprintf("chat message line #%d", i))
	}
	m.refreshChatViewport()

	// Tab into Chat Box and scroll up with PgUp.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	if m.chatFocus != FocusChat {
		t.Fatalf("expected FocusChat, got %v", m.chatFocus)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = updated.(uiModel)
	if m.chatAutoTail {
		t.Fatalf("expected chatAutoTail=false after PgUp in Chat Box")
	}
	if !strings.Contains(m.View(), "PAUSED") {
		t.Fatalf("expected PAUSED badge in Chat Box header while scrolled up")
	}

	// End resumes auto-tail; Esc jumps directly back to Input Box.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	m = updated.(uiModel)
	if !m.chatAutoTail {
		t.Fatalf("expected chatAutoTail=true after End in Chat Box")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(uiModel)
	if m.chatFocus != FocusInput || !m.textarea.Focused() {
		t.Fatalf("expected Esc from FocusChat to return to FocusInput")
	}
}

func TestFramedSessionScreensAndExactRowBudget(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(true)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})
	diag.Info("session boot trace")

	for _, size := range [][2]int{{80, 24}, {120, 34}} {
		w, h := size[0], size[1]
		for _, drawerOpen := range []bool{false, true} {
			m := initialModel(map[string]vault.Contact{}, false)
			m.isServer = true
			m.peerAddress = "peeronion12345"
			m.peerNick = "Alice"
			m.peerVerified = true
			m.loadingMsg = "Listening at hostonion.onion\nWaiting for connections..."
			m.sasCode = "ALPHA - BRAVO - CHARLIE - DELTA"
			m.hexFingerprint = "1122-3344-5566-7788"
			m.fatalError = "sample error"
			m.showVerboseDrawer = drawerOpen
			updated, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			m = updated.(uiModel)

			for _, st := range []AppState{StateLoading, StatePrompt, StateKeyMismatchWarning, StateFatalError, StateChat} {
				m.state = st
				m.recalcLayout()
				if st == StateChat {
					m.refreshChatViewport()
				}
				m.syncVerboseViewport()
				view := m.View()
				if !strings.Contains(view, "╭") || !strings.Contains(view, "╰") || !strings.Contains(view, "───") {
					t.Fatalf("state=%v (%dx%d drawer=%v) missing framed border/divider:\n%s", st, w, h, drawerOpen, view)
				}
				lineCount := strings.Count(view, "\n") + 1
				if lineCount != h {
					t.Fatalf("state=%v (%dx%d drawer=%v) rendered %d rows, want exact %d", st, w, h, drawerOpen, lineCount, h)
				}
				if st == StateChat && (!strings.Contains(view, "[/help]") || !strings.Contains(view, "[F12] panic")) {
					t.Fatalf("StateChat (%dx%d) missing right-aligned header hints:\n%s", w, h, view)
				}
			}
		}
	}
}

func TestPreSessionCenteredCardsLayoutAndExactRowBudget(t *testing.T) {
	longOnionA := "xergprunqc72ab34cd56ef78gh90ij12kl34mn56op78qr90stuvn57a"
	longOnionB := "w2zjyfsytqso53quojqdyuwyjyx5qrogd4i4dgotjpe43652irhwcsid"

	assertCenteredCard := func(t *testing.T, label, view string, w, h int, wants ...string) {
		t.Helper()
		lines := strings.Split(view, "\n")
		if len(lines) != h {
			t.Fatalf("%s (%dx%d): rendered %d rows, want exact %d", label, w, h, len(lines), h)
		}
		if !strings.Contains(view, "╭") || !strings.Contains(view, "╰") || !strings.Contains(view, "───") {
			t.Fatalf("%s (%dx%d): missing rounded card chrome:\n%s", label, w, h, view)
		}

		// Verify the card is centered (not pinned to row 0 or column 0).
		topBorderRow, topBorderCol, footerRow := -1, -1, -1
		for idx, line := range lines {
			if topBorderRow < 0 {
				if col := strings.Index(line, "╭"); col >= 0 {
					topBorderRow = idx
					topBorderCol = col
				}
			}
			if strings.Contains(line, "NO WARRANTY") {
				footerRow = idx
			}
		}
		if topBorderRow <= 0 || topBorderCol <= 0 {
			t.Fatalf("%s (%dx%d): expected centered card away from top-left, got top border at row=%d col=%d", label, w, h, topBorderRow, topBorderCol)
		}
		if footerRow < h-4 {
			t.Fatalf("%s (%dx%d): expected bottom-pinned GPLv3 footer in bottom rows, got row=%d", label, w, h, footerRow)
		}

		for _, want := range wants {
			if !strings.Contains(view, want) {
				t.Fatalf("%s (%dx%d): missing %q:\n%s", label, w, h, want, view)
			}
		}
	}

	for _, size := range [][2]int{{80, 24}, {100, 28}, {120, 34}} {
		w, h := size[0], size[1]

		// Passphrase screens: Enter, Create (1/2 & 2/2), Change (1/3–3/3).
		m := initialModel(map[string]vault.Contact{}, false)
		updated, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		m = updated.(uiModel)

		m.state = StateEnterPassphrase
		m.passphraseErr = "Incorrect passphrase. Please try again."
		assertCenteredCard(t, "StateEnterPassphrase", m.View(), w, h,
			"Unlock Vault", "Enter master passphrase", "Incorrect passphrase")

		m.state = StateCreatePassphrase
		m.confirmMode = false
		m.passphraseErr = ""
		assertCenteredCard(t, "StateCreatePassphrase(1/2)", m.View(), w, h,
			"Create Vault", "Step 1/2", "Create a master passphrase")
		m.confirmMode = true
		assertCenteredCard(t, "StateCreatePassphrase(2/2)", m.View(), w, h,
			"Create Vault", "Step 2/2", "Confirm master passphrase")

		m.state = StateChangePassphrase
		for step, wantStep := range []string{"Step 1/3", "Step 2/3", "Step 3/3"} {
			m.changePassStep = step
			assertCenteredCard(t, fmt.Sprintf("StateChangePassphrase(%s)", wantStep), m.View(), w, h,
				"Change Passphrase", wantStep)
		}

		// Main Menu: normal and burner modes, confirming all menu entries render visibly.
		for _, burner := range []bool{false, true} {
			mm := initialModel(map[string]vault.Contact{}, burner)
			mm.state = StateMainMenu
			mm.menuStatusMsg = "✓ Vault ready"
			updated, _ = mm.Update(tea.WindowSizeMsg{Width: w, Height: h})
			mm = updated.(uiModel)

			wants := []string{"Main Menu", "Host a Chat (Listen)", "Host a Room (Lobby)", "Join a Chat (Connect)", "License", "Support Veil", "Vault ready"}
			if burner {
				wants = append(wants, "BURNER")
			} else {
				wants = append(wants, "Change Master Passphrase")
			}
			view := mm.View()
			assertCenteredCard(t, fmt.Sprintf("StateMainMenu(burner=%v)", burner), view, w, h, wants...)
			if burner && strings.Contains(view, "Change Master Passphrase") {
				t.Fatalf("StateMainMenu(burner=true) should omit Change Master Passphrase")
			}
		}

		// Join a Chat: empty contacts, with saved contacts (Tab focus toggle), and Save Contact overlay.
		jm := initialModel(map[string]vault.Contact{}, false)
		jm.state = StateInputAddress
		updated, _ = jm.Update(tea.WindowSizeMsg{Width: w, Height: h})
		jm = updated.(uiModel)
		assertCenteredCard(t, "StateInputAddress(empty)", jm.View(), w, h,
			"Join a Chat", "Enter target .onion address:")

		jm.contacts = map[string]vault.Contact{
			"alice": {Name: "Alice", Address: longOnionA, Verified: true},
			"bob":   {Name: "Bob", Address: longOnionB, Verified: false},
		}
		jm.joinFocusList = true
		jm.textinput.Blur()
		jm.rebuildContactsList()
		assertCenteredCard(t, "StateInputAddress(contacts)", jm.View(), w, h,
			"Join a Chat", "Saved Contacts", "Target .onion Address", "Alice", "(verified)", "Bob", "(unverified)")

		// Tab switches focus cleanly to the .onion input box and activates textinput focus.
		updated, _ = jm.Update(tea.KeyMsg{Type: tea.KeyTab})
		jm = updated.(uiModel)
		if jm.joinFocusList || !jm.textinput.Focused() {
			t.Fatalf("expected Tab from contacts list to focus .onion textinput")
		}

		// Ctrl+S opens centered Save Contact card overlay.
		jm.textinput.SetValue(longOnionA + ".onion")
		updated, _ = jm.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
		jm = updated.(uiModel)
		if !jm.joinSavingContact {
			t.Fatalf("expected Ctrl+S to open joinSavingContact overlay")
		}
		assertCenteredCard(t, "StateInputAddress(save-contact)", jm.View(), w, h,
			"Save Contact", "Nickname:", "[Enter] save")
	}
}

func TestMainMenuEmojisFallbackIconsAndGroupDivider(t *testing.T) {
	origDetect := emojiSupportFunc
	t.Cleanup(func() { emojiSupportFunc = origDetect })

	// Every configured emoji must be a single non-FE0F codepoint; every fallback glyph must be 1 cell wide.
	for item, spec := range mainMenuIcons {
		if strings.ContainsRune(spec.emoji, '\ufe0f') {
			t.Fatalf("menuItem %q emoji %q contains U+FE0F variation selector (causes terminal width drift)", item, spec.emoji)
		}
		if len([]rune(spec.emoji)) != 1 {
			t.Fatalf("menuItem %q emoji %q must be a single rune, got %d", item, spec.emoji, len([]rune(spec.emoji)))
		}
		if len([]rune(spec.fallback)) != 1 {
			t.Fatalf("menuItem %q fallback %q must be a single rune", item, spec.fallback)
		}
	}

	for _, tc := range []struct {
		name     string
		useEmoji bool
		wants    []string
		forbids  []string
	}{
		{
			name:     "modern-terminal-emojis",
			useEmoji: true,
			wants:    []string{"💬", "👥", "🔗", "🔑", "📜", "💡", "💜"},
			forbids:  []string{"●  Host a Chat", "♥  Support Veil"},
		},
		{
			name:     "legacy-console-fallback",
			useEmoji: false,
			wants:    []string{"●", "◆", "→", "■", "§", "▲", "♥"},
			forbids:  []string{"💬", "👥", "🔗", "🔑", "📜", "💡", "💜"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			emojiSupportFunc = func() bool { return tc.useEmoji }
			for _, size := range [][2]int{{80, 24}, {100, 28}, {120, 34}} {
				w, h := size[0], size[1]
				m := initialModel(map[string]vault.Contact{}, false)
				m.state = StateMainMenu
				m.menuStatusMsg = "✓ Vault ready"
				updated, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
				m = updated.(uiModel)

				view := m.View()
				if rows := strings.Count(view, "\n") + 1; rows != h {
					t.Fatalf("%s (%dx%d): rendered %d rows, want exact %d", tc.name, w, h, rows, h)
				}
				// Verify subtle group divider appears between "Join a Chat (Connect)" and "Change Master Passphrase".
				joinIdx := strings.Index(view, "Join a Chat (Connect)")
				passIdx := strings.Index(view, "Change Master Passphrase")
				if joinIdx < 0 || passIdx < 0 || !strings.Contains(view[joinIdx:passIdx], "────") {
					t.Fatalf("%s (%dx%d): expected subtle group divider between Session actions and Vault/Info:\n%s", tc.name, w, h, view)
				}
				for _, want := range tc.wants {
					if !strings.Contains(view, want) {
						t.Fatalf("%s (%dx%d): missing icon %q:\n%s", tc.name, w, h, want, view)
					}
				}
				for _, forbid := range tc.forbids {
					if strings.Contains(view, forbid) {
						t.Fatalf("%s (%dx%d): unexpectedly rendered %q:\n%s", tc.name, w, h, forbid, view)
					}
				}
			}
		})
	}
}

func TestChatMultiLineCommandBlockSpacing(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	m.peerAddress = "aliceonionaddr"
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 30})
	m = updated.(uiModel)

	runCmd := func(cmd string) {
		m.textarea.SetValue(cmd)
		u, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m = u.(uiModel)
	}

	// Simulate an initial single-line system banner followed by consecutive multi-line commands.
	m.appendSystem("Connected to aliceonionaddr.onion")
	runCmd("/help")
	runCmd("/license")
	runCmd("/support")
	runCmd("/feedback")

	// Verify there are clean single blank separators between blocks, never consecutive empty entries.
	if len(m.messages) < 8 {
		t.Fatalf("expected separated command blocks in m.messages, got %d entries", len(m.messages))
	}
	emptyCount := 0
	for i, entry := range m.messages {
		if entry == "" {
			emptyCount++
			if i > 0 && m.messages[i-1] == "" {
				t.Fatalf("found consecutive double blank line at index %d in m.messages", i)
			}
		}
	}
	if emptyCount != 5 { // before /help, between /help-/license, /license-/support, /support-/feedback, and after /feedback
		t.Fatalf("expected 5 single blank separators around 4 command blocks, got %d", emptyCount)
	}

	// Verify normal consecutive chat messages stay compact (no blank lines inserted between them).
	beforeLen := len(m.messages)
	m.messages = append(m.messages, myMsgStyle.Render("YOU: ")+"hello")
	m.messages = append(m.messages, peerMsgStyle.Render("PEER: ")+"hey there")
	if len(m.messages) != beforeLen+2 || m.messages[beforeLen] == "" || m.messages[beforeLen+1] == "" {
		t.Fatalf("expected regular chat lines to remain compact without extra blank entries")
	}
}

func TestLeaveSessionToMainMenuFromChatRoomAndLoading(t *testing.T) {
	_, vaultPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, burnerPriv, _ := ed25519.GenerateKey(rand.Reader)
	vaultPrivCopy := append(ed25519.PrivateKey(nil), vaultPriv...)

	// 1. /exit from 1:1 StateChat returns to Main Menu, scrubs chat & restores vault identity.
	m := initialModel(map[string]vault.Contact{}, false)
	m.rootKey = bytes.Repeat([]byte{0x11}, vault.KeySize)
	m.vaultIdentity = vaultPriv
	m.myIdentity = burnerPriv
	m.sessionBurner = true
	m.peerAddress = "aliceonionaddr"
	m.peerNick = "Alice"
	m.enterChatReset()
	m.messages = append(m.messages, "sensitive secret line")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	m.textarea.SetValue("/exit")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateMainMenu {
		t.Fatalf("expected /exit from 1:1 chat to return to StateMainMenu, got %v", m.state)
	}
	if len(m.messages) != 0 || m.peerAddress != "" || m.peerNick != "" || m.sessionBurner || !bytes.Equal(m.myIdentity, vaultPrivCopy) {
		t.Fatalf("expected /exit to scrub chat/peer state and restore vault identity")
	}
	if !strings.Contains(m.menuStatusMsg, "Disconnected from session") {
		t.Fatalf("expected disconnect menuStatusMsg, got %q", m.menuStatusMsg)
	}

	// 2. /exit from a Hosted Group Room closes the Hub cleanly and returns to Main Menu.
	hub, err := room.NewHub(room.HubConfig{HostIdentity: vaultPriv, MaxPeers: 4})
	if err != nil {
		t.Fatalf("NewHub failed: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()
	go hub.Serve(ln)

	m.roomMode = true
	m.roomIsHost = true
	m.roomHub = hub
	m.roomRoster = hub.Roster()
	m.enterChatReset()
	m.textarea.SetValue("/exit")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateMainMenu || m.roomMode || m.roomHub != nil || len(m.roomRoster) != 0 {
		t.Fatalf("expected /exit from hosted room to close hub and return to StateMainMenu, got state=%v room=%v hubNil=%v",
			m.state, m.roomMode, m.roomHub == nil)
	}
	if !strings.Contains(m.menuStatusMsg, "Closed group room") {
		t.Fatalf("expected host room closed menuStatusMsg, got %q", m.menuStatusMsg)
	}

	// 3. Esc from StateLoading cancels cleanly back to Main Menu and discards late startup messages.
	m.isServer = true
	m.state = StateLoading
	m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(uiModel)
	if m.state != StateMainMenu || m.isServer {
		t.Fatalf("expected Esc on StateLoading to return to StateMainMenu, got state=%v isServer=%v", m.state, m.isServer)
	}
	// Late onionCreatedMsg after cancelling must be ignored without hijacking Main Menu.
	updated, _ = m.Update(onionCreatedMsg{onion: nil})
	m = updated.(uiModel)
	if m.state != StateMainMenu {
		t.Fatalf("expected late onionCreatedMsg after Esc cancel to be ignored, got state=%v", m.state)
	}
}

func TestCenteredChatWelcomeBannerResponsiveQuietAndClear(t *testing.T) {
	// 1. Standard/wide terminal: shows full centered ASCII Veil logo + quiet /support note + centered status lines.
	m := initialModel(map[string]vault.Contact{}, false)
	m.peerAddress = "aliceonionaddr"
	m.enterChatReset()
	m.appendBannerLine("E2EE session established with PEER. Type /add <name> to save this contact.")
	m.appendBannerLine("NATO SAS Code: ALPHA - BRAVO - 7 - DELTA | Fingerprint: 1122-3344-5566-7788")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	m = updated.(uiModel)

	wideView := m.View()
	if rows := strings.Count(wideView, "\n") + 1; rows != 34 {
		t.Fatalf("wide chat welcome banner rendered %d rows, want exact 34", rows)
	}
	for _, want := range []string{"██╗   ██╗", "Ephemeral • Encrypted • Untraced", "/support", "future security audit", "E2EE session established", "NATO SAS Code: ALPHA"} {
		if !strings.Contains(wideView, want) {
			t.Fatalf("wide chat welcome banner missing %q:\n%s", want, wideView)
		}
	}
	// Verify BOTH the ASCII logo AND the opening session status lines are centered away from column 1.
	logoCol, statusCol, sasCol := -1, -1, -1
	for _, line := range strings.Split(wideView, "\n") {
		if logoCol < 0 {
			if idx := strings.Index(line, "██╗   ██╗"); idx >= 0 {
				logoCol = idx
			}
		}
		if statusCol < 0 {
			if idx := strings.Index(line, "E2EE session established"); idx >= 0 {
				statusCol = idx
			}
		}
		if sasCol < 0 {
			if idx := strings.Index(line, "NATO SAS Code:"); idx >= 0 {
				sasCol = idx
			}
		}
	}
	if logoCol < 20 || statusCol < 15 || sasCol < 15 {
		t.Fatalf("expected centered logo & status lines on 120-col terminal, got offsets logo=%d status=%d sas=%d",
			logoCol, statusCol, sasCol)
	}

	// 2. Cramped 80x24 with -v Diagnostics Drawer open: degrades to compact banner so status stays visible.
	m.showVerboseDrawer = true
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updated.(uiModel)
	tightView := m.View()
	if rows := strings.Count(tightView, "\n") + 1; rows != 24 {
		t.Fatalf("tight 80x24 chat banner rendered %d rows, want exact 24", rows)
	}
	if strings.Contains(tightView, "██╗   ██╗") {
		t.Fatalf("expected compact fallback (no 6-line ASCII logo) on tight 80x24 + -v drawer")
	}
	if !strings.Contains(tightView, "/support") || !strings.Contains(tightView, "E2EE session established") {
		t.Fatalf("tight 80x24 banner missing compact /support note or session status:\n%s", tightView)
	}

	// 3. /clear dismisses both banner and opening status lines completely.
	m.textarea.SetValue("/clear")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.showChatBanner || len(m.chatBannerLines) != 0 || strings.Contains(m.View(), "Ephemeral • Encrypted • Untraced") {
		t.Fatalf("expected /clear to dismiss chat welcome banner and opening status lines")
	}

	// 4. --quiet suppresses ASCII logo/support banner while still preserving opening status lines.
	qm := initialModel(map[string]vault.Contact{}, false)
	qm.quietMode = true
	qm.peerAddress = "aliceonionaddr"
	qm.enterChatReset()
	qm.appendBannerLine("Connected to aliceonionaddr.onion")
	qm.appendBannerLine("NATO SAS Code: ALPHA - BRAVO - 7 - DELTA | Fingerprint: 1122-3344-5566-7788")
	updated, _ = qm.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	qm = updated.(uiModel)
	quietView := qm.View()
	if qm.showChatBanner || strings.Contains(quietView, "██╗   ██╗") {
		t.Fatalf("expected --quiet to suppress ASCII logo banner")
	}
	if !strings.Contains(quietView, "Connected to aliceonionaddr.onion") || !strings.Contains(quietView, "NATO SAS Code:") {
		t.Fatalf("expected --quiet to preserve opening connection/SAS status lines:\n%s", quietView)
	}
}

func TestFramedTransferProgressCard1B(t *testing.T) {
	start := time.Now().Add(-4 * time.Second)
	for _, isSending := range []bool{true, false} {
		card := renderProgressCard("Very_important_video.mp4", 4940000, 9420000, start, isSending, 74)
		lines := strings.Split(card, "\n")
		if len(lines) != 4 {
			t.Fatalf("expected 4-row framed transfer card, got %d:\n%s", len(lines), card)
		}
		// Every row of the card must share the exact same visual column width.
		w0 := lipgloss.Width(lines[0])
		for i, line := range lines {
			if w := lipgloss.Width(line); w != w0 {
				t.Fatalf("transfer card row %d width=%d != row 0 width=%d:\n%s", i, w, w0, card)
			}
		}
		if w0 > 74 {
			t.Fatalf("transfer card outer width %d exceeded maxOuterW 74", w0)
		}
		arrow := "↓"
		if isSending {
			arrow = "↑"
		}
		for _, want := range []string{"╭─", "╰", arrow, "Very_important_video.mp4", "━", "─", "%", "ETA ", "32 KiB AEAD"} {
			if !strings.Contains(card, want) {
				t.Fatalf("transfer card (isSending=%v) missing %q:\n%s", isSending, want, card)
			}
		}
	}
}

func TestRoundedChatMessageBoxes2A(t *testing.T) {
	prevClock := chatClockFunc
	chatClockFunc = func() string { return "21:42" }
	t.Cleanup(func() { chatClockFunc = prevClock })

	// 1. Short message "test" must auto-fit compactly (not stretch to 74 cols).
	shortBox := renderChatMessageBox("YOU", "21:42", "test", "86", "#2B7A6F", 120)
	shortLines := strings.Split(shortBox, "\n")
	if len(shortLines) != 3 {
		t.Fatalf("expected 3-line short box, got %d:\n%s", len(shortLines), shortBox)
	}
	shortW := lipgloss.Width(shortLines[0])
	if shortW >= 25 {
		t.Fatalf("short message box stretched too wide (%d cols, want compact < 25):\n%s", shortW, shortBox)
	}
	for i, l := range shortLines {
		if lw := lipgloss.Width(l); lw != shortW {
			t.Fatalf("short box line %d width=%d != top width=%d:\n%s", i, lw, shortW, shortBox)
		}
	}

	// 2. Multi-line wrapped message & system boxes maintain exact uniform widths and live-resize cleanly.
	longBox := renderChatMessageBox("Alice", "21:42",
		"This is a longer wrapped peer message verifying exact right-border alignment across multiple lines inside the rounded box.",
		"205", "#9B4D8A", 76)
	longLines := strings.Split(longBox, "\n")
	if len(longLines) < 4 {
		t.Fatalf("expected wrapped multi-line box, got %d lines:\n%s", len(longLines), longBox)
	}
	longW := lipgloss.Width(longLines[0])
	if longW > 74 {
		t.Fatalf("long box width %d exceeded 74-col cap", longW)
	}
	for i, l := range longLines {
		if lw := lipgloss.Width(l); lw != longW {
			t.Fatalf("long box line %d width=%d != top width=%d:\n%s", i, lw, longW, longBox)
		}
	}

	// 3. System single-line notice box & multi-line titled command box render cleanly and live-resize.
	m := initialModel(map[string]vault.Contact{}, false)
	m.peerAddress = "aliceonionaddr"
	m.peerNick = "Alice"
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	m = updated.(uiModel)

	m.appendChatMessage("YOU", "test", true, false, "")
	m.appendSystem(cmdStyle.Render(`Sent file offer: "Very_important_video.mp4" (9.42 MB). Waiting for peer...`))
	m.appendSystem(PromptStyle.Render(`Incoming file offer: "Very_important_video.mp4" (9.42 MB). Type /accept or /reject.`))
	m.appendSystemBlock("Available Chat Commands:\n  /help   Show this help message\n  /exit   Close session and return to Main Menu")
	m.refreshChatViewport()

	wideView := m.View()
	for _, want := range []string{"╭─ YOU · 21:42", "╭─ System", "╭─ Notice", "╭─ Available Chat Commands"} {
		if !strings.Contains(wideView, want) {
			t.Fatalf("StateChat view missing boxed element %q:\n%s", want, wideView)
		}
	}
	if rows := strings.Count(wideView, "\n") + 1; rows != 34 {
		t.Fatalf("StateChat (120x34) rendered %d rows, want exact 34", rows)
	}

	// Live resize down to 80x24 must keep exact 24-row budget without breaking layout.
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updated.(uiModel)
	narrowView := m.View()
	if rows := strings.Count(narrowView, "\n") + 1; rows != 24 {
		t.Fatalf("StateChat after live resize to 80x24 rendered %d rows, want exact 24", rows)
	}
}

func TestF10PrivacyCurtainHidesSessionSwallowsKeysAndResumes(t *testing.T) {
	// 1. Global --burner-mode (no vault.key): instant F10 hide & F10 resume.
	bm := initialModel(map[string]vault.Contact{}, true)
	bm.peerAddress = "secretpeeronion12345"
	bm.peerNick = "Alice"
	bm.showVerboseDrawer = true
	bm.enterChatReset()
	bm.appendChatMessage("Alice", "top secret coordinates", false, false, bm.peerAddress)
	updated, _ := bm.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	bm = updated.(uiModel)

	updated, _ = bm.Update(tea.KeyMsg{Type: tea.KeyF10})
	bm = updated.(uiModel)
	if !bm.privacyCurtain {
		t.Fatalf("expected F10 to activate privacyCurtain in burner mode")
	}
	curtainView := bm.View()
	if rows := strings.Count(curtainView, "\n") + 1; rows != 28 {
		t.Fatalf("Burner Privacy Curtain rendered %d rows, want exact 28", rows)
	}
	if !strings.Contains(curtainView, "Privacy Curtain") || !strings.Contains(curtainView, "[F10] resume") {
		t.Fatalf("Burner Privacy Curtain missing expected labels:\n%s", curtainView)
	}
	for _, secret := range []string{"secretpeeronion", "Alice", "top secret coordinates", "DIAGNOSTICS"} {
		if strings.Contains(curtainView, secret) {
			t.Fatalf("Burner Privacy Curtain leaked %q while hidden:\n%s", secret, curtainView)
		}
	}

	// Stray typing while hidden must be swallowed without entering m.textarea.
	updated, _ = bm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("oops")})
	bm = updated.(uiModel)
	if bm.textarea.Value() != "" {
		t.Fatalf("expected stray keystrokes swallowed under Privacy Curtain, got textarea=%q", bm.textarea.Value())
	}

	// Incoming chat message received while hidden stays buffered silently in RAM.
	updated, _ = bm.Update(chatMsg{content: "arrived while hidden"})
	bm = updated.(uiModel)
	if strings.Contains(bm.View(), "arrived while hidden") {
		t.Fatalf("Privacy Curtain leaked message received while hidden")
	}

	// Second F10 resumes burner session and shows both original and newly arrived messages.
	updated, _ = bm.Update(tea.KeyMsg{Type: tea.KeyF10})
	bm = updated.(uiModel)
	if bm.privacyCurtain || !bm.textarea.Focused() {
		t.Fatalf("expected second F10 to resume burner chat with focused textarea")
	}
	resumedView := bm.View()
	if !strings.Contains(resumedView, "top secret coordinates") || !strings.Contains(resumedView, "arrived while hidden") {
		t.Fatalf("resumed burner view missing buffered messages:\n%s", resumedView)
	}

	// 2. Vault-backed session: F10 locks with real Argon2id master passphrase verification.
	withTempVeilDir(t)
	rootKey, err := vault.Create([]byte("super-secret-vault-pass"))
	if err != nil {
		t.Fatalf("vault.Create failed: %v", err)
	}

	vm := initialModel(map[string]vault.Contact{}, false)
	vm.rootKey = rootKey
	vm.peerAddress = "vaultpeeronion99999"
	vm.peerNick = "Bob"
	vm.enterChatReset()
	vm.appendChatMessage("Bob", "classified vault chat", false, false, vm.peerAddress)
	updated, _ = vm.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	vm = updated.(uiModel)

	updated, _ = vm.Update(tea.KeyMsg{Type: tea.KeyF10})
	vm = updated.(uiModel)
	if !vm.privacyCurtain || !vm.curtainPassInput.Focused() {
		t.Fatalf("expected F10 to lock vault session and focus curtainPassInput")
	}
	lockedView := vm.View()
	if rows := strings.Count(lockedView, "\n") + 1; rows != 28 {
		t.Fatalf("Locked Privacy Curtain rendered %d rows, want exact 28", rows)
	}
	if !strings.Contains(lockedView, "LOCKED") || !strings.Contains(lockedView, "Enter master passphrase") {
		t.Fatalf("Locked Privacy Curtain missing LOCKED badge or prompt:\n%s", lockedView)
	}
	if !strings.Contains(lockedView, "Tor remains connected; incoming messages stay buffered in RAM.") {
		t.Fatalf("Locked Privacy Curtain wrapped RAM status line across multiple lines:\n%s", lockedView)
	}
	if strings.Contains(lockedView, "classified vault chat") || strings.Contains(lockedView, "vaultpeeronion") {
		t.Fatalf("Locked Privacy Curtain leaked session info:\n%s", lockedView)
	}

	// Pressing F10 again must NOT bypass passphrase lock.
	updated, _ = vm.Update(tea.KeyMsg{Type: tea.KeyF10})
	vm = updated.(uiModel)
	if !vm.privacyCurtain {
		t.Fatalf("second F10 bypassed passphrase lock!")
	}

	// Empty Enter must NOT burn a failed attempt.
	updated, _ = vm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	vm = updated.(uiModel)
	if !vm.privacyCurtain || vm.curtainFailedAttempts != 0 {
		t.Fatalf("empty Enter should not increment failed attempts, got %d", vm.curtainFailedAttempts)
	}

	// 1st wrong passphrase shows 2 attempts remaining (single-line) and never leaks into m.textarea.
	vm.curtainPassInput.SetValue("wrong-pass-1")
	updated, _ = vm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	vm = updated.(uiModel)
	if !vm.privacyCurtain || vm.curtainFailedAttempts != 1 || !strings.Contains(vm.View(), "Incorrect passphrase — 2 attempts remaining before /panic wipe.") || vm.textarea.Value() != "" {
		t.Fatalf("1st wrong attempt mismatch: curtain=%v fails=%d err=%q textarea=%q",
			vm.privacyCurtain, vm.curtainFailedAttempts, vm.curtainErr, vm.textarea.Value())
	}

	// 2nd wrong passphrase shows FINAL attempt warning (single-line).
	vm.curtainPassInput.SetValue("wrong-pass-2")
	updated, _ = vm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	vm = updated.(uiModel)
	if !vm.privacyCurtain || vm.curtainFailedAttempts != 2 || !strings.Contains(vm.View(), "Incorrect passphrase — FINAL attempt before /panic wipe!") {
		t.Fatalf("2nd wrong attempt mismatch: curtain=%v fails=%d err=%q",
			vm.privacyCurtain, vm.curtainFailedAttempts, vm.curtainErr)
	}

	// Background message arrives silently while locked.
	updated, _ = vm.Update(chatMsg{content: "msg during lock"})
	vm = updated.(uiModel)
	if strings.Contains(vm.View(), "msg during lock") {
		t.Fatalf("Locked Privacy Curtain leaked newly arrived message")
	}

	// Correct master passphrase unlocks cleanly, resets attempt counter, and shows buffered messages.
	vm.curtainPassInput.SetValue("super-secret-vault-pass")
	updated, _ = vm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	vm = updated.(uiModel)
	if vm.privacyCurtain || vm.curtainErr != "" || vm.curtainFailedAttempts != 0 || vm.curtainPassInput.Value() != "" || !vm.textarea.Focused() {
		t.Fatalf("correct passphrase failed to unlock cleanly: curtain=%v fails=%d err=%q val=%q focused=%v",
			vm.privacyCurtain, vm.curtainFailedAttempts, vm.curtainErr, vm.curtainPassInput.Value(), vm.textarea.Focused())
	}
	unlockedView := vm.View()
	if !strings.Contains(unlockedView, "classified vault chat") || !strings.Contains(unlockedView, "msg during lock") {
		t.Fatalf("unlocked view missing buffered chat messages:\n%s", unlockedView)
	}

	// 3. Three consecutive wrong passphrases trigger silent executePanic() and wipe session RAM.
	var panicBuf bytes.Buffer
	panicCalled := false
	prevExit, prevOut, prevClip := panicExitFunc, panicOut, panicClearClipboardFunc
	panicExitFunc = func(int) { panicCalled = true }
	panicOut = &panicBuf
	panicClearClipboardFunc = func() error { return nil }
	t.Cleanup(func() {
		panicExitFunc, panicOut, panicClearClipboardFunc = prevExit, prevOut, prevClip
	})

	updated, _ = vm.Update(tea.KeyMsg{Type: tea.KeyF10})
	vm = updated.(uiModel)
	for i := 1; i <= 3; i++ {
		vm.curtainPassInput.SetValue(fmt.Sprintf("intruder-%d", i))
		updated, _ = vm.Update(tea.KeyMsg{Type: tea.KeyEnter})
		vm = updated.(uiModel)
	}
	if !panicCalled || vm.privacyCurtain || vm.rootKey != nil || len(vm.messages) != 0 {
		t.Fatalf("3rd failed unlock attempt did not execute silent /panic wipe: panicCalled=%v curtain=%v rootKeyNil=%v msgs=%d",
			panicCalled, vm.privacyCurtain, vm.rootKey == nil, len(vm.messages))
	}
}

func TestPassiveCaptureSoftwareNoticeRenderedInNoticeBox(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	m.peerAddress = "aliceonionaddr"
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 28})
	m = updated.(uiModel)

	// Clean scan produces zero UI noise.
	updated, _ = m.Update(captureCheckMsg{detected: nil})
	m = updated.(uiModel)
	if len(m.messages) != 0 {
		t.Fatalf("expected zero messages on clean capture scan, got %d", len(m.messages))
	}

	// Detected tools render cleanly inside an amber Notice box as a bulleted dot list.
	updated, _ = m.Update(captureCheckMsg{detected: []string{"Discord", "NVIDIA Overlay", "Xbox Game Bar"}})
	m = updated.(uiModel)
	view := m.View()
	for _, want := range []string{
		"╭─ Notice",
		"⚠  Screen-capture / remote software detected:",
		"• Discord",
		"• NVIDIA Overlay",
		"• Xbox Game Bar",
		"It is suggested to close these apps before continuing.",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("capture notice view missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "anti-spyware") {
		t.Fatalf("capture notice should not include removed anti-spyware parenthetical:\n%s", view)
	}
}

func TestIdleAutoLockEngagesPrivacyCurtain(t *testing.T) {
	baseTime := time.Date(2026, 12, 28, 23, 30, 0, 0, time.UTC)
	curTime := baseTime
	prevNow := nowFunc
	nowFunc = func() time.Time { return curTime }
	t.Cleanup(func() { nowFunc = prevNow })

	// Validate ParseAutoLockDuration guardrails.
	if d, err := ParseAutoLockDuration("off"); err != nil || d != 0 {
		t.Fatalf("ParseAutoLockDuration(off) = %v, %v", d, err)
	}
	if _, err := ParseAutoLockDuration("5s"); err == nil {
		t.Fatalf("expected error for sub-30s auto-lock duration")
	}
	if d, err := ParseAutoLockDuration("2m"); err != nil || d != 2*time.Minute {
		t.Fatalf("ParseAutoLockDuration(2m) = %v, %v", d, err)
	}

	m := initialModel(map[string]vault.Contact{}, false)
	if m.autoLockAfter != DefaultAutoLockDuration {
		t.Fatalf("expected default autoLockAfter=%s, got %s", DefaultAutoLockDuration, m.autoLockAfter)
	}
	m.rootKey = bytes.Repeat([]byte{0x22}, vault.KeySize)
	m.peerAddress = "aliceonionaddr"

	// Waiting on StateLoading for 6 minutes must NOT auto-lock before a peer connects.
	m.state = StateLoading
	m.lastActivityAt = baseTime
	curTime = baseTime.Add(6 * time.Minute)
	updated, _ := m.Update(autoLockTickMsg{})
	m = updated.(uiModel)
	if m.privacyCurtain {
		t.Fatalf("auto-lock must not engage during StateLoading wait screen")
	}

	curTime = baseTime
	m.lastActivityAt = baseTime
	m.enterChatReset()
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// Opening chat banner must surface the active 5m auto-lock notice cleanly.
	if !strings.Contains(m.View(), "Auto-lock active (5m idle") {
		t.Fatalf("expected active auto-lock indicator in chat welcome banner:\n%s", m.View())
	}

	// Override to /autolock 1m inside chat.
	m.textarea.SetValue("/autolock 1m")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.autoLockAfter != time.Minute || cmd == nil {
		t.Fatalf("expected /autolock 1m to configure 1m timer, got dur=%v cmdNil=%v", m.autoLockAfter, cmd == nil)
	}

	// After 30s idle, tick must NOT lock yet.
	curTime = baseTime.Add(30 * time.Second)
	updated, _ = m.Update(autoLockTickMsg{})
	m = updated.(uiModel)
	if m.privacyCurtain {
		t.Fatalf("auto-lock engaged prematurely at 30s")
	}

	// After 61s idle, tick MUST engage passphrase-locked Privacy Curtain.
	curTime = baseTime.Add(61 * time.Second)
	updated, _ = m.Update(autoLockTickMsg{})
	m = updated.(uiModel)
	if !m.privacyCurtain || !m.curtainPassInput.Focused() {
		t.Fatalf("expected idle auto-lock to engage locked Privacy Curtain at 61s")
	}
}

func TestTaskbarBellTriggersAndToggles(t *testing.T) {
	bells := 0
	prevBell := ringBellFunc
	ringBellFunc = func() { bells++ }
	t.Cleanup(func() { ringBellFunc = prevBell })

	m := initialModel(map[string]vault.Contact{}, false)
	m.peerAddress = "aliceonionaddr"
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// Default ON: incoming chat message triggers bell once.
	updated, _ = m.Update(chatMsg{content: "ping!"})
	m = updated.(uiModel)
	if bells != 1 {
		t.Fatalf("expected 1 bell on incoming chat message, got %d", bells)
	}

	// /bell off silences future alerts.
	m.textarea.SetValue("/bell off")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	updated, _ = m.Update(chatMsg{content: "quiet ping"})
	m = updated.(uiModel)
	if m.bellEnabled || bells != 1 {
		t.Fatalf("expected /bell off to silence alerts, got enabled=%v bells=%d", m.bellEnabled, bells)
	}

	// /bell on re-enables alerts.
	m.textarea.SetValue("/bell on")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	updated, _ = m.Update(chatMsg{content: "loud ping"})
	m = updated.(uiModel)
	if !m.bellEnabled || bells != 2 {
		t.Fatalf("expected /bell on to resume alerts, got enabled=%v bells=%d", m.bellEnabled, bells)
	}
}

func TestInlineSlashCommandHintAndRightArrowCompletion(t *testing.T) {
	// 1:1 mode hides room-only commands; Room Host mode surfaces /admit.
	if m1to1 := matchSlashCommands("/ad", false, false); len(m1to1) != 1 || m1to1[0].cmd != "/add" {
		t.Fatalf("expected only /add for '/ad' in 1:1 mode, got %+v", m1to1)
	}
	if mHost := matchSlashCommands("/ad", true, true); len(mHost) != 2 || mHost[0].cmd != "/admit" {
		t.Fatalf("expected [/admit /add] for '/ad' in Room Host mode, got %+v", mHost)
	}

	m := initialModel(map[string]vault.Contact{}, false)
	m.roomMode = true
	m.roomIsHost = true
	m.roomMaxPeers = 4
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// Typing "/ad" displays inline completion hint in Input Box top border with exact 28-row budget.
	m.textarea.SetValue("/ad")
	m.textarea.CursorEnd()
	hintView := m.View()
	if rows := strings.Count(hintView, "\n") + 1; rows != 28 {
		t.Fatalf("Input Box with inline slash hint rendered %d rows, want exact 28", rows)
	}
	if !strings.Contains(hintView, "/admit") || !strings.Contains(hintView, "→ complete") {
		t.Fatalf("expected inline slash hint in Input Box top border:\n%s", hintView)
	}

	// Pressing Right Arrow completes "/ad" -> "/admit " and updates hint to live argument syntax.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(uiModel)
	if m.textarea.Value() != "/admit " {
		t.Fatalf("expected Right Arrow completion '/admit ', got %q", m.textarea.Value())
	}
	argHintView := m.View()
	if !strings.Contains(argHintView, "/admit <peer|all>") || !strings.Contains(argHintView, "Admit waiting lobby guest") {
		t.Fatalf("expected live argument syntax hint after completion:\n%s", argHintView)
	}
}
