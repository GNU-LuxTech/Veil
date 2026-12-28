// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"strings"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/protocol"
	"github.com/GNU-LuxTech/Veil/internal/room"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m uiModel) isActiveBurner() bool {
	return m.burnerMode || m.sessionBurner
}

func (m uiModel) activeVaultKey() []byte {
	if m.isActiveBurner() {
		return nil
	}
	return m.rootKey
}

// triggerBell emits a taskbar-only ASCII terminal bell (\a) when enabled.
// Never sends plaintext previews to OS notification centers; silent on non-TTY/tests.
func (m uiModel) triggerBell() {
	if m.bellEnabled {
		ringBellFunc()
	}
}

// engagePrivacyCurtain locks or hides the active session behind the F10 Privacy Curtain.
func (m *uiModel) engagePrivacyCurtain() tea.Cmd {
	m.privacyCurtain = true
	m.curtainErr = ""
	m.curtainFailedAttempts = 0
	m.textarea.Blur()
	m.roomPassInput.Blur()
	if m.curtainRequiresPassphrase() {
		m.curtainPassInput.SetValue("")
		m.curtainPassInput.Focus()
		return textinput.Blink
	}
	return nil
}

// restoreVaultIdentity discards any per-session throwaway burner keypair and restores
// the user's unlocked vault Ed25519 identity when returning to Main Menu.
func (m *uiModel) restoreVaultIdentity() {
	if m.sessionBurner {
		crypto.WipeBytes(m.myIdentity)
		m.myIdentity = m.vaultIdentity
		m.sessionBurner = false
	}
}

// leaveSessionToMainMenu cleanly tears down any active 1:1 session, group room hub/client,
// pending file transfer, onion service, and Tor daemon, scrubs ephemeral chat state from RAM,
// restores the unlocked vault identity, and transitions back to StateMainMenu.
func (m *uiModel) leaveSessionToMainMenu(statusMsg string) {
	m.cleanupRoomSession(false)

	if m.activeTransfer != nil && m.activeTransfer.OutputFile != nil {
		_ = m.activeTransfer.OutputFile.Close()
		m.activeTransfer.OutputFile = nil
	}
	m.activeTransfer = nil
	m.pendingOffer = nil
	m.sendingFilePath = ""

	if m.sess != nil {
		_ = m.sess.Close()
		m.sess = nil
	} else if m.conn != nil {
		_ = m.conn.Close()
	}
	m.conn = nil

	if m.onion != nil {
		_ = m.onion.Close()
		m.onion = nil
	}
	m.gate = nil

	if m.t != nil {
		_ = m.t.Close()
		m.t = nil
	}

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
	m.curtainPassInput.Blur()
	m.viewport.SetContent("")
	m.textarea.Reset()
	m.textarea.Blur()

	m.isServer = false
	m.peerAddress = ""
	m.peerNick = ""
	m.peerPubB64 = ""
	m.peerVerified = false
	m.keyMismatchDetected = false
	m.sasCode = ""
	m.hexFingerprint = ""
	m.showSASModal = false
	m.sasPromptSaveContact = false
	m.sasNickInput.SetValue("")
	m.copyStatusMsg = ""
	m.loadingMsg = ""
	m.fatalError = ""
	m.chatSub = chatStream{}
	m.progressSub = nil

	m.restoreVaultIdentity()
	m.menuStatusMsg = statusMsg
	m.state = StateMainMenu
	m.chatFocus = FocusInput
	m.chatAutoTail = true
	m.recalcLayout()
	diag.Info("session closed — returned to Main Menu")
}

func (m *uiModel) openSessionOptions(isServer, isRoom bool) {
	m.isServer = isServer
	m.roomMode = isRoom
	m.roomIsHost = isRoom && isServer
	m.optCursor = 0
	m.roomOptFocus = 0
	m.optVerbose = diag.IsEnabled()
	m.optAutoAccept = m.autoAccept
	m.optBurner = m.burnerMode || m.sessionBurner
	if m.roomMaxPeers < room.MinPeers || m.roomMaxPeers > room.MaxPeersLimit {
		m.roomMaxPeers = room.DefaultMaxPeers
	}
	m.roomPassInput.SetValue("")
	m.roomPassInput.Placeholder = "Optional passcode (leave blank for open lobby)..."
	m.roomPassInput.Blur()
	m.state = StateSessionOptions
	m.recalcLayout()
}

func (m *uiModel) setRoomOptionFocus(idx int) tea.Cmd {
	m.roomOptFocus = (idx + 3) % 3
	if m.roomOptFocus == 2 {
		m.roomPassInput.Focus()
		return textinput.Blink
	}
	m.roomPassInput.Blur()
	return nil
}

func (m *uiModel) toggleCurrentSessionOption() {
	switch m.optCursor {
	case 0:
		m.optVerbose = !m.optVerbose
	case 1:
		m.optAutoAccept = !m.optAutoAccept
	case 2:
		if !m.burnerMode {
			m.optBurner = !m.optBurner
		}
	}
}

func (m uiModel) activateBurnerFromPassphrase() (tea.Model, tea.Cmd) {
	m.passphraseInput.SetValue("")
	crypto.WipeBytes(m.tempPassBuf)
	m.tempPassBuf = nil
	m.confirmMode = false
	m.passphraseErr = ""

	_, privKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		m.state = StateFatalError
		m.fatalError = "Failed to generate burner keypair: " + err.Error()
		return m, nil
	}

	m.burnerMode = true
	m.sessionBurner = false
	m.rootKey = nil
	m.vaultIdentity = nil
	m.myIdentity = privKey
	m.contacts = map[string]vault.Contact{}
	m.list = buildMainMenuList(true, m.cardInnerWidth(mainMenuCardWidth))
	diag.Info("entered burner mode from passphrase screen (RAM-only Ed25519 identity)")

	if m.isServer || m.peerAddress != "" {
		m.state = StateLoading
		m.recalcLayout()
		m.syncVerboseViewport()
		return m, tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
	}
	m.state = StateMainMenu
	m.recalcLayout()
	return m, nil
}

func (m uiModel) launchSessionWithOptions() (tea.Model, tea.Cmd) {
	wasVerbose := diag.IsEnabled()
	diag.SetEnabled(m.optVerbose)
	m.showVerboseDrawer = m.optVerbose
	if m.optVerbose && !wasVerbose {
		diag.Info("verbose mode enabled via session options (RAM-only; Ctrl+L hides/shows, Tab scrolls)")
	}
	m.autoAccept = m.optAutoAccept

	if !m.burnerMode {
		if m.optBurner {
			_, privKey, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				m.state = StateFatalError
				m.fatalError = "Failed to generate burner session keypair: " + err.Error()
				return m, nil
			}
			if m.sessionBurner {
				crypto.WipeBytes(m.myIdentity)
			}
			m.myIdentity = privKey
			m.sessionBurner = true
			diag.Info("throwaway burner identity enabled for this session (RAM-only)")
		} else {
			m.restoreVaultIdentity()
		}
	}

	if m.roomMode && m.isServer {
		rawPass := strings.TrimSpace(m.roomPassInput.Value())
		m.roomPassInput.SetValue("")
		m.roomPassInput.Blur()
		crypto.WipeBytes(m.roomPassBuf)
		if rawPass != "" {
			m.roomPassBuf = []byte(rawPass)
		} else {
			m.roomPassBuf = nil
		}
	}

	m.state = StateLoading
	m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
	m.recalcLayout()
	m.syncVerboseViewport()
	return m, tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
}

func (m uiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Global keybinds & window resize
	switch msg := msg.(type) {
	case diag.UpdateMsg:
		m.syncVerboseViewport()
		return m, nil

	// Cleanly discard late async startup callbacks if the user already cancelled back to Main Menu.
	case torStartedMsg:
		if m.state != StateLoading {
			if msg.tor != nil {
				go msg.tor.Close()
			}
			return m, nil
		}
	case onionCreatedMsg:
		if m.state != StateLoading {
			if msg.onion != nil {
				go msg.onion.Close()
			}
			return m, nil
		}
	case incomingConnectionMsg:
		if m.state != StateLoading {
			if msg.sess != nil {
				_ = msg.sess.Close()
			} else if msg.conn != nil {
				_ = msg.conn.Close()
			}
			return m, nil
		}
	case connectedMsg:
		if m.state != StateLoading {
			if msg.sess != nil {
				_ = msg.sess.Close()
			} else if msg.conn != nil {
				_ = msg.conn.Close()
			}
			return m, nil
		}
	case roomDialedMsg:
		if m.state != StateLoading {
			if msg.sess != nil {
				_ = msg.sess.Close()
			} else if msg.conn != nil {
				_ = msg.conn.Close()
			}
			return m, nil
		}
	case roomJoinedMsg:
		if m.state != StateLoading {
			if msg.client != nil {
				msg.client.Close()
			}
			return m, nil
		}

	case splashPulseTickMsg:
		if m.state == StateSplash {
			m.splashPulseOn = !m.splashPulseOn
			return m, splashPulseCmd()
		}
		return m, nil

	case autoLockTickMsg:
		if m.autoLockAfter <= 0 || !m.supportsAutoLock() || m.privacyCurtain {
			return m, nil
		}
		if nowFunc().Sub(m.lastActivityAt) >= m.autoLockAfter {
			diag.Info("auto-lock engaged Privacy Curtain after %s idle", m.autoLockAfter)
			return m, m.engagePrivacyCurtain()
		}
		return m, autoLockTickCmd()

	case tea.KeyMsg:
		if !m.privacyCurtain {
			m.lastActivityAt = nowFunc()
		}
		if msg.Type == tea.KeyF12 {
			executePanic(&m)
			return m, tea.Quit
		}
		if msg.Type == tea.KeyCtrlC {
			m.cleanupRoomSession(false)
			if m.sess != nil {
				m.sess.StopCoverTraffic()
			}
			crypto.WipeBytes(m.rootKey)
			crypto.WipeBytes(m.myIdentity)
			crypto.WipeBytes(m.vaultIdentity)
			crypto.WipeBytes(m.tempPassBuf)
			crypto.WipeBytes(m.changePassCurBuf)
			crypto.WipeBytes(m.changePassNewBuf)
			diag.Default.Wipe()
			if m.t != nil {
				m.t.Close()
			}
			return m, tea.Quit
		}
		if msg.Type == tea.KeyF10 && m.supportsPrivacyCurtain() {
			if !m.privacyCurtain {
				return m, m.engagePrivacyCurtain()
			}
			// When vault-locked, pressing F10 again must NOT bypass passphrase verification.
			if m.curtainRequiresPassphrase() {
				return m, nil
			}
			// Global --burner-mode (no vault.key): instant F10 resume.
			m.privacyCurtain = false
			m.lastActivityAt = nowFunc()
			var cmds []tea.Cmd
			if m.autoLockAfter > 0 {
				cmds = append(cmds, autoLockTickCmd())
			}
			if m.state == StateChat && m.chatFocus == FocusInput && !m.showSASModal {
				m.textarea.Focus()
				cmds = append(cmds, textarea.Blink)
			} else if m.state == StateRoomKnock {
				m.roomPassInput.Focus()
				cmds = append(cmds, textinput.Blink)
			}
			return m, tea.Batch(cmds...)
		}
		if m.privacyCurtain {
			if !m.curtainRequiresPassphrase() {
				// Swallow all non-panic/non-resume keys while burner Privacy Curtain is up.
				return m, nil
			}
			if msg.Type == tea.KeyEnter {
				val := m.curtainPassInput.Value()
				m.curtainPassInput.SetValue("")
				if val == "" {
					m.curtainErr = "Enter your master passphrase to unlock."
					return m, nil
				}
				passBuf := []byte(val)
				rk, err := vault.Unlock(passBuf) // wipes passBuf internally
				matched := err == nil && subtle.ConstantTimeCompare(rk, m.rootKey) == 1
				crypto.WipeBytes(rk)
				if !matched {
					const maxCurtainAttempts = 3
					m.curtainFailedAttempts++
					remaining := maxCurtainAttempts - m.curtainFailedAttempts
					if remaining <= 0 {
						executePanic(&m)
						return m, tea.Quit
					}
					if remaining == 1 {
						m.curtainErr = "Incorrect passphrase — FINAL attempt before /panic wipe!"
					} else {
						m.curtainErr = fmt.Sprintf("Incorrect passphrase — %d attempts remaining before /panic wipe.", remaining)
					}
					return m, nil
				}
				m.privacyCurtain = false
				m.curtainErr = ""
				m.curtainFailedAttempts = 0
				m.lastActivityAt = nowFunc()
				m.curtainPassInput.Blur()
				var cmds []tea.Cmd
				if m.autoLockAfter > 0 {
					cmds = append(cmds, autoLockTickCmd())
				}
				if m.state == StateChat && m.chatFocus == FocusInput && !m.showSASModal {
					m.textarea.Focus()
					cmds = append(cmds, textarea.Blink)
				} else if m.state == StateRoomKnock {
					m.roomPassInput.Focus()
					cmds = append(cmds, textinput.Blink)
				}
				return m, tea.Batch(cmds...)
			}
			var cmd tea.Cmd
			m.curtainPassInput, cmd = m.curtainPassInput.Update(msg)
			return m, cmd
		}
		if msg.Type == tea.KeyCtrlL {
			cmd := m.toggleVerboseDrawerVisibility()
			return m, cmd
		}
	case tea.WindowSizeMsg:
		m.windowWidth = msg.Width
		m.windowHeight = msg.Height
		m.recalcLayout()
		m.refreshChatViewport()
		m.syncVerboseViewport()
		if m.state == StateLicense {
			m.syncLicenseViewport()
		}
		if m.state == StateSupport {
			m.syncSupportViewport()
		}
	}

	// State-machine updates
	switch m.state {

	case StateSplash:
		switch msg.(type) {
		case tea.KeyMsg:
			dest := m.nextState
			if dest == StateSplash {
				dest = StateMainMenu
			}
			m.state = dest
			m.recalcLayout()
			if m.state == StateLoading {
				m.syncVerboseViewport()
				return m, tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
			}
			if m.state == StateCreatePassphrase || m.state == StateEnterPassphrase || m.state == StateChangePassphrase {
				m.passphraseInput.Focus()
				return m, textinput.Blink
			}
			return m, nil
		}
		return m, nil

	case StateCreatePassphrase:
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.Type == tea.KeyCtrlB {
			return m.activateBurnerFromPassphrase()
		}
		var cmd tea.Cmd
		m.passphraseInput, cmd = m.passphraseInput.Update(msg)
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEnter {
				val := m.passphraseInput.Value()
				m.passphraseInput.SetValue("")
				if val == "" {
					return m, nil
				}
				passBytes := []byte(val)
				if !m.confirmMode {
					crypto.WipeBytes(m.tempPassBuf)
					m.tempPassBuf = passBytes
					m.confirmMode = true
					m.passphraseInput.Placeholder = "Confirm Password"
					m.passphraseErr = ""
					return m, nil
				}
				matched := bytes.Equal(passBytes, m.tempPassBuf)
				crypto.WipeBytes(passBytes)
				if !matched {
					crypto.WipeBytes(m.tempPassBuf)
					m.tempPassBuf = nil
					m.passphraseErr = "Passwords do not match. Try again."
					m.confirmMode = false
					m.passphraseInput.Placeholder = "Password"
					return m, nil
				}
				rootKey, err := vault.Create(m.tempPassBuf) // wipes m.tempPassBuf
				m.tempPassBuf = nil
				if err != nil {
					m.state = StateFatalError
					m.fatalError = "Failed to initialize encrypted vault: " + err.Error()
					return m, nil
				}
				priv, _, err := vault.LoadOrCreateEncryptedIdentity(rootKey)
				if err != nil {
					crypto.WipeBytes(rootKey)
					m.state = StateFatalError
					m.fatalError = "Failed to create encrypted identity: " + err.Error()
					return m, nil
				}
				contacts, err := vault.LoadContacts(rootKey)
				if err != nil {
					crypto.WipeBytes(rootKey)
					crypto.WipeBytes(priv)
					m.state = StateFatalError
					m.fatalError = "Failed to initialize encrypted contacts: " + err.Error()
					return m, nil
				}
				m.rootKey = rootKey
				m.vaultIdentity = priv
				m.myIdentity = priv
				m.contacts = contacts
				m.confirmMode = false
				m.passphraseErr = ""
				diag.Info("vault.key created and identity/contacts encrypted via HKDF-SHA256")
				if m.isServer || m.peerAddress != "" {
					m.state = StateLoading
					m.recalcLayout()
					m.syncVerboseViewport()
					return m, tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
				}
				m.state = StateMainMenu
				return m, nil
			}
		}
		return m, cmd

	case StateEnterPassphrase:
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.Type == tea.KeyCtrlB {
			return m.activateBurnerFromPassphrase()
		}
		var cmd tea.Cmd
		m.passphraseInput, cmd = m.passphraseInput.Update(msg)
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEnter {
				val := m.passphraseInput.Value()
				m.passphraseInput.SetValue("")
				if val == "" {
					return m, nil
				}
				rootKey, err := vault.Unlock([]byte(val)) // wipes copy
				if err != nil {
					m.passphraseErr = "Incorrect passphrase. Please try again."
					return m, nil
				}
				priv, rotated, err := vault.LoadOrCreateEncryptedIdentity(rootKey)
				if err != nil {
					crypto.WipeBytes(rootKey)
					m.state = StateFatalError
					m.fatalError = "Failed to unlock identity.key: " + err.Error()
					return m, nil
				}
				contacts, err := vault.LoadContacts(rootKey)
				if err != nil {
					crypto.WipeBytes(rootKey)
					crypto.WipeBytes(priv)
					m.state = StateFatalError
					m.fatalError = "Failed to decrypt contacts.json: " + err.Error()
					return m, nil
				}
				m.rootKey = rootKey
				m.vaultIdentity = priv
				m.myIdentity = priv
				m.contacts = contacts
				m.passphraseErr = ""
				diag.Info("vault.key unlocked (%d contacts loaded)", len(contacts))
				if rotated {
					diag.Info("identity.key rotated — generated new Ed25519 .onion keypair")
					m.menuStatusMsg = cmdStyle.Render("✓ identity.key was missing — generated a new .onion identity (contacts preserved).")
				}
				if m.isServer || m.peerAddress != "" {
					m.state = StateLoading
					m.recalcLayout()
					m.syncVerboseViewport()
					return m, tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
				}
				m.state = StateMainMenu
				return m, nil
			}
		}
		return m, cmd

	case StateChangePassphrase:
		var cmd tea.Cmd
		m.passphraseInput, cmd = m.passphraseInput.Update(msg)
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEsc {
				crypto.WipeBytes(m.changePassCurBuf)
				crypto.WipeBytes(m.changePassNewBuf)
				m.changePassCurBuf = nil
				m.changePassNewBuf = nil
				m.changePassStep = 0
				m.passphraseErr = ""
				m.passphraseInput.SetValue("")
				m.passphraseInput.Placeholder = "Password"
				if m.changePassFromMenu {
					m.state = StateMainMenu
					return m, nil
				}
				crypto.WipeBytes(m.rootKey)
				return m, tea.Quit
			}
			if msg.Type == tea.KeyEnter {
				val := m.passphraseInput.Value()
				m.passphraseInput.SetValue("")
				if val == "" {
					return m, nil
				}
				passBuf := []byte(val)
				switch m.changePassStep {
				case 0:
					checkBuf := append([]byte(nil), passBuf...)
					rk, err := vault.Unlock(checkBuf) // wipes checkBuf
					if err != nil {
						crypto.WipeBytes(passBuf)
						m.passphraseErr = "Current passphrase is incorrect."
						return m, nil
					}
					crypto.WipeBytes(rk)
					crypto.WipeBytes(m.changePassCurBuf)
					m.changePassCurBuf = passBuf
					m.changePassStep = 1
					m.passphraseErr = ""
					m.passphraseInput.Placeholder = "New Passphrase"
					return m, nil
				case 1:
					crypto.WipeBytes(m.changePassNewBuf)
					m.changePassNewBuf = passBuf
					m.changePassStep = 2
					m.passphraseErr = ""
					m.passphraseInput.Placeholder = "Confirm New Passphrase"
					return m, nil
				case 2:
					matched := bytes.Equal(passBuf, m.changePassNewBuf)
					crypto.WipeBytes(passBuf)
					if !matched {
						crypto.WipeBytes(m.changePassNewBuf)
						m.changePassNewBuf = nil
						m.changePassStep = 1
						m.passphraseErr = "New passphrases do not match. Try again."
						m.passphraseInput.Placeholder = "New Passphrase"
						return m, nil
					}
					rk, err := vault.Rewrap(m.changePassCurBuf, m.changePassNewBuf) // wipes both
					m.changePassCurBuf = nil
					m.changePassNewBuf = nil
					m.changePassStep = 0
					m.passphraseInput.Placeholder = "Password"
					if err != nil {
						m.passphraseErr = "Failed to update passphrase: " + err.Error()
						return m, nil
					}
					m.passphraseErr = ""
					if m.changePassFromMenu {
						crypto.WipeBytes(m.rootKey)
						m.rootKey = rk
						m.menuStatusMsg = cmdStyle.Render("✓ Master passphrase updated (vault.key re-wrapped; identity & contacts untouched).")
						m.state = StateMainMenu
						return m, nil
					}
					crypto.WipeBytes(rk)
					fmt.Println("Master passphrase updated successfully (vault.key re-wrapped).")
					return m, tea.Quit
				}
			}
		}
		return m, cmd

	case StateMainMenu:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEnter {
				i, ok := m.list.SelectedItem().(menuItem)
				if ok && i == "Host a Chat (Listen)" {
					m.menuStatusMsg = ""
					m.openSessionOptions(true, false)
					return m, nil
				} else if ok && i == "Host a Room (Lobby)" {
					m.menuStatusMsg = ""
					m.openSessionOptions(true, true)
					return m, nil
				} else if ok && i == "Join a Chat (Connect)" {
					m.menuStatusMsg = ""
					m.isServer = false
					m.roomMode = false
					m.roomIsHost = false
					m.state = StateInputAddress
					m.joinSavingContact = false
					m.joinStatusMsg = ""
					m.textinput.SetValue("")
					m.joinFocusList = len(m.contacts) > 0
					if m.joinFocusList {
						m.textinput.Blur()
					} else {
						m.textinput.Focus()
					}
					m.rebuildContactsList()
					m.recalcLayout()
					if !m.joinFocusList {
						return m, textinput.Blink
					}
					return m, nil
				} else if ok && i == "Change Master Passphrase" && !m.burnerMode {
					m.menuStatusMsg = ""
					m.changePassFromMenu = true
					m.changePassStep = 0
					m.passphraseErr = ""
					m.passphraseInput.SetValue("")
					m.passphraseInput.Placeholder = "Current Passphrase"
					m.passphraseInput.Focus()
					m.state = StateChangePassphrase
					return m, textinput.Blink
				} else if ok && i == "License" {
					m.menuStatusMsg = ""
					m.state = StateLicense
					m.recalcLayout()
					m.syncLicenseViewport()
					m.licenseViewport.GotoTop()
					return m, nil
				} else if ok && i == "Feedback" {
					m.menuStatusMsg = ""
					m.resetFeedbackWizard()
					m.state = StateFeedback
					m.recalcLayout()
					return m, nil
				} else if ok && i == "Support Veil" {
					m.menuStatusMsg = ""
					m.supportStatusMsg = ""
					m.state = StateSupport
					m.recalcLayout()
					m.syncSupportViewport()
					m.supportViewport.GotoTop()
					return m, nil
				}
			}
		}
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd

	// ── ADDRESS / CONTACTS INPUT ────────────────────────────────────────────────
	case StateInputAddress:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			// ── Nickname sub-prompt (Ctrl+S flow) ─────────────────────────
			if m.joinSavingContact {
				switch msg.Type {
				case tea.KeyEsc:
					m.joinSavingContact = false
					m.joinNickInput.SetValue("")
					m.joinStatusMsg = ""
					m.textinput.Focus()
					return m, textinput.Blink
				case tea.KeyEnter:
					nick := strings.TrimSpace(m.joinNickInput.Value())
					addr := strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
					if nick == "" {
						m.joinStatusMsg = "Nickname cannot be empty."
					} else if addr == "" {
						m.joinStatusMsg = "Address cannot be empty."
					} else if err := vault.AddContact(m.rootKey, nick, addr, "", false); err != nil {
						m.joinStatusMsg = "Error: " + err.Error()
					} else {
						m.contacts[strings.ToLower(nick)] = vault.Contact{Name: nick, Address: addr, Verified: false}
						m.rebuildContactsList()
						m.joinSavingContact = false
						m.joinNickInput.SetValue("")
						m.textinput.SetValue("")
						m.joinFocusList = true
						m.textinput.Blur()
						suffix := ""
						if m.burnerMode {
							suffix = " (RAM only — burner mode)"
						}
						m.joinStatusMsg = cmdStyle.Render("✓ Saved contact: \"" + nick + "\" → " + shortOnion(addr) + suffix)
					}
					return m, nil
				default:
					var cmd tea.Cmd
					m.joinNickInput, cmd = m.joinNickInput.Update(msg)
					return m, cmd
				}
			}

			switch msg.Type {
			case tea.KeyEsc:
				m.state = StateMainMenu
				m.joinStatusMsg = ""
				return m, nil

			case tea.KeyTab:
				if len(m.contacts) > 0 {
					m.joinFocusList = !m.joinFocusList
					m.joinStatusMsg = ""
					if m.joinFocusList {
						m.textinput.Blur()
						return m, nil
					}
					m.textinput.Focus()
					return m, textinput.Blink
				}

			case tea.KeyEnter:
				var targetAddress string
				if m.joinFocusList {
					if item, ok := m.contactsList.SelectedItem().(contactItem); ok {
						targetAddress = item.address
					}
				} else {
					targetAddress = strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
				}
				if targetAddress != "" {
					m.peerAddress = targetAddress
					m.openSessionOptions(false, false)
					return m, nil
				}

			default:
				// Ctrl+D — delete selected contact (list must be focused)
				if msg.String() == "ctrl+d" && m.joinFocusList {
					if item, ok := m.contactsList.SelectedItem().(contactItem); ok {
						if err := vault.RemoveContact(m.rootKey, item.name); err != nil {
							m.joinStatusMsg = "Error: " + err.Error()
						} else {
							delete(m.contacts, strings.ToLower(item.name))
							m.rebuildContactsList()
							m.joinStatusMsg = cmdStyle.Render("✓ Deleted contact \"" + item.name + "\"")
							if len(m.contacts) == 0 {
								m.joinFocusList = false
								m.textinput.Focus()
								return m, textinput.Blink
							}
						}
					}
					return m, nil
				}
				// Ctrl+S — save address as contact (input must be focused)
				if msg.String() == "ctrl+s" && !m.joinFocusList {
					addr := strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
					if addr == "" {
						m.joinStatusMsg = "Paste an address first."
					} else {
						m.joinSavingContact = true
						m.joinNickInput.SetValue("")
						m.joinNickInput.Focus()
						m.joinStatusMsg = ""
					}
					return m, textinput.Blink
				}
			}
		}
		if m.joinFocusList {
			var cmd tea.Cmd
			m.contactsList, cmd = m.contactsList.Update(msg)
			return m, cmd
		}
		var cmd tea.Cmd
		m.textinput, cmd = m.textinput.Update(msg)
		return m, cmd

	// ── SESSION OPTIONS MODAL (Host 1:1 / Host Room / Join Pre-Launch Flags) ────
	case StateSessionOptions:
		if m.roomMode && m.isServer {
			if keyMsg, ok := msg.(tea.KeyMsg); ok {
				switch keyMsg.Type {
				case tea.KeyEsc:
					m.roomPassInput.SetValue("")
					m.roomPassInput.Blur()
					m.roomMode = false
					m.roomIsHost = false
					m.state = StateMainMenu
					return m, nil
				case tea.KeyTab, tea.KeyDown:
					return m, m.setRoomOptionFocus(m.roomOptFocus + 1)
				case tea.KeyShiftTab, tea.KeyUp:
					return m, m.setRoomOptionFocus(m.roomOptFocus - 1)
				case tea.KeyEnter:
					return m.launchSessionWithOptions()
				}
				switch m.roomOptFocus {
				case 0:
					switch keyMsg.Type {
					case tea.KeyLeft:
						m.optCursor = (m.optCursor + 2) % 3
						return m, nil
					case tea.KeyRight:
						m.optCursor = (m.optCursor + 1) % 3
						return m, nil
					case tea.KeySpace:
						m.toggleCurrentSessionOption()
						return m, nil
					default:
						switch keyMsg.String() {
						case "h", "H":
							m.optCursor = (m.optCursor + 2) % 3
							return m, nil
						case "l", "L":
							m.optCursor = (m.optCursor + 1) % 3
							return m, nil
						case " ", "x", "X":
							m.toggleCurrentSessionOption()
							return m, nil
						}
					}
					return m, nil
				case 1:
					switch keyMsg.Type {
					case tea.KeyLeft:
						if m.roomMaxPeers > room.MinPeers {
							m.roomMaxPeers--
						}
						return m, nil
					case tea.KeyRight:
						if m.roomMaxPeers < room.MaxPeersLimit {
							m.roomMaxPeers++
						}
						return m, nil
					default:
						switch keyMsg.String() {
						case "-", "h", "H":
							if m.roomMaxPeers > room.MinPeers {
								m.roomMaxPeers--
							}
							return m, nil
						case "+", "=", "l", "L":
							if m.roomMaxPeers < room.MaxPeersLimit {
								m.roomMaxPeers++
							}
							return m, nil
						}
					}
					return m, nil
				case 2:
					var cmd tea.Cmd
					m.roomPassInput, cmd = m.roomPassInput.Update(msg)
					return m, cmd
				}
			}
			if m.roomOptFocus == 2 {
				var cmd tea.Cmd
				m.roomPassInput, cmd = m.roomPassInput.Update(msg)
				return m, cmd
			}
			return m, nil
		}

		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			switch keyMsg.Type {
			case tea.KeyLeft, tea.KeyShiftTab:
				m.optCursor = (m.optCursor + 2) % 3
				return m, nil
			case tea.KeyRight, tea.KeyTab:
				m.optCursor = (m.optCursor + 1) % 3
				return m, nil
			case tea.KeySpace:
				m.toggleCurrentSessionOption()
				return m, nil
			case tea.KeyEsc:
				if m.isServer {
					m.state = StateMainMenu
					return m, nil
				}
				m.state = StateInputAddress
				m.rebuildContactsList()
				m.recalcLayout()
				if !m.joinFocusList {
					m.textinput.Focus()
					return m, textinput.Blink
				}
				return m, nil
			case tea.KeyEnter:
				return m.launchSessionWithOptions()
			default:
				switch keyMsg.String() {
				case "h", "H":
					m.optCursor = (m.optCursor + 2) % 3
					return m, nil
				case "l", "L":
					m.optCursor = (m.optCursor + 1) % 3
					return m, nil
				case " ", "x", "X":
					m.toggleCurrentSessionOption()
					return m, nil
				}
			}
		}
		return m, nil

	// ── LOADING ─────────────────────────────────────────────────────────────────
	case StateLoading:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)

		switch msg := msg.(type) {
		case tea.KeyMsg:
			if m.showVerboseDrawer && m.handleVerboseScroll(msg) {
				return m, cmd
			}
			if msg.Type == tea.KeyEsc {
				m.leaveSessionToMainMenu(InfoStyle.Render("Cancelled session and returned to Main Menu."))
				return m, nil
			}
			if m.isServer && m.onion != nil && strings.ToLower(msg.String()) == "c" {
				if err := copyClipboardFunc(m.onion.ID + ".onion"); err != nil {
					m.copyStatusMsg = ErrorStyle.Render("Clipboard copy failed: " + err.Error())
				} else {
					m.copyStatusMsg = cmdStyle.Render("✓ Copied .onion safely (excluded from Win+V & Cloud Clipboard)")
					diag.Info("copied own .onion address safely to clipboard (Win+V & Cloud Clipboard excluded)")
				}
				return m, cmd
			}

		case torStartedMsg:
			m.t = msg.tor
			if m.isServer {
				m.loadingMsg = "Creating Onion Service..."
				return m, tea.Batch(cmd, createOnionCmd(m.t, m.myIdentity))
			}
			m.loadingMsg = "Connecting to " + m.peerAddress + ".onion..."
			return m, tea.Batch(cmd, dialPeerCmd(m.t, m.peerAddress, m.myIdentity))

		case onionCreatedMsg:
			m.onion = msg.onion
			m.copyStatusMsg = ""
			if m.roomMode && m.roomIsHost {
				return m, m.startHostedRoom()
			}
			m.gate = newOnionGate(msg.onion)
			m.loadingMsg = "Listening at " + msg.onion.ID + ".onion\nWaiting for connections..."
			cmds := []tea.Cmd{cmd, acceptFromGateCmd(m.gate, m.myIdentity)}
			if diag.IsEnabled() && m.t != nil {
				cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
			}
			return m, tea.Batch(cmds...)

		case roomDialedMsg:
			return m, m.handleRoomDialed(msg)

		case roomJoinedMsg:
			return m, m.handleRoomJoined(msg)

		case incomingConnectionMsg:
			m.triggerBell()
			m.conn = msg.conn
			m.sess = msg.sess
			m.peerAddress = msg.peerAddress
			m.sasCode = msg.sasCode
			m.hexFingerprint = msg.hexFingerprint
			m.peerPubB64 = msg.peerPubB64
			m.keyMismatchDetected = false
			m.peerVerified = false
			m.copyStatusMsg = ""

			// Check if incoming peer matches a contact
			if c := vault.LookupContact(m.contacts, m.peerAddress); c != nil {
				m.peerNick = c.Name
				if c.PubKey != "" && c.PubKey != m.peerPubB64 {
					m.keyMismatchDetected = true
					m.state = StateKeyMismatchWarning
					m.recalcLayout()
					diag.Warn("SECURITY WARNING: peer Ed25519 key does not match pinned contact %q", c.Name)
					return m, nil
				}
				if c.Verified && (c.PubKey == "" || c.PubKey == m.peerPubB64) {
					m.peerVerified = true
				}
			}

			if m.autoAccept && m.peerNick != "" {
				if err := protocol.SendSessionDecision(m.sess, true, ""); err != nil {
					m.conn.Close()
					m.conn = nil
					m.sess = nil
					m.state = StateFatalError
					m.fatalError = "Failed to send acceptance signal: " + err.Error()
					return m, nil
				}
				m.enterChatReset()
				m.appendBannerLine(fmt.Sprintf("Auto-accepted connection from %s (%s.onion)", m.peerNick, m.peerAddress))
				if m.peerVerified {
					m.appendBannerLine(cmdStyle.Render("✓ Peer identity: VERIFIED"))
				} else {
					m.appendBannerLine(fmt.Sprintf("NATO SAS Code: %s | Fingerprint: %s", m.sasCode, m.hexFingerprint))
				}
				m.refreshChatViewport()
				if m.sess != nil {
					m.sess.StartCoverTraffic(3*time.Second, 12*time.Second)
				}
				m.chatSub = startReader(m.sess)
				cmds := []tea.Cmd{cmd, waitForChatMsg(m.chatSub), checkCaptureSoftwareCmd(), textarea.Blink}
				if m.autoLockAfter > 0 {
					cmds = append(cmds, autoLockTickCmd())
				}
				if diag.IsEnabled() && m.t != nil {
					cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
				}
				return m, tea.Batch(cmds...)
			}
			m.state = StatePrompt
			m.lastActivityAt = nowFunc()
			m.recalcLayout()
			if m.autoLockAfter > 0 {
				return m, autoLockTickCmd()
			}
			return m, nil

		case connectedMsg:
			m.conn = msg.conn
			m.sess = msg.sess
			m.peerAddress = msg.peerAddress
			m.sasCode = msg.sasCode
			m.hexFingerprint = msg.hexFingerprint
			m.peerPubB64 = msg.peerPubB64
			m.keyMismatchDetected = false
			m.peerVerified = false
			m.copyStatusMsg = ""

			// Check if connected peer is in contacts
			if c := vault.LookupContact(m.contacts, m.peerAddress); c != nil {
				m.peerNick = c.Name
				if c.PubKey != "" && c.PubKey != m.peerPubB64 {
					m.keyMismatchDetected = true
					m.state = StateKeyMismatchWarning
					m.recalcLayout()
					diag.Warn("SECURITY WARNING: peer Ed25519 key does not match pinned contact %q", c.Name)
					return m, nil
				}
				if c.Verified && (c.PubKey == "" || c.PubKey == m.peerPubB64) {
					m.peerVerified = true
				}
			}

			m.enterChatReset()
			m.appendBannerLine("Connected to " + m.peerAddress + ".onion")
			if m.peerVerified {
				m.appendBannerLine(cmdStyle.Render("✓ Session established. Peer identity: VERIFIED"))
			} else {
				m.appendBannerLine(fmt.Sprintf("NATO SAS Code: %s | Fingerprint: %s", m.sasCode, m.hexFingerprint))
			}
			m.refreshChatViewport()
			if m.sess != nil {
				m.sess.StartCoverTraffic(3*time.Second, 12*time.Second)
			}
			m.chatSub = startReader(m.sess)
			cmds := []tea.Cmd{cmd, waitForChatMsg(m.chatSub), checkCaptureSoftwareCmd(), textarea.Blink}
			if m.autoLockAfter > 0 {
				cmds = append(cmds, autoLockTickCmd())
			}
			if diag.IsEnabled() && m.t != nil {
				cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
			}
			return m, tea.Batch(cmds...)

		case fatalErrorMsg:
			m.state = StateFatalError
			m.fatalError = fmt.Sprintf("%s\n%v", msg.context, msg.err)
			return m, nil
		}
		return m, cmd

	// ── ACCEPT / REJECT PROMPT ──────────────────────────────────────────────────
	case StatePrompt:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if m.showVerboseDrawer && m.handleVerboseScroll(msg) {
				return m, nil
			}
			val := strings.ToLower(msg.String())
			if val == "y" {
				if err := protocol.SendSessionDecision(m.sess, true, ""); err != nil {
					m.conn.Close()
					m.conn = nil
					m.sess = nil
					m.state = StateFatalError
					m.fatalError = "Failed to send acceptance signal: " + err.Error()
					return m, nil
				}
				m.messages = []string{}
				m.msgMeta = nil
				m.enterChatReset()
				m.appendBannerLine("E2EE session established with " + m.peerDisplayName() + ". Type /add <name> to save this contact.")
				if m.peerVerified {
					m.appendBannerLine(cmdStyle.Render("✓ Peer identity: VERIFIED"))
				} else {
					m.appendBannerLine(fmt.Sprintf("NATO SAS Code: %s | Fingerprint: %s", m.sasCode, m.hexFingerprint))
				}
				m.refreshChatViewport()
				diag.Info("incoming connection accepted → session active")
				if m.sess != nil {
					m.sess.StartCoverTraffic(3*time.Second, 12*time.Second)
				}
				m.chatSub = startReader(m.sess)
				cmds := []tea.Cmd{waitForChatMsg(m.chatSub), checkCaptureSoftwareCmd(), textarea.Blink}
				if m.autoLockAfter > 0 {
					cmds = append(cmds, autoLockTickCmd())
				}
				if diag.IsEnabled() && m.t != nil {
					cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
				}
				return m, tea.Batch(cmds...)
			} else if val == "n" || msg.Type == tea.KeyEsc {
				if m.sess != nil {
					_ = protocol.SendSessionDecision(m.sess, false, "connection rejected by peer")
					m.sess.StopCoverTraffic()
					m.sess = nil
				}
				m.conn.Close()
				m.conn = nil
				m.gate.release()
				m.state = StateLoading
				m.recalcLayout()
				diag.Info("incoming connection rejected")
				m.loadingMsg = "Connection rejected.\nListening at " + m.onion.ID + ".onion\nWaiting for connections..."
				return m, tea.Batch(m.spinner.Tick, acceptFromGateCmd(m.gate, m.myIdentity))
			}
		}
		return m, nil

	// ── CHAT ────────────────────────────────────────────────────────────────────
	case StateChat:
		return m.updateChat(msg)

	// ── KEY MISMATCH WARNING ──────────────────────────────────────────────────
	case StateKeyMismatchWarning:
		if msg, ok := msg.(tea.KeyMsg); ok {
			if m.showVerboseDrawer && m.handleVerboseScroll(msg) {
				return m, nil
			}
			switch msg.String() {
			case "n", "N", "esc":
				if m.sess != nil && m.isServer {
					_ = protocol.SendSessionDecision(m.sess, false, "key mismatch rejected by peer")
				}
				diag.Warn("aborted session after key mismatch warning")
				m.leaveSessionToMainMenu(ErrorStyle.Render("⚠ Session aborted after key mismatch warning."))
				return m, nil
			case "y", "Y", "enter":
				if m.roomMode && !m.roomIsHost {
					m.peerVerified = false
					diag.Warn("guest proceeded UNVERIFIED into room after host key mismatch warning")
					return m, m.proceedRoomGuestJoin()
				}
				if m.isServer && m.sess != nil {
					if err := protocol.SendSessionDecision(m.sess, true, ""); err != nil {
						m.conn.Close()
						m.conn = nil
						m.sess = nil
						m.state = StateFatalError
						m.fatalError = "Failed to send acceptance signal: " + err.Error()
						return m, nil
					}
				}
				m.peerVerified = false
				m.enterChatReset()
				diag.Warn("user proceeded UNVERIFIED after key mismatch warning")
				m.appendBannerLine(ErrorStyle.Render("⚠ CONTINUED UNVERIFIED AFTER KEY MISMATCH WARNING!"))
				m.appendBannerLine(fmt.Sprintf("NATO SAS Code: %s | Fingerprint: %s", m.sasCode, m.hexFingerprint))
				m.refreshChatViewport()
				if m.sess != nil {
					m.sess.StartCoverTraffic(3*time.Second, 12*time.Second)
				}
				m.chatSub = startReader(m.sess)
				cmds := []tea.Cmd{waitForChatMsg(m.chatSub), checkCaptureSoftwareCmd(), textarea.Blink}
				if m.autoLockAfter > 0 {
					cmds = append(cmds, autoLockTickCmd())
				}
				if diag.IsEnabled() && m.t != nil {
					cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
				}
				return m, tea.Batch(cmds...)
			}
		}
		return m, nil

	// ── LICENSE & WARRANTY VIEWER ───────────────────────────────────────────────
	case StateLicense:
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			switch keyMsg.Type {
			case tea.KeyEsc, tea.KeyEnter:
				m.state = StateMainMenu
				return m, nil
			case tea.KeyUp:
				m.licenseViewport.LineUp(1)
				return m, nil
			case tea.KeyDown:
				m.licenseViewport.LineDown(1)
				return m, nil
			case tea.KeyPgUp:
				m.licenseViewport.HalfViewUp()
				return m, nil
			case tea.KeyPgDown:
				m.licenseViewport.HalfViewDown()
				return m, nil
			case tea.KeyHome:
				m.licenseViewport.GotoTop()
				return m, nil
			case tea.KeyEnd:
				m.licenseViewport.GotoBottom()
				return m, nil
			default:
				switch keyMsg.String() {
				case "q", "Q":
					m.state = StateMainMenu
					return m, nil
				case "k":
					m.licenseViewport.LineUp(1)
					return m, nil
				case "j":
					m.licenseViewport.LineDown(1)
					return m, nil
				}
			}
		}
		return m, nil

	// ── SUPPORT VEIL VIEWER ─────────────────────────────────────────────────────
	case StateSupport:
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			switch keyMsg.Type {
			case tea.KeyEsc, tea.KeyEnter:
				m.supportStatusMsg = ""
				m.state = StateMainMenu
				return m, nil
			case tea.KeyUp:
				m.supportViewport.LineUp(1)
				return m, nil
			case tea.KeyDown:
				m.supportViewport.LineDown(1)
				return m, nil
			case tea.KeyPgUp:
				m.supportViewport.HalfViewUp()
				return m, nil
			case tea.KeyPgDown:
				m.supportViewport.HalfViewDown()
				return m, nil
			case tea.KeyHome:
				m.supportViewport.GotoTop()
				return m, nil
			case tea.KeyEnd:
				m.supportViewport.GotoBottom()
				return m, nil
			default:
				copyTarget := func(label, value string) {
					if err := copyClipboardFunc(value); err != nil {
						m.supportStatusMsg = ErrorStyle.Render("Clipboard copy failed: " + err.Error())
					} else {
						m.supportStatusMsg = cmdStyle.Render("✓ Copied " + label + " safely (Win+V & Cloud Clipboard excluded).")
					}
					m.syncSupportViewport()
					m.supportViewport.GotoTop()
				}
				switch keyMsg.String() {
				case "q", "Q":
					m.supportStatusMsg = ""
					m.state = StateMainMenu
					return m, nil
				case "k":
					m.supportViewport.LineUp(1)
					return m, nil
				case "j":
					m.supportViewport.LineDown(1)
					return m, nil
				case "1":
					copyTarget("GitHub Sponsors URL", GitHubSponsorsURL)
					return m, nil
				case "2":
					copyTarget("Monero (XMR) address", MoneroAddress)
					return m, nil
				case "3":
					copyTarget("Bitcoin (BTC) address", BitcoinAddress)
					return m, nil
				case "4":
					copyTarget("Bitcoin Lightning address", LightningAddress)
					return m, nil
				}
			}
		}
		return m, nil

	// ── GUIDED FEEDBACK WIZARD ──────────────────────────────────────────────────
	case StateFeedback:
		return m.updateFeedback(msg)

	// ── GUEST ROOM PASSCODE KNOCK ───────────────────────────────────────────────
	case StateRoomKnock:
		return m.updateRoomKnock(msg)

	// ── FATAL ERROR ─────────────────────────────────────────────────────────────
	case StateFatalError:
		if msg, ok := msg.(tea.KeyMsg); ok {
			if m.showVerboseDrawer && m.handleVerboseScroll(msg) {
				return m, nil
			}
			if msg.Type == tea.KeyEsc {
				m.leaveSessionToMainMenu("")
				return m, nil
			}
		}
	}

	return m, nil
}
