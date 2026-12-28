// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/protocol"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m uiModel) updateChat(msg tea.Msg) (tea.Model, tea.Cmd) {
	// ── Interactive SAS Modal Overlay Controls ────────────────────
	if m.showSASModal {
		if m.sasPromptSaveContact {
			m.sasNickInput, _ = m.sasNickInput.Update(msg)
			if msg, ok := msg.(tea.KeyMsg); ok {
				switch msg.Type {
				case tea.KeyEsc:
					m.showSASModal = false
					m.sasPromptSaveContact = false
					m.sasNickInput.SetValue("")
					m.sasTargetAddress = ""
					m.sasTargetPubB64 = ""
					m.sasTargetLabel = ""
					m.sasTargetIsIdentityFP = false
					m.appendSystem(cmdStyle.Render("✓ SAS Identity Verified! Session is secure against MitM attacks."))
					m.refreshChatViewport()
					return m, nil

				case tea.KeyEnter:
					nick := strings.TrimSpace(m.sasNickInput.Value())
					targetAddr := m.peerAddress
					targetPub := m.peerPubB64
					if m.sasTargetAddress != "" {
						targetAddr = m.sasTargetAddress
						targetPub = m.sasTargetPubB64
					}
					if nick != "" {
						if err := vault.AddContact(m.activeVaultKey(), nick, targetAddr, targetPub, true); err != nil {
							m.appendSystem("Error saving contact: " + err.Error())
						} else {
							m.contacts[strings.ToLower(nick)] = vault.Contact{Name: nick, Address: targetAddr, PubKey: targetPub, Verified: true}
							if targetAddr == m.peerAddress {
								m.peerNick = nick
								m.peerVerified = true
							}
							suffix := ""
							if m.isActiveBurner() {
								suffix = " (RAM only — burner mode)"
							}
							m.appendSystem(cmdStyle.Render("✓ Verified contact saved: \"" + nick + "\" → " + targetAddr + ".onion" + suffix))
						}
					}
					m.showSASModal = false
					m.sasPromptSaveContact = false
					m.sasNickInput.SetValue("")
					m.sasTargetAddress = ""
					m.sasTargetPubB64 = ""
					m.sasTargetLabel = ""
					m.sasTargetIsIdentityFP = false
					m.appendSystem(cmdStyle.Render("✓ SAS Identity Verified! Session is secure against MitM attacks."))
					m.refreshChatViewport()
					return m, nil
				}
			}
			return m, nil
		}

		if msg, ok := msg.(tea.KeyMsg); ok {
			switch msg.String() {
			case "esc", "q", "n", "N":
				m.showSASModal = false
				m.sasPromptSaveContact = false
				m.sasTargetAddress = ""
				m.sasTargetPubB64 = ""
				m.sasTargetLabel = ""
				m.sasTargetIsIdentityFP = false
				m.appendSystem(InfoStyle.Render("SAS verification modal dismissed."))
				m.refreshChatViewport()
				return m, nil
			case "enter", "y", "Y":
				targetAddr := m.peerAddress
				targetPub := m.peerPubB64
				targetNick := m.peerNick
				if m.sasTargetAddress != "" {
					targetAddr = m.sasTargetAddress
					targetPub = m.sasTargetPubB64
					targetNick = m.contactNickForOnion(targetAddr)
				}
				if targetNick != "" {
					_ = vault.AddContact(m.activeVaultKey(), targetNick, targetAddr, targetPub, true)
					m.contacts[strings.ToLower(targetNick)] = vault.Contact{Name: targetNick, Address: targetAddr, PubKey: targetPub, Verified: true}
					if targetAddr == m.peerAddress {
						m.peerVerified = true
					}
				}
				if targetNick == "" {
					m.sasPromptSaveContact = true
					m.sasNickInput.SetValue("")
					m.sasNickInput.Focus()
					return m, textinput.Blink
				}
				m.showSASModal = false
				m.sasTargetAddress = ""
				m.sasTargetPubB64 = ""
				m.sasTargetLabel = ""
				m.sasTargetIsIdentityFP = false
				diag.Info("SAS identity verified for %s.onion (key pinned=%v)", targetAddr, targetNick != "")
				m.appendSystem(cmdStyle.Render("✓ SAS Identity Verified! Session is secure against MitM attacks."))
				m.refreshChatViewport()
				return m, nil
			}
		}
		return m, nil
	}

	// ── 3-Box Focus Cycle (Tab / Shift+Tab / Esc) ──────────────────
	// Focus order: Input -> Chat -> Diagnostics (when visible) -> Input.
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.Type {
		case tea.KeyTab:
			cmd := m.cycleChatFocus(true)
			return m, cmd
		case tea.KeyShiftTab:
			cmd := m.cycleChatFocus(false)
			return m, cmd
		}
		if m.chatFocus != FocusInput {
			if keyMsg.Type == tea.KeyEsc {
				cmd := m.setChatFocus(FocusInput)
				return m, cmd
			}
			if m.chatFocus == FocusChat {
				m.handleChatScroll(keyMsg)
			} else if m.chatFocus == FocusDiagnostics {
				m.handleVerboseScroll(keyMsg)
			}
			return m, nil
		}
		// Right arrow at end-of-line completes inline slash-command suggestions without conflicting with Tab.
		if keyMsg.Type == tea.KeyRight {
			val := m.textarea.Value()
			if strings.HasPrefix(val, "/") && !strings.Contains(val, " ") && m.textarea.LineInfo().CharOffset >= len([]rune(val)) {
				if completed, ok := completeSlashCommand(val, m.roomMode, m.roomIsHost); ok {
					m.textarea.SetValue(completed)
					m.textarea.CursorEnd()
					return m, nil
				}
			}
		}
	}

	var tiCmd tea.Cmd
	m.textarea, tiCmd = m.textarea.Update(msg)

	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.Type == tea.KeyEnter {
			content := strings.TrimSpace(m.textarea.Value())
			m.textarea.Reset()
			if content == "" {
				return m, tiCmd
			}
			if handled, cmd := m.handleSlashCommand(content, tiCmd); handled {
				return m, cmd
			}
			// Regular message — route through Room Hub/Client or 1:1 SessionConn.
			if m.roomMode {
				var sendErr error
				if m.roomIsHost {
					if m.roomHub == nil {
						sendErr = fmt.Errorf("room hub is closed")
					} else {
						_, sendErr = m.roomHub.SendHostMessage(content)
					}
				} else {
					if m.roomClient == nil {
						sendErr = fmt.Errorf("room session is closed")
					} else {
						_, sendErr = m.roomClient.SendMessage(content)
					}
				}
				if sendErr != nil {
					m.appendSystem("Failed to send room message: " + sendErr.Error())
				} else {
					m.appendChatMessage("YOU", content, true, false, "")
				}
			} else if err := m.sess.SendFrame(protocol.MsgTypeChat, []byte(content)); err != nil {
				m.appendSystem("Failed to send message: " + err.Error())
			} else {
				m.appendChatMessage("YOU", content, true, false, "")
			}
			m.refreshChatViewport()
		}

	case roomHubEventMsg:
		if !msg.ok || m.roomHub == nil {
			return m, tiCmd
		}
		m.handleHubEvent(msg.ev)
		return m, tea.Batch(tiCmd, waitForHubEvent(m.roomHub))

	case roomClientEventMsg:
		if !msg.ok {
			return m, tiCmd
		}
		m.handleClientEvent(msg.ev)
		if m.roomClient != nil {
			return m, tea.Batch(tiCmd, waitForClientEvent(m.roomClient))
		}
		return m, tiCmd

	case captureCheckMsg:
		if len(msg.detected) > 0 {
			var b strings.Builder
			b.WriteString(PromptStyle.Render("⚠  Screen-capture / remote software detected:"))
			for _, app := range msg.detected {
				b.WriteString("\n" + PromptStyle.Render("  • ") + verboseInfoStyle.Render(app))
			}
			b.WriteString("\n\n" + InfoStyle.Render("It is suggested to close these apps before continuing."))
			m.appendSystem(b.String())
			diag.Warn("screen-capture / remote software detected: %s", strings.Join(msg.detected, ", "))
			m.refreshChatViewport()
		}
		return m, tiCmd

	case circuitSnapshotMsg:
		if len(msg.lines) == 0 {
			m.appendSystem(InfoStyle.Render("No Tor circuit details available."))
		} else {
			var b strings.Builder
			b.WriteString(verboseInfoStyle.Render("Tor Circuit Snapshot:"))
			for _, l := range msg.lines {
				b.WriteString("\n  " + verboseCircuitStyle.Render(l))
			}
			m.appendSystemBlock(b.String())
		}
		m.refreshChatViewport()
		return m, tiCmd

	case fileProgressMsg:
		if m.activeTransfer != nil && m.activeTransfer.IsSending {
			if msg.err != nil {
				m.appendSystem("File upload error: " + msg.err.Error())
				m.activeTransfer = nil
			} else {
				m.activeTransfer.Transferred = msg.transferred
				pLine := renderProgressBar(m.activeTransfer.FileName, msg.transferred, msg.total, m.activeTransfer.StartTime, true, m.chatContentWidth())
				if m.activeTransfer.ProgressMsgIdx >= 0 && m.activeTransfer.ProgressMsgIdx < len(m.messages) {
					m.setMessageEntry(m.activeTransfer.ProgressMsgIdx, pLine, chatBoxMeta{kind: chatBoxPlain})
				}
				if msg.done {
					diag.Info("file upload complete: %q (%s, fixed 32 KiB AEAD chunks)", m.activeTransfer.FileName, formatSize(msg.total))
					doneLine := cmdStyle.Render(fmt.Sprintf("✓ File transfer complete: \"%s\" sent successfully.", m.activeTransfer.FileName))
					m.setMessageEntry(m.activeTransfer.ProgressMsgIdx, doneLine, systemMetaFor(doneLine, chatBoxSystem))
					m.activeTransfer = nil
				} else {
					m.refreshChatViewport()
					return m, tea.Batch(tiCmd, waitForProgressMsg(m.progressSub))
				}
			}
		}
		m.refreshChatViewport()
		return m, tiCmd

	case chatMsg:
		if msg.fileOffer != nil {
			m.triggerBell()
			if m.autoAccept && m.peerNick != "" {
				if safeName, err := protocol.SanitizeDownloadName(msg.fileOffer.Name); err != nil {
					m.sess.SendFrame(protocol.MsgTypeFileResponse, []byte{0x00})
					m.appendSystem(ErrorStyle.Render("Blocked unsafe auto-accept file offer filename: " + err.Error()))
				} else {
					home, _ := os.UserHomeDir()
					destDir := filepath.Join(home, "Downloads")
					os.MkdirAll(destDir, 0755)
					destPath := filepath.Join(destDir, safeName)

					f, err := os.Create(destPath)
					if err == nil {
						m.activeTransfer = &TransferState{
							FileName:    safeName,
							TotalSize:   msg.fileOffer.Size,
							Transferred: 0,
							StartTime:   time.Now(),
							IsSending:   false,
							OutputFile:  f,
						}
						m.sess.SendFrame(protocol.MsgTypeFileResponse, []byte{0x01})
						m.appendSystem(cmdStyle.Render(fmt.Sprintf("Auto-accepted file \"%s\". Receiving...", safeName)))
						progressLine := renderProgressBar(safeName, 0, msg.fileOffer.Size, time.Now(), false, m.chatContentWidth())
						m.appendMessageEntry(progressLine, chatBoxMeta{kind: chatBoxPlain})
						m.activeTransfer.ProgressMsgIdx = len(m.messages) - 1
					} else {
						m.appendSystem("Error creating file: " + err.Error())
					}
				}
			} else {
				m.pendingOffer = msg.fileOffer
				m.appendSystem(PromptStyle.Render(fmt.Sprintf("Incoming file offer: \"%s\" (%s). Type /accept or /reject.", msg.fileOffer.Name, formatSize(msg.fileOffer.Size))))
			}
		} else if msg.fileResponse != nil {
			if *msg.fileResponse {
				if m.sendingFilePath != "" {
					info, err := os.Stat(m.sendingFilePath)
					if err == nil {
						m.activeTransfer = &TransferState{
							FileName:    filepath.Base(m.sendingFilePath),
							TotalSize:   info.Size(),
							Transferred: 0,
							StartTime:   time.Now(),
							IsSending:   true,
						}
						m.appendSystem(cmdStyle.Render(fmt.Sprintf("Peer accepted \"%s\". Starting upload...", m.activeTransfer.FileName)))
						pLine := renderProgressBar(m.activeTransfer.FileName, 0, info.Size(), time.Now(), true, m.chatContentWidth())
						m.appendMessageEntry(pLine, chatBoxMeta{kind: chatBoxPlain})
						m.activeTransfer.ProgressMsgIdx = len(m.messages) - 1
						m.progressSub = make(chan fileProgressMsg, 100)
						sendCmd := sendFileChunksCmd(m.sess, m.sendingFilePath, m.progressSub)
						m.refreshChatViewport()
						return m, tea.Batch(tiCmd, sendCmd, waitForChatMsg(m.chatSub))
					}
				}
			} else {
				m.appendSystem(InfoStyle.Render("Peer rejected file offer."))
				m.sendingFilePath = ""
			}
		} else if msg.fileChunk != nil {
			if m.activeTransfer != nil && !m.activeTransfer.IsSending && m.activeTransfer.OutputFile != nil {
				n, err := m.activeTransfer.OutputFile.Write(msg.fileChunk)
				if err != nil {
					m.appendSystem("File write error: " + err.Error())
					m.activeTransfer.OutputFile.Close()
					m.activeTransfer = nil
				} else {
					m.activeTransfer.Transferred += int64(n)
					pLine := renderProgressBar(m.activeTransfer.FileName, m.activeTransfer.Transferred, m.activeTransfer.TotalSize, m.activeTransfer.StartTime, false, m.chatContentWidth())
					if m.activeTransfer.ProgressMsgIdx >= 0 && m.activeTransfer.ProgressMsgIdx < len(m.messages) {
						m.setMessageEntry(m.activeTransfer.ProgressMsgIdx, pLine, chatBoxMeta{kind: chatBoxPlain})
					}
					if m.activeTransfer.Transferred >= m.activeTransfer.TotalSize {
						destPath := m.activeTransfer.OutputFile.Name()
						m.activeTransfer.OutputFile.Close()
						diag.Info("file download complete: %q (%s, fixed 32 KiB AEAD chunks)", m.activeTransfer.FileName, formatSize(m.activeTransfer.TotalSize))
						doneLine := cmdStyle.Render(fmt.Sprintf("✓ File received: \"%s\" saved to %s", m.activeTransfer.FileName, destPath))
						m.setMessageEntry(m.activeTransfer.ProgressMsgIdx, doneLine, systemMetaFor(doneLine, chatBoxSystem))
						m.activeTransfer = nil
					}
				}
			}
		} else if msg.system {
			m.appendSystem(msg.content)
		} else {
			m.triggerBell()
			m.appendChatMessage(m.peerDisplayName(), msg.content, false, m.keyMismatchDetected, "")
		}
		m.refreshChatViewport()
		if !msg.dropped {
			return m, tea.Batch(tiCmd, waitForChatMsg(m.chatSub))
		}
		return m, tiCmd
	}
	return m, tiCmd
}

// clearChatMessages scrubs local chat messages from RAM, resets scroll auto-tail,
// and re-anchors any in-flight file transfer progress bar at index 0.
func (m *uiModel) clearChatMessages() {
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
	if m.activeTransfer != nil {
		pLine := renderProgressBar(
			m.activeTransfer.FileName,
			m.activeTransfer.Transferred,
			m.activeTransfer.TotalSize,
			m.activeTransfer.StartTime,
			m.activeTransfer.IsSending,
			m.chatContentWidth(),
		)
		m.messages = []string{pLine}
		m.msgMeta = []chatBoxMeta{{kind: chatBoxPlain}}
		m.activeTransfer.ProgressMsgIdx = 0
	}
	m.chatAutoTail = true
	m.refreshChatViewport()
	m.viewport.GotoTop()
}

// clearDiagnosticsView scrubs buffered -v diagnostic entries while keeping verbose mode
// and drawer visibility untouched.
func (m *uiModel) clearDiagnosticsView() {
	diag.Default.ClearLogs()
	m.verboseAutoTail = true
	m.syncVerboseViewport()
	m.verboseViewport.GotoTop()
}

func (m *uiModel) handleSlashCommand(content string, tiCmd tea.Cmd) (bool, tea.Cmd) {
	if handled, cmd := m.handleRoomSlashCommand(content, tiCmd); handled {
		return true, cmd
	}

	if content == "/exit" {
		status := cmdStyle.Render("✓ Disconnected from session and returned to Main Menu.")
		if m.roomMode {
			if m.roomIsHost {
				status = cmdStyle.Render("✓ Closed group room and returned to Main Menu.")
			} else {
				status = cmdStyle.Render("✓ Left group room and returned to Main Menu.")
			}
		}
		m.leaveSessionToMainMenu(status)
		return true, nil
	}

	if content == "/help" {
		helpText := "Available Chat Commands:\n" +
			"  /help              Show this help message\n" +
			"  /clear             Clear the chat box locally (no peer notification)\n" +
			"  /clear diag | all  Clear the -v diagnostics drawer, or both chat & diagnostics\n" +
			"  /license           Display GNU GPLv3 copyright, redistribution & NO WARRANTY notice\n" +
			"  /feedback          Display bug report, feature idea & private security disclosure channels\n" +
			"  /support           Display voluntary support & donation channels locally\n" +
			"  /sas [member]      Display NATO SAS / Ed25519 fingerprint verification modal\n" +
			"  /verify [member]   Alias for /sas\n" +
			"  /verbose on | off  Turn live diagnostics drawer on or off (Ctrl+L hides/shows; Tab scrolls)\n" +
			"  /circuit [all]     Print active Tor circuit hops (use 'all' for every built circuit)\n" +
			"  /copy              Copy your .onion (or room .onion) safely (Win+V & Cloud excluded)\n" +
			"  /copy peer         Copy peer's .onion safely (1:1 mode)\n" +
			"  /add <name>        Save peer to contacts (Room mode: /add <member|host> <nickname>)\n" +
			"  /remove <name>     Remove a contact by nickname\n" +
			"  /send <path>       Transfer a file to active peer (1:1 mode)\n" +
			"  /accept, /reject   Accept or reject an incoming file offer (1:1 mode)\n" +
			"  /autolock <5m|off> Auto-engage F10 Privacy Curtain when idle (default 5m, min 30s)\n" +
			"  /bell [on | off]   Toggle taskbar-only alert bell (zero OS notification leaks)\n" +
			"  /exit              Close chat/room and return to Main Menu\n" +
			"  [F10]              Lock/hide session behind Privacy Curtain (passphrase unlock; F10 toggle in burner mode)\n" +
			"  /panic             Silent emergency RAM + clipboard/Win+V wipe, kill Tor, clear scrollback & exit (F12)\n" +
			"  /nuke              Immediate vault self-destruct: wipe RAM/clipboard, shred ~/.veil/, play skull & close terminal"
		if m.roomMode {
			helpText += "\n\nRoom Commands:\n" +
				"  /who               List active room members, fingerprints, TOFU status & pending lobby\n" +
				"  /admit <peer|all>  Admit waiting lobby guest(s) (host only)\n" +
				"  /deny <peer>       Deny a waiting lobby guest (host only)\n" +
				"  /kick <peer>       Kick an active room member (host only)\n" +
				"  /lock, /unlock     Lock or unlock the room against new joiners (host only)"
		}
		m.appendSystemBlock(helpText)
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/clear" || strings.HasPrefix(content, "/clear ") {
		arg := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(content, "/clear")))
		switch arg {
		case "":
			m.clearChatMessages()
			return true, tiCmd
		case "diag":
			m.clearDiagnosticsView()
			m.appendSystem(InfoStyle.Render("Diagnostics drawer cleared."))
			m.refreshChatViewport()
			return true, tiCmd
		case "all":
			m.clearChatMessages()
			m.clearDiagnosticsView()
			return true, tiCmd
		default:
			m.appendSystem("Usage: /clear [diag | all]")
			m.refreshChatViewport()
			return true, tiCmd
		}
	}

	if content == "/license" {
		m.appendSystemBlock(LicenseChatNotice())
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/feedback" {
		m.appendSystemBlock(FeedbackChatNotice())
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/support" {
		m.appendSystemBlock(SupportChatNotice())
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/verbose" || strings.HasPrefix(content, "/verbose ") {
		arg := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(content, "/verbose")))
		switch arg {
		case "on":
			cmd := m.setVerboseModeUI(true)
			m.appendSystem(cmdStyle.Render("✓ Verbose diagnostics ON (Ctrl+L hides/shows drawer, Tab focuses drawer, /verbose off disables)."))
			m.refreshChatViewport()
			return true, tea.Batch(tiCmd, cmd)
		case "off":
			cmd := m.setVerboseModeUI(false)
			m.appendSystem(InfoStyle.Render("Verbose diagnostics OFF (/verbose on to re-enable)."))
			m.refreshChatViewport()
			return true, tea.Batch(tiCmd, cmd)
		default:
			m.appendSystem("Usage: /verbose on | off")
			m.refreshChatViewport()
			return true, tiCmd
		}
	}

	if content == "/circuit" || strings.HasPrefix(content, "/circuit ") {
		arg := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(content, "/circuit")))
		if arg != "" && arg != "all" {
			m.appendSystem("Usage: /circuit [all]")
			m.refreshChatViewport()
			return true, tiCmd
		}
		if m.t == nil || m.t.Control == nil {
			m.appendSystem(InfoStyle.Render("Tor control port is not active in this session."))
			m.refreshChatViewport()
			return true, tiCmd
		}
		showAll := arg == "all"
		if showAll {
			m.appendSystem(InfoStyle.Render("Querying Tor control port for all built circuits..."))
		} else {
			m.appendSystem(InfoStyle.Render("Querying Tor control port for active session circuits..."))
		}
		m.refreshChatViewport()
		return true, tea.Batch(tiCmd, fetchCircuitReportCmd(m.t, showAll))
	}

	if content == "/autolock" || strings.HasPrefix(content, "/autolock ") {
		arg := strings.TrimSpace(strings.TrimPrefix(content, "/autolock"))
		if arg == "" {
			if m.autoLockAfter > 0 {
				m.appendSystem(InfoStyle.Render(fmt.Sprintf("Idle auto-lock is ON (%s). Usage: /autolock <5m | off>", formatShortDuration(m.autoLockAfter))))
			} else {
				m.appendSystem(InfoStyle.Render("Idle auto-lock is OFF. Usage: /autolock <5m | off> (min 30s)"))
			}
			m.refreshChatViewport()
			return true, tiCmd
		}
		dur, err := ParseAutoLockDuration(arg)
		if err != nil {
			m.appendSystem(ErrorStyle.Render("Invalid /autolock duration: " + err.Error()))
			m.refreshChatViewport()
			return true, tiCmd
		}
		m.autoLockAfter = dur
		m.lastActivityAt = nowFunc()
		if dur == 0 {
			m.appendSystem(InfoStyle.Render("Idle auto-lock disabled."))
			m.refreshChatViewport()
			return true, tiCmd
		}
		m.appendSystem(cmdStyle.Render(fmt.Sprintf("✓ Idle auto-lock enabled: F10 Privacy Curtain engages after %s idle.", formatShortDuration(dur))))
		m.refreshChatViewport()
		return true, tea.Batch(tiCmd, autoLockTickCmd())
	}

	if content == "/bell" || strings.HasPrefix(content, "/bell ") {
		arg := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(content, "/bell")))
		switch arg {
		case "":
			state := "ON"
			if !m.bellEnabled {
				state = "OFF"
			}
			m.appendSystem(InfoStyle.Render("Taskbar terminal bell is " + state + ". Usage: /bell on | off"))
		case "on":
			m.bellEnabled = true
			m.appendSystem(cmdStyle.Render("✓ Taskbar terminal bell ON (zero OS notification previews)."))
		case "off":
			m.bellEnabled = false
			m.appendSystem(InfoStyle.Render("Taskbar terminal bell OFF."))
		default:
			m.appendSystem("Usage: /bell on | off")
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/copy" {
		addr := m.ownOnionAddress()
		if addr == "" {
			m.appendSystem(ErrorStyle.Render("No .onion address available to copy."))
		} else if err := copyClipboardFunc(addr); err != nil {
			m.appendSystem(ErrorStyle.Render("Clipboard copy failed: " + err.Error()))
		} else {
			m.appendSystem(cmdStyle.Render("✓ Copied your .onion address safely (Win+V & Cloud Clipboard excluded)."))
			diag.Info("copied own .onion address safely to clipboard (Win+V & Cloud Clipboard excluded)")
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/copy peer" {
		if m.peerAddress == "" {
			m.appendSystem(ErrorStyle.Render("No peer .onion address available to copy."))
		} else if err := copyClipboardFunc(m.peerAddress + ".onion"); err != nil {
			m.appendSystem(ErrorStyle.Render("Clipboard copy failed: " + err.Error()))
		} else {
			m.appendSystem(cmdStyle.Render("✓ Copied peer .onion address safely (Win+V & Cloud Clipboard excluded)."))
			diag.Info("copied peer .onion address safely to clipboard (Win+V & Cloud Clipboard excluded)")
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/panic" {
		executePanic(m)
		return true, tea.Quit
	}

	if content == "/nuke" {
		m.nukePreSteps = prepareNukeSync(m)
		m.nukePending = true
		return true, tea.Quit
	}

	if content == "/sas" || content == "/verify" {
		m.showSASModal = true
		return true, tiCmd
	}

	if strings.HasPrefix(content, "/add ") {
		nickname := strings.TrimSpace(strings.TrimPrefix(content, "/add "))
		if nickname == "" {
			m.appendSystem("Usage: /add <nickname>")
		} else if err := vault.AddContact(m.activeVaultKey(), nickname, m.peerAddress, m.peerPubB64, m.peerVerified); err != nil {
			m.appendSystem("Error saving contact: " + err.Error())
		} else {
			m.contacts[strings.ToLower(nickname)] = vault.Contact{Name: nickname, Address: m.peerAddress, PubKey: m.peerPubB64, Verified: m.peerVerified}
			m.peerNick = nickname
			suffix := ""
			if m.isActiveBurner() {
				suffix = " (RAM only — burner mode)"
			}
			m.appendSystem(cmdStyle.Render("✓ Contact saved: \"" + nickname + "\" → " + m.peerAddress + ".onion" + suffix))
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if strings.HasPrefix(content, "/remove ") {
		nickname := strings.TrimSpace(strings.TrimPrefix(content, "/remove "))
		if nickname == "" {
			m.appendSystem("Usage: /remove <nickname>")
		} else if err := vault.RemoveContact(m.activeVaultKey(), nickname); err != nil {
			m.appendSystem("Error: " + err.Error())
		} else {
			delete(m.contacts, strings.ToLower(nickname))
			if strings.EqualFold(m.peerNick, nickname) {
				m.peerNick = ""
			}
			m.appendSystem(cmdStyle.Render("✓ Contact removed: \"" + nickname + "\""))
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if strings.HasPrefix(content, "/send ") {
		filePath := strings.TrimSpace(strings.TrimPrefix(content, "/send "))
		filePath = strings.Trim(filePath, "\"'")
		if filePath == "" {
			m.appendSystem("Usage: /send <file_path>")
		} else if info, err := os.Stat(filePath); err != nil {
			m.appendSystem("Error: file not found or inaccessible: " + err.Error())
		} else if info.IsDir() {
			m.appendSystem("Error: specified path is a directory, not a file.")
		} else {
			m.sendingFilePath = filePath
			offer := protocol.FileOfferPayload{
				Name: filepath.Base(filePath),
				Size: info.Size(),
			}
			payload, _ := json.Marshal(offer)
			if err := m.sess.SendFrame(protocol.MsgTypeFileOffer, payload); err != nil {
				m.appendSystem("Failed to send file offer: " + err.Error())
			} else {
				m.appendSystem(cmdStyle.Render(fmt.Sprintf("Sent file offer: \"%s\" (%s). Waiting for peer...", offer.Name, formatSize(offer.Size))))
			}
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/accept" {
		if m.pendingOffer == nil {
			m.appendSystem("No pending file offer to accept.")
		} else if safeName, err := protocol.SanitizeDownloadName(m.pendingOffer.Name); err != nil {
			m.sess.SendFrame(protocol.MsgTypeFileResponse, []byte{0x00})
			m.appendSystem(ErrorStyle.Render("Blocked unsafe file offer filename: " + err.Error()))
			m.pendingOffer = nil
		} else {
			home, _ := os.UserHomeDir()
			destDir := filepath.Join(home, "Downloads")
			os.MkdirAll(destDir, 0755)
			destPath := filepath.Join(destDir, safeName)

			f, err := os.Create(destPath)
			if err != nil {
				m.appendSystem("Error creating destination file: " + err.Error())
			} else {
				m.activeTransfer = &TransferState{
					FileName:    safeName,
					TotalSize:   m.pendingOffer.Size,
					Transferred: 0,
					StartTime:   time.Now(),
					IsSending:   false,
					OutputFile:  f,
				}
				m.sess.SendFrame(protocol.MsgTypeFileResponse, []byte{0x01})
				m.appendSystem(cmdStyle.Render(fmt.Sprintf("Accepted file \"%s\". Receiving...", safeName)))
				progressLine := renderProgressBar(safeName, 0, m.pendingOffer.Size, time.Now(), false, m.chatContentWidth())
				m.appendMessageEntry(progressLine, chatBoxMeta{kind: chatBoxPlain})
				m.activeTransfer.ProgressMsgIdx = len(m.messages) - 1
				m.pendingOffer = nil
			}
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	if content == "/reject" {
		if m.pendingOffer == nil {
			m.appendSystem("No pending file offer to reject.")
		} else {
			m.sess.SendFrame(protocol.MsgTypeFileResponse, []byte{0x00})
			m.appendSystem(cmdStyle.Render(fmt.Sprintf("Rejected file offer for \"%s\".", m.pendingOffer.Name)))
			m.pendingOffer = nil
		}
		m.refreshChatViewport()
		return true, tiCmd
	}

	return false, nil
}
