// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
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
