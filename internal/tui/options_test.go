// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestPassphraseCtrlBEntersBurnerModeWithoutTouchingDisk(t *testing.T) {
	dir := withTempVeilDir(t)

	for _, startState := range []AppState{StateCreatePassphrase, StateEnterPassphrase} {
		m := initialModel(map[string]vault.Contact{}, false)
		m.state = startState
		m.passphraseInput.SetValue("partial-secret")
		partialBuf := []byte("first-pass-attempt")
		m.tempPassBuf = partialBuf
		m.confirmMode = true
		updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
		m = updated.(uiModel)

		// Passphrase card must advertise the [Ctrl+B] burner shortcut.
		if !strings.Contains(m.View(), "[Ctrl+B] burner") {
			t.Fatalf("state=%v missing [Ctrl+B] burner hint:\n%s", startState, m.View())
		}

		// Pressing Ctrl+B scrubs partial inputs, skips vault disk I/O, generates RAM-only key, and opens Main Menu.
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
		m = updated.(uiModel)

		if m.state != StateMainMenu {
			t.Fatalf("state=%v Ctrl+B got state=%v, want StateMainMenu", startState, m.state)
		}
		if !m.burnerMode || m.rootKey != nil || len(m.myIdentity) != ed25519.PrivateKeySize {
			t.Fatalf("state=%v Ctrl+B burner state invalid: burner=%v rootKeyNil=%v idLen=%d",
				startState, m.burnerMode, m.rootKey == nil, len(m.myIdentity))
		}
		if m.passphraseInput.Value() != "" || m.confirmMode || m.tempPassBuf != nil {
			t.Fatalf("state=%v Ctrl+B did not scrub passphrase input state", startState)
		}
		for _, b := range partialBuf {
			if b != 0 {
				t.Fatalf("state=%v Ctrl+B did not wipe tempPassBuf bytes", startState)
			}
		}
		menuView := m.View()
		if !strings.Contains(menuView, "BURNER") || strings.Contains(menuView, "Change Master Passphrase") {
			t.Fatalf("state=%v Ctrl+B Main Menu should reflect burner mode:\n%s", startState, menuView)
		}

		// Confirm zero vault files were written to disk.
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("ReadDir(%s) failed: %v", dir, err)
		}
		if len(entries) != 0 {
			t.Fatalf("state=%v Ctrl+B unexpectedly created files on disk: %v", startState, entries)
		}
	}
}

func TestHostAndJoinSessionOptionsModalFlow(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(false)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	_, vaultPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}
	vaultPrivCopy := append(ed25519.PrivateKey(nil), vaultPriv...)

	longOnion := "xergprunqc72ab34cd56ef78gh90ij12kl34mn56op78qr90stuvn57a"
	m := initialModel(map[string]vault.Contact{
		"alice": {Name: "Alice", Address: longOnion, Verified: true},
	}, false)
	m.rootKey = bytes.Repeat([]byte{0x42}, vault.KeySize)
	m.vaultIdentity = vaultPriv
	m.myIdentity = vaultPriv
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// 1. Host flow: Main Menu -> Host a Chat -> StateSessionOptions -> Esc returns to Main Menu.
	m.list.Select(0)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateSessionOptions || !m.isServer {
		t.Fatalf("expected StateSessionOptions (isServer=true), got state=%v isServer=%v", m.state, m.isServer)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(uiModel)
	if m.state != StateMainMenu {
		t.Fatalf("expected Esc from Host Session Options to return to StateMainMenu, got %v", m.state)
	}

	// Re-open Host Session Options and toggle all 3 checkboxes using both real-terminal
	// KeyRunes(' ') (what Windows Bubble Tea sends for Spacebar) and tea.KeySpace.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}}) // real Windows Spacebar -> Verbose ON
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace}) // KeySpace -> Auto-Accept ON
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}}) // real Windows Spacebar -> Burner ON
	m = updated.(uiModel)

	if !m.optVerbose || !m.optAutoAccept || !m.optBurner {
		t.Fatalf("expected all 3 options checked, got verbose=%v auto=%v burner=%v", m.optVerbose, m.optAutoAccept, m.optBurner)
	}

	// Verify centered card geometry & exact row budget across standard viewports.
	for _, size := range [][2]int{{80, 24}, {100, 28}, {120, 34}} {
		w, h := size[0], size[1]
		updated, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		m = updated.(uiModel)
		view := m.View()
		lines := strings.Split(view, "\n")
		if len(lines) != h {
			t.Fatalf("StateSessionOptions (%dx%d) rendered %d rows, want exact %d", w, h, len(lines), h)
		}
		for _, want := range []string{"Host Session Options", "BURNER", "[X] Verbose (-v)", "[X] Auto-Accept", "[X] Burner", "NO WARRANTY"} {
			if !strings.Contains(view, want) {
				t.Fatalf("StateSessionOptions (%dx%d) missing %q:\n%s", w, h, want, view)
			}
		}
	}

	// Press Enter to launch Host session with all 3 options applied.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateLoading || cmd == nil {
		t.Fatalf("expected StateLoading with startTorCmd after Enter, got state=%v cmdNil=%v", m.state, cmd == nil)
	}
	if !diag.IsEnabled() || !m.showVerboseDrawer || !m.autoAccept || !m.sessionBurner {
		t.Fatalf("options not applied on launch: diag=%v drawer=%v auto=%v sessionBurner=%v",
			diag.IsEnabled(), m.showVerboseDrawer, m.autoAccept, m.sessionBurner)
	}
	if bytes.Equal(m.myIdentity, vaultPrivCopy) {
		t.Fatalf("expected distinct throwaway Ed25519 identity when per-session Burner enabled")
	}
	if m.activeVaultKey() != nil {
		t.Fatalf("expected activeVaultKey() == nil during per-session Burner mode")
	}

	// Returning from StateFatalError back to Main Menu must restore the unlocked vault identity.
	throwawayRef := m.myIdentity
	m.state = StateFatalError
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(uiModel)
	if m.state != StateMainMenu || m.sessionBurner || !bytes.Equal(m.myIdentity, vaultPrivCopy) {
		t.Fatalf("expected vaultIdentity restored after leaving burner session")
	}
	for _, b := range throwawayRef {
		if b != 0 {
			t.Fatalf("expected throwaway burner key zeroed on restoreVaultIdentity")
		}
	}

	// 2. Join flow: Main Menu -> Join a Chat -> Pick Alice -> Enter -> Join Session Options -> Esc returns to Join.
	for idx, item := range m.list.Items() {
		if mi, ok := item.(menuItem); ok && mi == "Join a Chat (Connect)" {
			m.list.Select(idx)
			break
		}
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateInputAddress {
		t.Fatalf("expected StateInputAddress after selecting Join, got %v", m.state)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateSessionOptions || m.isServer || m.peerAddress != longOnion {
		t.Fatalf("expected Join StateSessionOptions for Alice, got state=%v isServer=%v peer=%q", m.state, m.isServer, m.peerAddress)
	}
	joinOptView := m.View()
	if !strings.Contains(joinOptView, "Join Session Options") || !strings.Contains(joinOptView, "Alice") {
		t.Fatalf("Join Session Options missing title or target contact:\n%s", joinOptView)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(uiModel)
	if m.state != StateInputAddress {
		t.Fatalf("expected Esc from Join Session Options to return to StateInputAddress, got %v", m.state)
	}

	// 3. Global burner mode locks the Burner checkbox ON.
	bm := initialModel(map[string]vault.Contact{}, true)
	bm.openSessionOptions(true, false)
	updated, _ = bm.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	bm = updated.(uiModel)
	bm.optCursor = 2
	updated, _ = bm.Update(tea.KeyMsg{Type: tea.KeySpace})
	bm = updated.(uiModel)
	if !bm.optBurner || !strings.Contains(bm.View(), "Locked ON") {
		t.Fatalf("expected Burner checkbox locked ON when m.burnerMode=true")
	}
}

func TestPreSessionCardHintsAndFootersStaySingleLine(t *testing.T) {
	assertSingleLine := func(t *testing.T, screen, view, want string) {
		t.Helper()
		for _, line := range strings.Split(view, "\n") {
			if strings.Contains(line, want) {
				return
			}
		}
		t.Fatalf("%s wrapped %q across multiple lines:\n%s", screen, want, view)
	}

	m := initialModel(map[string]vault.Contact{}, false)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// Main Menu footer must fit on one line.
	m.state = StateMainMenu
	assertSingleLine(t, "Main Menu", m.View(), "[↑↓] move  ·  [Enter] select  ·  [q] quit  ·  [F12] panic")

	// Create Vault prompt must fit on one line.
	m.state = StateCreatePassphrase
	assertSingleLine(t, "Create Vault", m.View(), "Create a master passphrase to secure your local identity:")

	// Host Session Options hints (all 3 options) must each fit on one line.
	m.openSessionOptions(true, false)
	for i, want := range []string{
		"Open RAM-only split diagnostics drawer from Tor boot.",
		"Auto-accept incoming connections & file offers from saved contacts.",
		"Use a throwaway RAM-only .onion identity for this session.",
	} {
		m.optCursor = i
		assertSingleLine(t, "Host Session Options", m.View(), want)
	}

	// Feedback Step 1/3 Security Notice hint, Step 3/3 OPSEC note, and outside-Tor confirm must each fit on one line.
	m.state = StateFeedback
	m.resetFeedbackWizard()
	m.feedbackCat = FeedbackSecurity
	assertSingleLine(t, "Feedback Step 1/3", m.View(), "Private disclosure via "+ContactEmail+" (never public GitHub).")

	m.feedbackTitleInput.SetValue("Audit note")
	m.feedbackStep = 2
	assertSingleLine(t, "Feedback Step 3/3 Security", m.View(), "Private disclosure: "+ContactEmail+" only — never public GitHub.")

	m.feedbackCat = FeedbackBug
	m.feedbackConfirmURL = buildGitHubIssueURL(FeedbackBug, "Bug", "Details", true)
	m.feedbackConfirmLabel = "external browser"
	assertSingleLine(t, "Feedback Step 3/3 Confirm", m.View(), "Launch external browser OUTSIDE Tor? Uses your regular network. [y/N]")
}
