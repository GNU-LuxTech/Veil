// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"

	"github.com/GNU-LuxTech/Veil/internal/clipboard"
	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/skull"
	veiltor "github.com/GNU-LuxTech/Veil/internal/tor"
	"github.com/GNU-LuxTech/Veil/internal/vault"
)

const ansiClearScrollback = "\033[2J\033[3J\033[H"

// Swappable hooks for isolated unit testing without terminating the test runner,
// closing the developer's terminal, stalling on animations, or modifying the live clipboard.
var (
	panicExitFunc                     = os.Exit
	panicOut                io.Writer = os.Stdout
	panicClearClipboardFunc           = clipboard.ClearAndHistory
	copyClipboardFunc                 = clipboard.CopySensitive
	nukeAnimateFunc                   = skull.Play
	nukeShredFunc                     = vault.ShredVeilDirWithProgress
	nukeCloseTerminalFunc             = skull.CloseParentTerminal
)

// wipeModelMemory performs best-effort in-memory scrubbing of keys, passphrases, session state,
// and UI buffers, closes network/Tor/file handles, and prompts the Go GC to release freed pages.
// Note: Go's garbage collector and immutable strings prevent guaranteeing 100% physical DRAM erasure.
func wipeModelMemory(m *uiModel) {
	if m == nil {
		return
	}

	m.cleanupRoomSession(true)
	m.roomMode = false
	m.roomIsHost = false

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
	m.gate = nil
	if m.t != nil {
		veiltor.StopForPanic(m.t)
		m.t = nil
	}

	// Zero mutable secret byte slices.
	crypto.WipeBytes(m.rootKey)
	crypto.WipeBytes(m.myIdentity)
	crypto.WipeBytes(m.vaultIdentity)
	crypto.WipeBytes(m.tempPassBuf)
	crypto.WipeBytes(m.changePassCurBuf)
	crypto.WipeBytes(m.changePassNewBuf)
	m.rootKey = nil
	m.myIdentity = nil
	m.vaultIdentity = nil
	m.sessionBurner = false
	m.tempPassBuf = nil
	m.changePassCurBuf = nil
	m.changePassNewBuf = nil

	// Clear chat messages and contacts map.
	for i := range m.messages {
		m.messages[i] = ""
	}
	m.messages = nil
	m.msgMeta = nil
	for i := range m.chatBannerLines {
		m.chatBannerLines[i] = ""
	}
	m.chatBannerLines = nil
	m.showChatBanner = false
	m.privacyCurtain = false
	m.curtainErr = ""
	m.curtainFailedAttempts = 0
	m.curtainPassInput.SetValue("")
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
	m.feedbackErr = ""
	m.feedbackStatusMsg = ""
	m.feedbackConfirmURL = ""
	m.feedbackConfirmLabel = ""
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
	m.feedbackTitleInput.SetValue("")
	m.feedbackBodyInput.Reset()
	diag.Default.Wipe()

	runtime.GC()
	debug.FreeOSMemory()
}

// executePanic runs the instant, silent emergency wipe sequence (/panic & F12):
// scrubs RAM, empties the active clipboard and unpinned Windows Clipboard History (Win+V),
// kills Tor, clears the terminal and scrollback buffer, and exits immediately while
// preserving the encrypted ~/.veil/ directory on disk.
func executePanic(m *uiModel) {
	wipeModelMemory(m)
	_ = panicClearClipboardFunc()
	_, _ = fmt.Fprint(panicOut, ansiClearScrollback)
	panicExitFunc(0)
}

// prepareNukeSync executes the synchronous, zero-delay first stage of /nuke inside Update()
// before Bubble Tea exits AltScreen: wipes RAM keys/messages/diagnostics, kills Tor, and
// clears clipboard + Win+V history, returning the completed real step labels for live display.
func prepareNukeSync(m *uiModel) []string {
	hadTor := m != nil && (m.t != nil || m.onion != nil)
	wipeModelMemory(m)

	steps := []string{"WIPED RAM & SESSION KEYS"}
	if hadTor {
		steps = append(steps, "TERMINATED TOR DAEMON")
	}
	_ = panicClearClipboardFunc()
	steps = append(steps, "CLEARED CLIPBOARD & WIN+V")
	return steps
}

// runNukeSequence runs after Bubble Tea exits AltScreen cleanly: shreds ~/.veil/ in the
// background while playing the centered glitching binary skull and streaming real completed
// destruction steps underneath, laughs once shredding finishes, clears screen & scrollback,
// attempts best-effort parent shell close, and exits cleanly.
func runNukeSequence(preSteps []string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	eventsCh := make(chan string, 32)
	shredDone := make(chan struct{})

	go func() {
		defer close(shredDone)
		defer close(eventsCh)
		_ = nukeShredFunc(func(step string) {
			if step != "" {
				eventsCh <- step
			}
		})
	}()

	opts := skull.NukeOptions(preSteps, eventsCh, shredDone)
	opts.Writer = panicOut
	_ = nukeAnimateFunc(ctx, opts)

	// Safety guarantee: never exit before background disk shredding finishes 100%.
	<-shredDone

	_, _ = fmt.Fprint(panicOut, ansiClearScrollback)
	_ = nukeCloseTerminalFunc()
	panicExitFunc(0)
}
