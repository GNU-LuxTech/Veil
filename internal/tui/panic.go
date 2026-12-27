// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/GNU-LuxTech/Veil/internal/clipboard"
	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	veiltor "github.com/GNU-LuxTech/Veil/internal/tor"
	"github.com/GNU-LuxTech/Veil/internal/vault"
)

const ansiClearScrollback = "\033[2J\033[3J\033[H"

// Swappable hooks for isolated unit testing without terminating the test runner
// or wiping/modifying the developer's live clipboard.
var (
	panicExitFunc                     = os.Exit
	panicOut                io.Writer = os.Stdout
	panicClearClipboardFunc           = clipboard.ClearAndHistory
	copyClipboardFunc                 = clipboard.CopySensitive
)

// wipeModelMemory performs best-effort in-memory scrubbing of keys, passphrases, session state,
// and UI buffers, closes network/Tor/file handles, and prompts the Go GC to release freed pages.
// Note: Go's garbage collector and immutable strings prevent guaranteeing 100% physical DRAM erasure.
func wipeModelMemory(m *uiModel) {
	if m == nil {
		return
	}

	if m.sess != nil {
		_ = m.sess.Close()
		m.sess = nil
	} else if m.conn != nil {
		_ = m.conn.Close()
	}
	m.conn = nil

	if m.activeTransfer != nil && m.activeTransfer.OutputFile != nil {
		_ = m.activeTransfer.OutputFile.Close()
		m.activeTransfer.OutputFile = nil
	}
	m.activeTransfer = nil
	m.pendingOffer = nil
	m.sendingFilePath = ""

	if m.onion != nil {
		_ = m.onion.Close()
		m.onion = nil
	}
	if m.t != nil {
		veiltor.StopForPanic(m.t)
		m.t = nil
	}

	// Zero mutable secret byte slices.
	crypto.WipeBytes(m.rootKey)
	crypto.WipeBytes(m.myIdentity)
	crypto.WipeBytes(m.tempPassBuf)
	crypto.WipeBytes(m.changePassCurBuf)
	crypto.WipeBytes(m.changePassNewBuf)
	m.rootKey = nil
	m.myIdentity = nil
	m.tempPassBuf = nil
	m.changePassCurBuf = nil
	m.changePassNewBuf = nil

	// Clear chat messages and contacts map.
	for i := range m.messages {
		m.messages[i] = ""
	}
	m.messages = nil
	for k := range m.contacts {
		m.contacts[k] = vault.Contact{}
		delete(m.contacts, k)
	}
	m.contacts = nil

	// Clear metadata strings and input widgets.
	m.peerAddress = ""
	m.peerNick = ""
	m.peerPubB64 = ""
	m.sasCode = ""
	m.hexFingerprint = ""
	m.menuStatusMsg = ""
	m.joinStatusMsg = ""
	m.copyStatusMsg = ""
	m.supportStatusMsg = ""
	m.passphraseErr = ""
	m.loadingMsg = ""
	m.fatalError = ""

	m.viewport.SetContent("")
	m.licenseViewport.SetContent("")
	m.supportViewport.SetContent("")
	m.verboseViewport.SetContent("")
	m.chatFocus = FocusInput
	m.chatAutoTail = true
	m.verboseDummyTx = 0
	m.verboseDummyRx = 0
	m.textarea.Reset()
	m.passphraseInput.SetValue("")
	m.textinput.SetValue("")
	m.joinNickInput.SetValue("")
	m.sasNickInput.SetValue("")
	diag.Default.Wipe()

	runtime.GC()
	debug.FreeOSMemory()
}

// executePanic executes the emergency wipe sequence, clears the active clipboard and
// unpinned Windows Clipboard History (Win+V), optionally shreds ~/.veil/ on disk,
// clears the terminal and scrollback buffer, and exits cleanly.
func executePanic(m *uiModel, shredDisk bool) {
	wipeModelMemory(m)
	_ = panicClearClipboardFunc()
	if shredDisk {
		_ = vault.ShredVeilDir()
	}
	_, _ = fmt.Fprint(panicOut, ansiClearScrollback)
	panicExitFunc(0)
}
