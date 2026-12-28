// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	veiltor "github.com/GNU-LuxTech/Veil/internal/tor"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestVerboseDrawerToggleAndLayout(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(false)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	m := initialModel(map[string]vault.Contact{}, false)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(uiModel)

	// Verify screen gating: only session screens support the drawer.
	sessionStates := []AppState{StateLoading, StatePrompt, StateKeyMismatchWarning, StateChat, StateFatalError}
	for _, st := range sessionStates {
		m.state = st
		if !m.supportsVerboseDrawer() {
			t.Fatalf("expected supportsVerboseDrawer() == true for state %v", st)
		}
	}
	preSessionStates := []AppState{StateSplash, StateCreatePassphrase, StateEnterPassphrase, StateChangePassphrase, StateMainMenu, StateInputAddress, StateSessionOptions, StateLicense, StateSupport, StateFeedback, StateRoomKnock}
	for _, st := range preSessionStates {
		m.state = st
		if m.supportsVerboseDrawer() {
			t.Fatalf("expected supportsVerboseDrawer() == false for state %v", st)
		}
	}

	// In StateChat, Ctrl+L is a no-op when verbose mode is OFF (must not activate verbose on the fly).
	m.state = StateChat
	m.recalcLayout()
	fullChatH := m.viewport.Height
	if m.showVerboseDrawer || diag.IsEnabled() {
		t.Fatalf("expected drawer and verbose disabled initially")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	if m.showVerboseDrawer || diag.IsEnabled() {
		t.Fatalf("expected Ctrl+L to be a no-op when verbose mode is off")
	}
	if m.viewport.Height != fullChatH {
		t.Fatalf("expected chat viewport height unchanged (%d), got %d", fullChatH, m.viewport.Height)
	}

	// Bare /verbose prints usage locally and never changes state.
	m.textarea.SetValue("/verbose")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.showVerboseDrawer || diag.IsEnabled() {
		t.Fatalf("expected bare /verbose not to change verbose or drawer state")
	}
	if !strings.Contains(strings.Join(m.messages, "\n"), "Usage: /verbose on | off") {
		t.Fatalf("expected usage hint for bare /verbose")
	}

	// /verbose on turns on-the-fly verbose ON and opens the drawer.
	m.textarea.SetValue("/verbose on")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if !m.showVerboseDrawer || !diag.IsEnabled() {
		t.Fatalf("expected /verbose on to enable verbose mode and open drawer")
	}
	if m.viewport.Height >= fullChatH {
		t.Fatalf("expected chat viewport height (%d) to shrink below full height (%d)", m.viewport.Height, fullChatH)
	}
	if !strings.Contains(m.View(), "DIAGNOSTICS (-v)") {
		t.Fatalf("expected diagnostics drawer header in StateChat View()")
	}

	// Calling /verbose on again while already active must NEVER close the drawer.
	m.textarea.SetValue("/verbose on")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if !m.showVerboseDrawer || !diag.IsEnabled() {
		t.Fatalf("expected repeated /verbose on to keep drawer open and verbose enabled")
	}

	// Ctrl+L hides ONLY the drawer container while keeping verbose capture active.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	if m.showVerboseDrawer {
		t.Fatalf("expected Ctrl+L to hide drawer container")
	}
	if !diag.IsEnabled() {
		t.Fatalf("expected verbose capture to stay enabled while drawer is hidden by Ctrl+L")
	}
	if m.viewport.Height != fullChatH {
		t.Fatalf("expected chat viewport height restored to %d while drawer is hidden, got %d", fullChatH, m.viewport.Height)
	}

	// Events logged while hidden are captured and visible when Ctrl+L re-opens the drawer.
	diag.Debug("captured while hidden")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	if !m.showVerboseDrawer || !diag.IsEnabled() {
		t.Fatalf("expected second Ctrl+L to re-open drawer container")
	}
	if !strings.Contains(m.View(), "captured while hidden") {
		t.Fatalf("expected line logged while hidden to appear upon re-opening drawer")
	}

	// Hide with Ctrl+L, then /verbose on must re-open the drawer (never disable verbose).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	m.textarea.SetValue("/verbose on")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if !m.showVerboseDrawer || !diag.IsEnabled() {
		t.Fatalf("expected /verbose on after Ctrl+L hide to re-open drawer without disabling verbose")
	}

	// /verbose off disables verbose mode AND closes the drawer.
	m.textarea.SetValue("/verbose off")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.showVerboseDrawer || diag.IsEnabled() {
		t.Fatalf("expected /verbose off to disable verbose mode and close drawer")
	}
	if m.viewport.Height != fullChatH {
		t.Fatalf("expected chat viewport height restored to %d, got %d", fullChatH, m.viewport.Height)
	}
}

func TestVerboseDrawerTabFocusAndScroll(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(true)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	for i := 0; i < 40; i++ {
		diag.Debug("trace line %d", i)
	}

	m := initialModel(map[string]vault.Contact{}, false)
	m.state = StateChat
	m.showVerboseDrawer = true
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(uiModel)
	m.syncVerboseViewport()

	if m.chatFocus != FocusInput || !m.verboseAutoTail {
		t.Fatalf("expected initial chatFocus=FocusInput, autoTail=true")
	}

	// First Tab moves Input -> Chat; second Tab moves Chat -> Diagnostics and blurs textarea.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	if m.chatFocus != FocusChat {
		t.Fatalf("expected first Tab to focus Chat Box, got %v", m.chatFocus)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	if m.chatFocus != FocusDiagnostics {
		t.Fatalf("expected second Tab to focus Diagnostics drawer, got %v", m.chatFocus)
	}
	if m.textarea.Focused() {
		t.Fatalf("expected chat textarea blurred while diagnostics drawer is focused")
	}

	// PageUp scrolls up and pauses auto-tail.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = updated.(uiModel)
	if m.verboseAutoTail {
		t.Fatalf("expected verboseAutoTail=false after PgUp")
	}
	if !strings.Contains(m.View(), "PAUSED") {
		t.Fatalf("expected PAUSED badge in drawer header while scrolled up")
	}

	// End jumps to bottom and resumes auto-tail.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	m = updated.(uiModel)
	if !m.verboseAutoTail {
		t.Fatalf("expected verboseAutoTail=true after End")
	}

	// Esc returns focus directly to chat Input Box.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(uiModel)
	if m.chatFocus != FocusInput {
		t.Fatalf("expected Esc to return focus from drawer to FocusInput, got %v", m.chatFocus)
	}
	if !m.textarea.Focused() {
		t.Fatalf("expected chat textarea refocused after Esc")
	}
}

func TestPanicWipesVerboseHub(t *testing.T) {
	origVerbose := diag.IsEnabled()
	prevExit := panicExitFunc
	prevOut := panicOut
	prevClip := panicClearClipboardFunc
	var out bytes.Buffer
	panicExitFunc = func(int) {}
	panicOut = &out
	panicClearClipboardFunc = func() error { return nil }
	diag.Default.Wipe()
	diag.SetEnabled(true)
	t.Cleanup(func() {
		panicExitFunc = prevExit
		panicOut = prevOut
		panicClearClipboardFunc = prevClip
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	diag.Debug("sensitive session trace entry")
	diag.Default.IncDummyTx()
	diag.Default.IncDummyRx()

	m := initialModel(map[string]vault.Contact{}, false)
	m.showVerboseDrawer = true
	m.syncVerboseViewport()

	executePanic(&m)

	entries, dTx, dRx := diag.Default.Snapshot()
	if len(entries) != 0 || dTx != 0 || dRx != 0 {
		t.Fatalf("expected executePanic to wipe diag.Default, got entries=%d tx=%d rx=%d", len(entries), dTx, dRx)
	}
	if m.verboseDummyTx != 0 || m.verboseDummyRx != 0 || m.chatFocus != FocusInput {
		t.Fatalf("expected model verbose state cleared on panic")
	}
}

func TestCircuitReadOnlyCommandAndSnapshot(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(false)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	raw := "15 BUILT $1111222233334444~MyGuard,$2222333344445555~MidRelay,$3333444455556666~RendPoint PURPOSE=HS_SERVICE_REND\n"
	parsed := veiltor.ParseCircuitStatus(raw, false, false)

	// Receiving circuitSnapshotMsg prints into chat without changing verbose or drawer state.
	m := initialModel(map[string]vault.Contact{}, false)
	m.state = StateChat
	updated, _ := m.Update(circuitSnapshotMsg{lines: parsed})
	m = updated.(uiModel)
	if m.showVerboseDrawer || diag.IsEnabled() {
		t.Fatalf("expected /circuit snapshot not to open drawer or enable verbose mode")
	}
	chatLog := strings.Join(m.messages, "\n")
	if !strings.Contains(chatLog, "Tor Circuit Snapshot:") || !strings.Contains(chatLog, "MyGuard (11112222)") {
		t.Fatalf("expected circuit snapshot in chat messages, got:\n%s", chatLog)
	}

	// Invalid /circuit argument prints local usage hint without touching Tor or state.
	m.textarea.SetValue("/circuit bogus")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if !strings.Contains(strings.Join(m.messages, "\n"), "Usage: /circuit [all]") {
		t.Fatalf("expected usage hint for invalid /circuit arg")
	}
}
