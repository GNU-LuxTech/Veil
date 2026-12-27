// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestChatClearCommandModes(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(true)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	runCmd := func(m uiModel, cmd string) uiModel {
		m.textarea.SetValue(cmd)
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		return updated.(uiModel)
	}

	m := initialModel(map[string]vault.Contact{}, false)
	m.enterChatReset()
	m.showVerboseDrawer = true
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// Populate both chat and diagnostics panes and simulate scrolled-up PAUSED states.
	m.messages = []string{"YOU: hello", "PEER: hi there"}
	m.chatAutoTail = false
	m.refreshChatViewport()
	diag.Info("first diag entry")
	diag.Default.IncDummyTx()
	m.verboseAutoTail = false
	m.syncVerboseViewport()

	// 1) /clear clears ONLY chat messages and resets chatAutoTail; diagnostics stay intact.
	m = runCmd(m, "/clear")
	if len(m.messages) != 0 {
		t.Fatalf("/clear left %d chat messages, want 0", len(m.messages))
	}
	if !m.chatAutoTail {
		t.Fatalf("/clear did not reset chatAutoTail=true")
	}
	entries, dTx, _ := diag.Default.Snapshot()
	if len(entries) != 1 || dTx != 1 {
		t.Fatalf("/clear should not clear diagnostics; got entries=%d dummyTx=%d", len(entries), dTx)
	}

	// 2) /clear diag clears ONLY diagnostics logs and resets verboseAutoTail; preserves chat, verbose mode & counters.
	m.messages = []string{"YOU: keep me"}
	m.refreshChatViewport()
	m = runCmd(m, "/clear diag")
	entries, dTx, _ = diag.Default.Snapshot()
	if len(entries) != 0 {
		t.Fatalf("/clear diag left %d diag entries, want 0", len(entries))
	}
	if dTx != 1 || !diag.IsEnabled() || !m.showVerboseDrawer || !m.verboseAutoTail {
		t.Fatalf("/clear diag altered verbose state unexpectedly: dTx=%d enabled=%v drawer=%v tail=%v",
			dTx, diag.IsEnabled(), m.showVerboseDrawer, m.verboseAutoTail)
	}
	joined := strings.Join(m.messages, "\n")
	if !strings.Contains(joined, "YOU: keep me") || !strings.Contains(joined, "Diagnostics drawer cleared.") {
		t.Fatalf("/clear diag should keep chat and append notice; got:\n%s", joined)
	}

	// 3) /clear all clears BOTH chat (100% blank) and diagnostics while keeping verbose active.
	diag.Info("second diag entry")
	m.chatAutoTail = false
	m.verboseAutoTail = false
	m.syncVerboseViewport()
	m = runCmd(m, "/clear all")
	if len(m.messages) != 0 {
		t.Fatalf("/clear all left %d chat messages, want 0", len(m.messages))
	}
	entries, _, _ = diag.Default.Snapshot()
	if len(entries) != 0 {
		t.Fatalf("/clear all left %d diag entries, want 0", len(entries))
	}
	if !m.chatAutoTail || !m.verboseAutoTail || !diag.IsEnabled() || !m.showVerboseDrawer {
		t.Fatalf("/clear all state mismatch: chatTail=%v verboseTail=%v enabled=%v drawer=%v",
			m.chatAutoTail, m.verboseAutoTail, diag.IsEnabled(), m.showVerboseDrawer)
	}

	// 4) Invalid argument shows usage without wiping existing messages.
	m.messages = []string{"YOU: still here"}
	diag.Info("still logged")
	m = runCmd(m, "/clear bogus")
	if !strings.Contains(strings.Join(m.messages, "\n"), "Usage: /clear [diag | all]") {
		t.Fatalf("expected usage hint on invalid /clear arg, got: %v", m.messages)
	}
	if entries, _, _ := diag.Default.Snapshot(); len(entries) != 1 {
		t.Fatalf("invalid /clear arg should not clear diagnostics")
	}

	// 5) /help lists /clear and /clear diag | all.
	m = runCmd(m, "/help")
	helpOut := strings.Join(m.messages, "\n")
	if !strings.Contains(helpOut, "/clear") || !strings.Contains(helpOut, "/clear diag | all") {
		t.Fatalf("/help missing /clear documentation:\n%s", helpOut)
	}
}

func TestClearDuringActiveFileTransferReanchorsAndCompletesSafely(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(uiModel)

	// Simulate an active file upload whose progress bar sits at index 3.
	m.messages = []string{"YOU: msg 1", "PEER: msg 2", "Peer accepted \"report.pdf\". Starting upload...", "[████░░░░] 50%"}
	m.activeTransfer = &TransferState{
		FileName:       "report.pdf",
		TotalSize:      1024,
		Transferred:    512,
		StartTime:      time.Now(),
		IsSending:      true,
		ProgressMsgIdx: 3,
	}

	// Run /clear mid-transfer: old messages are scrubbed and live progress bar re-anchors at index 0.
	m.textarea.SetValue("/clear")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)

	if len(m.messages) != 1 || m.activeTransfer == nil || m.activeTransfer.ProgressMsgIdx != 0 {
		t.Fatalf("expected active transfer progress re-anchored at idx 0; msgs=%d transfer=%+v", len(m.messages), m.activeTransfer)
	}
	if strings.Contains(m.messages[0], "msg 1") {
		t.Fatalf("old chat text survived /clear: %q", m.messages[0])
	}

	// Completing the upload must update cleanly without panicking.
	updated, _ = m.Update(fileProgressMsg{
		transferred: 1024,
		total:       1024,
		isSending:   true,
		done:        true,
	})
	m = updated.(uiModel)
	if m.activeTransfer != nil {
		t.Fatalf("expected activeTransfer cleared after upload completion")
	}
	if len(m.messages) != 1 || !strings.Contains(m.messages[0], "File transfer complete") {
		t.Fatalf("expected completion line at index 0, got: %v", m.messages)
	}
}
