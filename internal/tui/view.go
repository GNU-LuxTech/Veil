// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"crypto/ed25519"
	"fmt"
	"strings"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/charmbracelet/lipgloss"
	"github.com/cretz/bine/torutil"
	torutil_ed25519 "github.com/cretz/bine/torutil/ed25519"
)

// ownOnionAddress returns this node's v3 .onion address if an onion service or identity key is loaded.
func (m *uiModel) ownOnionAddress() string {
	if m.onion != nil && m.onion.ID != "" {
		return m.onion.ID + ".onion"
	}
	if len(m.myIdentity) == ed25519.PrivateKeySize {
		pub := m.myIdentity.Public().(ed25519.PublicKey)
		return torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(pub)) + ".onion"
	}
	return ""
}

// supportsVerboseDrawer reports whether the current screen displays the Split Diagnostics Drawer.
// Pre-session setup screens (Splash, Passphrase, Main Menu, Contacts) stay uncluttered.
func (m uiModel) supportsVerboseDrawer() bool {
	switch m.state {
	case StateLoading, StatePrompt, StateKeyMismatchWarning, StateChat, StateFatalError:
		return true
	default:
		return false
	}
}

// peerDisplayName returns the peer's nickname if known, otherwise "PEER".
func (m *uiModel) peerDisplayName() string {
	if m.peerNick != "" {
		return m.peerNick
	}
	return "PEER"
}

// appendSystem appends a styled system message to the chat log.
func (m *uiModel) appendSystem(msg string) {
	m.messages = append(m.messages, InfoStyle.Render(msg))
}

const splashLogoASCII = ` ██╗   ██╗███████╗██╗██╗     
 ██║   ██║██╔════╝██║██║     
 ██║   ██║█████╗  ██║██║     
 ╚██╗ ██╔╝██╔══╝  ██║██║     
  ╚████╔╝ ███████╗██║███████╗
   ╚═══╝  ╚══════╝╚═╝╚══════╝`

func (m uiModel) renderSplash() string {
	w, h := m.windowWidth, m.windowHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}

	centerParts := []string{
		splashLogoStyle.Render(splashLogoASCII),
		"",
		splashSubtitleStyle.Render("Ephemeral • Encrypted • Untraced"),
	}
	if m.burnerMode {
		centerParts = append(centerParts, "", splashBurnerBadgeStyle.Render("BURNER MODE · RAM-ONLY"))
	}

	promptStyle := splashPromptBrightStyle
	if !m.splashPulseOn {
		promptStyle = splashPromptDimStyle
	}
	centerParts = append(centerParts, "", "", promptStyle.Render("Press any key to start"))

	centerBlock := lipgloss.JoinVertical(lipgloss.Center, centerParts...)

	footerW := max(20, w-4)
	footerText := InfoStyle.Copy().
		Width(footerW).
		Align(lipgloss.Center).
		Render(LicenseFooterLine)
	footerBlock := lipgloss.PlaceHorizontal(w, lipgloss.Center, footerText)

	centerH := lipgloss.Height(centerBlock)
	footerH := lipgloss.Height(footerBlock)

	// Tight terminal fallback: keep everything vertically centered without clipping.
	if h < centerH+footerH+1 {
		combined := lipgloss.JoinVertical(lipgloss.Center, centerBlock, "", footerBlock)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, combined)
	}

	bottomPad := 0
	if h >= centerH+footerH+3 {
		bottomPad = 1
	}
	bodyH := h - footerH - bottomPad
	topArea := lipgloss.Place(w, bodyH, lipgloss.Center, lipgloss.Center, centerBlock)

	if bottomPad > 0 {
		return lipgloss.JoinVertical(lipgloss.Left, topArea, footerBlock, "")
	}
	return lipgloss.JoinVertical(lipgloss.Left, topArea, footerBlock)
}

func (m uiModel) View() string {
	switch m.state {

	case StateSplash:
		return m.renderSplash()

	case StateCreatePassphrase:
		prompt := "Create a master passphrase to secure your local identity:"
		if m.confirmMode {
			prompt = "Confirm master passphrase:"
		}
		errStr := ""
		if m.passphraseErr != "" {
			errStr = "\n  " + ErrorStyle.Render(m.passphraseErr) + "\n"
		}
		return fmt.Sprintf("\n  %s\n\n  %s\n%s", prompt, m.passphraseInput.View(), errStr)

	case StateEnterPassphrase:
		errStr := ""
		if m.passphraseErr != "" {
			errStr = "\n  " + ErrorStyle.Render(m.passphraseErr) + "\n"
		}
		return fmt.Sprintf("\n  Enter master passphrase to unlock your identity:\n\n  %s\n%s", m.passphraseInput.View(), errStr)

	case StateChangePassphrase:
		var prompt string
		switch m.changePassStep {
		case 0:
			prompt = "Change Master Passphrase (1/3) — Enter current passphrase:"
		case 1:
			prompt = "Change Master Passphrase (2/3) — Enter new passphrase:"
		default:
			prompt = "Change Master Passphrase (3/3) — Confirm new passphrase:"
		}
		errStr := ""
		if m.passphraseErr != "" {
			errStr = "\n  " + ErrorStyle.Render(m.passphraseErr) + "\n"
		}
		return fmt.Sprintf("\n  %s\n\n  %s\n%s\n  %s", prompt, m.passphraseInput.View(), errStr, InfoStyle.Render("[Enter] continue  •  [Esc] cancel"))

	case StateMainMenu:
		footer := "\n  " + InfoStyle.Render(LicenseFooterLine)
		if m.menuStatusMsg != "" {
			return m.list.View() + "\n  " + m.menuStatusMsg + footer
		}
		return m.list.View() + footer

	case StateLicense:
		return m.renderSessionBox(
			"License & Warranty (GPLv3)",
			"[↑↓/PgUp/PgDn] scroll  [Esc/q] menu",
			m.licenseViewport.View(),
			chatBoxStyle,
		)

	case StateSupport:
		return m.renderSessionBox(
			"Support Veil",
			"[1-4] copy  [↑↓/PgUp/PgDn] scroll  [Esc/q] menu",
			m.supportViewport.View(),
			chatBoxStyle,
		)

	case StateInputAddress:
		statusLine := ""
		if m.joinStatusMsg != "" {
			statusLine = "\n  " + m.joinStatusMsg
		}

		// Nickname sub-prompt overlay
		if m.joinSavingContact {
			addr := strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
			return fmt.Sprintf(
				"  Save contact\n  Address: %s.onion\n\n  Nickname: %s\n\n  [Enter] save  •  [Esc] cancel",
				addr, m.joinNickInput.View(),
			)
		}

		if len(m.contacts) > 0 {
			contactsBox := m.contactsList.View()
			inputBox := m.textinput.View()

			var cStyle, iStyle lipgloss.Style
			var footer string
			if m.joinFocusList {
				cStyle = focusedStyle
				iStyle = dimStyle
				footer = "[Tab] switch  •  [Enter] connect  •  [Ctrl+D] delete contact  •  [Esc] back"
			} else {
				cStyle = dimStyle
				iStyle = focusedStyle
				footer = "[Tab] switch  •  [Enter] connect  •  [Ctrl+S] save as contact  •  [Esc] back"
			}

			return fmt.Sprintf(
				"%s\n\n%s\n\n%s%s",
				cStyle.Render(contactsBox),
				iStyle.Render(inputBox),
				footer,
				statusLine,
			)
		}
		return fmt.Sprintf(
			"  Enter Target Onion Address\n\n  %s\n\n  [Enter] connect  •  [Ctrl+S] save as contact  •  [Esc] back%s",
			m.textinput.View(),
			statusLine,
		)

	case StateLoading:
		modeTitle := "Connecting"
		if m.isServer {
			modeTitle = "Hosting"
		}
		view := fmt.Sprintf("\n%s %s\n", m.spinner.View(), m.loadingMsg)
		if m.isServer && m.onion != nil {
			view += "\n" + InfoStyle.Render("[c] Copy .onion safely (excluded from Win+V & Cloud Clipboard)") + "\n"
			if m.copyStatusMsg != "" {
				view += m.copyStatusMsg + "\n"
			}
		}
		if diag.IsEnabled() && !m.showVerboseDrawer {
			view += "\n" + InfoStyle.Render("[Ctrl+L] Show diagnostics drawer") + "\n"
		}
		return m.renderSessionBox(modeTitle, "[F12] panic", view, chatBoxStyle)

	case StatePrompt:
		peerLabel := m.peerAddress + ".onion"
		if m.peerNick != "" {
			peerLabel = m.peerNick + " (" + m.peerAddress + ".onion)"
		}
		promptView := fmt.Sprintf(
			"\n%s\n\nAccept? [y/n]",
			PromptStyle.Render("INCOMING CONNECTION FROM: "+peerLabel),
		)
		return m.renderSessionBox("Incoming Connection", "[y/n] respond  [F12] panic", promptView, focusedBoxStyle)

	case StateChat:
		parts := []string{m.renderChatBox(), m.renderInputBox()}
		if m.showVerboseDrawer {
			parts = append(parts, m.renderVerboseDrawer())
		}
		chatView := lipgloss.JoinVertical(lipgloss.Left, parts...)

		if m.showSASModal {
			var modalContent string
			if m.sasPromptSaveContact {
				modalContent = fmt.Sprintf(
					"%s\n\n"+
						"  ✓ Address Verified Successfully!\n\n"+
						"  Address:  %s.onion\n"+
						"  Nickname: %s\n\n"+
						"  [Enter] Save to Contacts   •   [Esc] Skip",
					TitleStyle.Render(" SAVE VERIFIED CONTACT "),
					m.peerAddress,
					m.sasNickInput.View(),
				)
			} else {
				modalContent = fmt.Sprintf(
					"%s\n\n"+
						"  NATO Code:   %s\n"+
						"  Fingerprint: %s\n\n"+
						"%s\n\n"+
						"  [Enter / Y] Confirm Verified   •   [Esc / N] Dismiss",
					TitleStyle.Render(" PEER IDENTITY VERIFICATION (SAS) "),
					PromptStyle.Render(m.sasCode),
					cmdStyle.Render(m.hexFingerprint),
					InfoStyle.Render("Compare these words out-of-band (voice call / in person).\nIf they match on both devices, your session is secure."),
				)
			}

			modalBox := focusedStyle.Copy().
				Width(58).
				Padding(1, 2).
				Render(modalContent)

			return lipgloss.Place(
				m.windowWidth,
				m.windowHeight,
				lipgloss.Center,
				lipgloss.Center,
				modalBox,
				lipgloss.WithWhitespaceChars(" "),
				lipgloss.WithWhitespaceForeground(lipgloss.Color("236")),
			)
		}

		return chatView

	case StateKeyMismatchWarning:
		name := m.peerNick
		if name == "" {
			name = m.peerAddress + ".onion"
		}
		warningText := fmt.Sprintf(
			"\nConnecting to %s (%s.onion)...\n"+
				"Performing key handshake...\n\n"+
				"%s\n"+
				"This could mean %s reinstalled Veil or lost their key —\n"+
				"or someone else is impersonating their onion address.\n\n"+
				"New NATO Code:  %s\n"+
				"Fingerprint:    %s\n\n"+
				"Proceed anyway? [y/N] (Session will be UNVERIFIED)",
			name, m.peerAddress,
			ErrorStyle.Render("⚠⚠⚠ WARNING: Peer identity does NOT match previously pinned key!"),
			name,
			PromptStyle.Render(m.sasCode),
			cmdStyle.Render(m.hexFingerprint),
		)
		return m.renderSessionBox("SECURITY WARNING", "[y/N] confirm  [F12] panic", warningText, alertBoxStyle)

	case StateFatalError:
		errView := fmt.Sprintf(
			"\n%s\n\n%s\n\n%s",
			ErrorStyle.Render("FATAL ERROR"),
			m.fatalError,
			InfoStyle.Render("[Esc] Return to Main Menu"),
		)
		return m.renderSessionBox("Error", "[Esc] menu", errView, alertBoxStyle)
	}
	return ""
}
