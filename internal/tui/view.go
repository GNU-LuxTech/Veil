// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"crypto/ed25519"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	"github.com/charmbracelet/lipgloss"
	"github.com/cretz/bine/torutil"
	torutil_ed25519 "github.com/cretz/bine/torutil/ed25519"
)

// emojiSupportFunc is swappable in unit tests to verify both full-color emoji
// rendering and legacy-console Unicode fallback deterministically.
var emojiSupportFunc = detectColorEmoji

// detectColorEmoji reports whether the active terminal reliably renders
// single-codepoint full-color emojis. On Windows, modern terminals (Windows Terminal,
// VS Code, WezTerm, Alacritty, ConEmu, mintty/xterm) return true, while legacy
// conhost.exe falls back to crisp 1-cell tinted Unicode glyphs.
func detectColorEmoji() bool {
	if strings.EqualFold(os.Getenv("VEIL_NO_EMOJI"), "1") || strings.EqualFold(os.Getenv("VEIL_NO_EMOJI"), "true") {
		return false
	}
	term := strings.ToLower(strings.TrimSpace(os.Getenv("TERM")))
	if term == "dumb" || term == "linux" {
		return false
	}
	if runtime.GOOS == "windows" {
		if os.Getenv("WT_SESSION") != "" ||
			os.Getenv("TERM_PROGRAM") != "" ||
			os.Getenv("ConEmuPID") != "" ||
			os.Getenv("WEZTERM_EXECUTABLE") != "" ||
			os.Getenv("ALACRITTY_LOG") != "" ||
			os.Getenv("KITTY_WINDOW_ID") != "" ||
			os.Getenv("ANSICON") != "" ||
			strings.Contains(term, "xterm") ||
			strings.Contains(term, "tmux") ||
			strings.Contains(term, "screen") {
			return true
		}
		return false
	}
	return true
}

type menuIconSpec struct {
	emoji    string // Single-codepoint (no U+FE0F) 2-cell emoji for modern terminals
	fallback string // Universal 1-cell glyph safe even in legacy Windows conhost.exe
	color    string // ANSI/hex tint used for the monochrome fallback glyph
}

var mainMenuIcons = map[menuItem]menuIconSpec{
	menuItem("Host a Chat (Listen)"):     {emoji: "💬", fallback: "●", color: "#9D7BFF"},
	menuItem("Host a Room (Lobby)"):      {emoji: "👥", fallback: "◆", color: "51"},
	menuItem("Join a Chat (Connect)"):    {emoji: "🔗", fallback: "→", color: "86"},
	menuItem("Change Master Passphrase"): {emoji: "🔑", fallback: "■", color: "220"},
	menuItem("License"):                  {emoji: "📜", fallback: "§", color: "75"},
	menuItem("Feedback"):                 {emoji: "💡", fallback: "▲", color: "214"},
	menuItem("Support Veil"):             {emoji: "💜", fallback: "♥", color: "205"},
}

func renderMenuItemIcon(item menuItem, useEmoji bool) string {
	spec, ok := mainMenuIcons[item]
	if !ok {
		if useEmoji {
			return "  "
		}
		return " "
	}
	if useEmoji {
		return spec.emoji
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(spec.color)).Render(spec.fallback)
}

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

// appendSystem appends a single-line system notice rendered inside a compact semantic-colored
// rounded box so system events integrate cleanly with boxed chat messages and transfer cards.
func (m *uiModel) appendSystem(msg string) {
	m.appendMessageEntry(msg, systemMetaFor(msg, chatBoxSystem))
}

// appendBannerLine appends an opening session status line (connection notice, NATO SAS,
// room address/commands) rendered centered directly beneath the Chat Box welcome divider.
func (m *uiModel) appendBannerLine(msg string) {
	if strings.Contains(msg, "\x1b[") {
		m.chatBannerLines = append(m.chatBannerLines, msg)
		return
	}
	m.chatBannerLines = append(m.chatBannerLines, InfoStyle.Render(msg))
}

// appendSystemBlock appends a multi-line command/info output block (/help, /license,
// /support, /feedback, /who, /circuit) rendered as a titled rounded box with clean
// 1-line breathing room above and below (never double-blanking consecutive blocks).
func (m *uiModel) appendSystemBlock(msg string) {
	msg = strings.TrimRight(msg, "\n")
	if msg == "" {
		return
	}
	if len(m.messages) > 0 && m.messages[len(m.messages)-1] != "" {
		m.appendMessageEntry("", chatBoxMeta{kind: chatBoxPlain})
	}
	m.appendMessageEntry(msg, chatBoxMeta{
		kind:        chatBoxSystemBlock,
		titleColor:  "252",
		borderColor: "#4A3A7A",
	})
	m.appendMessageEntry("", chatBoxMeta{kind: chatBoxPlain})
}

const splashLogoASCII = ` ██╗   ██╗███████╗██╗██╗     
 ██║   ██║██╔════╝██║██║     
 ██║   ██║█████╗  ██║██║     
 ╚██╗ ██╔╝██╔══╝  ██║██║     
  ╚████╔╝ ███████╗██║███████╗
   ╚═══╝  ╚══════╝╚═╝╚══════╝`

func (m uiModel) renderSplash() string {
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
	return m.placeCenteredWithFooter(centerBlock)
}

func (m uiModel) renderPassphraseCard(title, stepBadge, prompt, footerHint string) string {
	innerW := m.cardInnerWidth(passphraseCardWidth)
	parts := []string{
		lipgloss.NewStyle().Width(innerW).Render(prompt),
		"",
		renderNestedInputBox(m.passphraseInput.View(), innerW, true),
	}
	if m.passphraseErr != "" {
		parts = append(parts, "", ErrorStyle.Copy().Width(innerW).Render(m.passphraseErr))
	}
	var badge string
	if stepBadge != "" {
		badge = InfoStyle.Render(stepBadge)
	}
	return m.renderCenteredCard(passphraseCardWidth, title, badge, strings.Join(parts, "\n"), footerHint)
}

func (m uiModel) renderMainMenuCard() string {
	innerW := m.cardInnerWidth(mainMenuCardWidth)
	useEmoji := emojiSupportFunc()
	selectedIdx := m.list.Index()

	selectedBar := lipgloss.NewStyle().Foreground(lipgloss.Color("#6124DF")).Bold(true).Render("│")
	selectedTitle := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFDF5")).Bold(true)
	normalTitle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	groupDivider := dividerStyle.Render(strings.Repeat("─", innerW))

	items := m.list.Items()
	rows := make([]string, 0, len(items)+1)
	for idx, raw := range items {
		mi, ok := raw.(menuItem)
		if !ok {
			continue
		}
		icon := renderMenuItemIcon(mi, useEmoji)
		var line string
		if idx == selectedIdx {
			line = selectedBar + " " + icon + "  " + selectedTitle.Render(string(mi))
		} else {
			line = "  " + icon + "  " + normalTitle.Render(string(mi))
		}
		rows = append(rows, lipgloss.NewStyle().MaxWidth(innerW).Render(line))
		// Subtle group divider separating Session actions (0..2) from Vault & Info (3..end).
		if mi == menuItem("Join a Chat (Connect)") && idx < len(items)-1 {
			rows = append(rows, groupDivider)
		}
	}

	body := strings.Join(rows, "\n")
	if m.menuStatusMsg != "" {
		body += "\n\n" + lipgloss.NewStyle().Width(innerW).Render(m.menuStatusMsg)
	}
	badge := ""
	if m.burnerMode {
		badge = splashBurnerBadgeStyle.Render("BURNER")
	}
	return m.renderCenteredCard(
		mainMenuCardWidth,
		"Main Menu",
		badge,
		body,
		"[↑↓] move  ·  [Enter] select  ·  [q] quit  ·  [F12] panic",
	)
}

func (m uiModel) renderJoinCard() string {
	if m.joinSavingContact {
		innerW := m.cardInnerWidth(passphraseCardWidth)
		addr := strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
		parts := []string{
			lipgloss.NewStyle().Width(innerW).Render(InfoStyle.Render("Address: ") + cmdStyle.Render(addr+".onion")),
			"",
			"Nickname:",
			renderNestedInputBox(m.joinNickInput.View(), innerW, true),
		}
		if m.joinStatusMsg != "" {
			parts = append(parts, "", ErrorStyle.Copy().Width(innerW).Render(m.joinStatusMsg))
		}
		badge := ""
		if m.burnerMode {
			badge = splashBurnerBadgeStyle.Render("RAM-ONLY")
		}
		return m.renderCenteredCard(
			passphraseCardWidth,
			"Save Contact",
			badge,
			strings.Join(parts, "\n"),
			"[Enter] save  ·  [Esc] cancel",
		)
	}

	innerW := m.cardInnerWidth(joinCardWidth)
	badge := ""
	if m.burnerMode {
		badge = splashBurnerBadgeStyle.Render("BURNER")
	}

	if len(m.contacts) > 0 {
		contactsLabel := InfoStyle.Render("Saved Contacts")
		inputLabel := InfoStyle.Render("Target .onion Address")
		contactsBorder := dimStyle
		footer := "[Tab] switch · [Enter] connect · [Ctrl+S] save · [Esc] back"
		if m.joinFocusList {
			contactsLabel = verboseInfoStyle.Render("Saved Contacts")
			contactsBorder = focusedBoxStyle
			footer = "[Tab] switch · [Enter] connect · [Ctrl+D] delete · [Esc] back"
		} else {
			inputLabel = verboseInfoStyle.Render("Target .onion Address")
		}

		contactsBox := contactsBorder.Copy().
			Width(max(16, innerW-2)).
			Padding(0, 1).
			Render(m.contactsList.View())

		parts := []string{
			contactsLabel,
			contactsBox,
			"",
			inputLabel,
			renderNestedInputBox(m.textinput.View(), innerW, !m.joinFocusList),
		}
		if m.joinStatusMsg != "" {
			parts = append(parts, "", lipgloss.NewStyle().Width(innerW).Render(m.joinStatusMsg))
		}
		return m.renderCenteredCard(joinCardWidth, "Join a Chat", badge, strings.Join(parts, "\n"), footer)
	}

	parts := []string{
		lipgloss.NewStyle().Width(innerW).Render("Enter target .onion address:"),
		"",
		renderNestedInputBox(m.textinput.View(), innerW, true),
	}
	if m.joinStatusMsg != "" {
		parts = append(parts, "", lipgloss.NewStyle().Width(innerW).Render(m.joinStatusMsg))
	}
	return m.renderCenteredCard(
		joinCardWidth,
		"Join a Chat",
		badge,
		strings.Join(parts, "\n"),
		"[Enter] connect  ·  [Ctrl+S] save as contact  ·  [Esc] back",
	)
}

func (m uiModel) renderSessionOptionsCard() string {
	innerW := m.cardInnerWidth(sessionOptionsCardWidth)

	type optSpec struct {
		label   string
		checked bool
		locked  bool
		hint    string
	}
	autoHint := "Auto-accept incoming connections & file offers from saved contacts."
	if m.roomMode && m.isServer {
		autoHint = "Auto-admit saved contacts (without key mismatches) into the room."
	} else if !m.isServer {
		autoHint = "Auto-accept incoming file offers from saved contacts."
	}
	burnerHint := "Use a throwaway RAM-only .onion identity for this session."
	if m.burnerMode {
		burnerHint = "Locked ON — launched in burner mode (no vault unlocked)."
	}

	opts := []optSpec{
		{
			label:   "Verbose (-v)",
			checked: m.optVerbose,
			hint:    "Open RAM-only split diagnostics drawer from Tor boot.",
		},
		{
			label:   "Auto-Accept",
			checked: m.optAutoAccept,
			hint:    autoHint,
		},
		{
			label:   "Burner",
			checked: m.optBurner || m.burnerMode,
			locked:  m.burnerMode,
			hint:    burnerHint,
		},
	}

	flagsFocused := !m.roomMode || !m.isServer || m.roomOptFocus == 0
	pills := make([]string, len(opts))
	for i, o := range opts {
		box := "[ ]"
		if o.checked {
			box = "[X]"
		}
		text := box + " " + o.label
		switch {
		case flagsFocused && i == m.optCursor:
			pills[i] = optSelectedStyle.Render(text)
		case o.locked:
			pills[i] = optLockedStyle.Render(text)
		case o.checked:
			pills[i] = optCheckedStyle.Render(text)
		default:
			pills[i] = optUncheckedStyle.Render(text)
		}
	}

	var optRow string
	if innerW >= 52 {
		row := lipgloss.JoinHorizontal(lipgloss.Center, pills[0], "  ", pills[1], "  ", pills[2])
		optRow = lipgloss.PlaceHorizontal(innerW, lipgloss.Center, row)
	} else {
		optRow = lipgloss.JoinVertical(lipgloss.Left, pills...)
	}

	cursor := m.optCursor
	if cursor < 0 || cursor >= len(opts) {
		cursor = 0
	}
	hintText := opts[cursor].hint
	if m.roomMode && m.isServer {
		switch m.roomOptFocus {
		case 1:
			hintText = "Adjust maximum participants (2–8, including you as host) with ←/→."
		case 2:
			hintText = "Optional knock passcode checked inside AEAD (leave blank for open lobby)."
		}
	}
	hintLine := InfoStyle.Copy().Width(innerW).Render("▸ " + hintText)

	title := "Host Session Options"
	intro := "Configure options before starting your onion service:"
	if m.roomMode && m.isServer {
		title = "Host Room Options"
		intro = "Configure your ephemeral Tor lobby (Star Hub · Ed25519 author-signed):"
	} else if !m.isServer {
		title = "Join Session Options"
		targetLabel := shortOnion(m.peerAddress)
		if c := vault.LookupContact(m.contacts, m.peerAddress); c != nil {
			targetLabel = c.Name + " (" + targetLabel + ")"
		}
		intro = InfoStyle.Render("Target: ") + cmdStyle.Render(targetLabel)
	}

	badge := ""
	if m.optBurner || m.burnerMode {
		badge = splashBurnerBadgeStyle.Render("BURNER")
	} else if m.roomMode && m.isServer {
		badge = InfoStyle.Render("ROOM LOBBY")
	}

	bodyParts := []string{
		lipgloss.NewStyle().Width(innerW).Render(intro),
		"",
		optRow,
		hintLine,
	}
	footerHint := "[←→] select · [Space] toggle · [Enter] start · [Esc] back"

	if m.roomMode && m.isServer {
		maxVal := fmt.Sprintf("◀  %d peers  ▶", m.roomMaxPeers)
		var maxPill string
		if m.roomOptFocus == 1 {
			maxPill = optSelectedStyle.Render(maxVal)
		} else {
			maxPill = optCheckedStyle.Render(maxVal)
		}
		maxLabel := InfoStyle.Render("Max Participants (2–8):")
		if m.roomOptFocus == 1 {
			maxLabel = verboseInfoStyle.Render("Max Participants (2–8):")
		}
		maxRow := renderBoxHeader(maxLabel, maxPill, innerW)

		passLabel := InfoStyle.Render("Room Passcode (optional, blank = open lobby):")
		if m.roomOptFocus == 2 {
			passLabel = verboseInfoStyle.Render("Room Passcode (optional, blank = open lobby):")
		}
		bodyParts = append(bodyParts,
			"",
			maxRow,
			passLabel,
			renderNestedInputBox(m.roomPassInput.View(), innerW, m.roomOptFocus == 2),
		)
		footerHint = "[Tab] section · [←→/Space] adjust · [Enter] host room · [Esc] back"
	}

	return m.renderCenteredCard(
		sessionOptionsCardWidth,
		title,
		badge,
		strings.Join(bodyParts, "\n"),
		footerHint,
	)
}

// supportsPrivacyCurtain reports whether F10 can hide the active session screen.
func (m uiModel) supportsPrivacyCurtain() bool {
	switch m.state {
	case StateLoading, StatePrompt, StateKeyMismatchWarning, StateRoomKnock, StateChat:
		return true
	default:
		return false
	}
}

// supportsAutoLock reports whether idle auto-lock should automatically engage the F10
// Privacy Curtain (deliberately excludes StateLoading so waiting for a Tor peer to dial
// never unexpectedly locks the host's wait screen).
func (m uiModel) supportsAutoLock() bool {
	switch m.state {
	case StatePrompt, StateKeyMismatchWarning, StateChat:
		return true
	default:
		return false
	}
}

// curtainRequiresPassphrase reports whether resuming from the F10 Privacy Curtain
// requires master passphrase verification against ~/.veil/vault.key (true for all
// vault-backed sessions, false in global --burner-mode where no vault.key exists).
func (m uiModel) curtainRequiresPassphrase() bool {
	return len(m.rootKey) > 0
}

func (m uiModel) renderPrivacyCurtainCard() string {
	innerW := m.cardInnerWidth(privacyCurtainCardWidth)
	if m.curtainRequiresPassphrase() {
		parts := []string{
			lipgloss.NewStyle().Width(innerW).Render(InfoStyle.Render("Tor remains connected; incoming messages stay buffered in RAM.")),
			"",
			lipgloss.NewStyle().Width(innerW).Render("Enter master passphrase to unlock session:"),
			"",
			renderNestedInputBox(m.curtainPassInput.View(), innerW, true),
		}
		if m.curtainErr != "" {
			parts = append(parts, "", ErrorStyle.Copy().Width(innerW).Render(m.curtainErr))
		}
		return m.renderCenteredCard(
			privacyCurtainCardWidth,
			"Privacy Curtain",
			PromptStyle.Render("LOCKED"),
			strings.Join(parts, "\n"),
			"[Enter] unlock  ·  [F12] panic  ·  [Ctrl+C] quit",
		)
	}

	lines := []string{
		lipgloss.NewStyle().Width(innerW).Align(lipgloss.Center).Render(verboseInfoStyle.Render("Session Hidden")),
		"",
		lipgloss.NewStyle().Width(innerW).Align(lipgloss.Center).Render(InfoStyle.Render("Tor remains connected in the background.")),
		lipgloss.NewStyle().Width(innerW).Align(lipgloss.Center).Render(InfoStyle.Render("Incoming messages stay buffered in RAM until you resume.")),
	}
	return m.renderCenteredCard(
		privacyCurtainCardWidth,
		"Privacy Curtain",
		splashBurnerBadgeStyle.Render("BURNER · HIDDEN"),
		strings.Join(lines, "\n"),
		"[F10] resume  ·  [F12] panic  ·  [Ctrl+C] quit",
	)
}

func (m uiModel) View() string {
	if m.privacyCurtain {
		return m.renderPrivacyCurtainCard()
	}
	switch m.state {

	case StateSplash:
		return m.renderSplash()

	case StateCreatePassphrase:
		step := "Step 1/2"
		prompt := "Create a master passphrase to secure your local identity:"
		if m.confirmMode {
			step = "Step 2/2"
			prompt = "Confirm master passphrase:"
		}
		return m.renderPassphraseCard("Create Vault", step, prompt, "[Enter] continue · [Ctrl+B] burner · [Ctrl+C] quit")

	case StateEnterPassphrase:
		return m.renderPassphraseCard(
			"Unlock Vault",
			"",
			"Enter master passphrase to unlock your identity:",
			"[Enter] unlock · [Ctrl+B] burner · [Ctrl+C] quit",
		)

	case StateChangePassphrase:
		var step, prompt string
		switch m.changePassStep {
		case 0:
			step = "Step 1/3"
			prompt = "Enter your current master passphrase:"
		case 1:
			step = "Step 2/3"
			prompt = "Enter a new master passphrase:"
		default:
			step = "Step 3/3"
			prompt = "Confirm your new master passphrase:"
		}
		return m.renderPassphraseCard("Change Passphrase", step, prompt, "[Enter] continue  ·  [Esc] cancel  ·  [F12] panic")

	case StateMainMenu:
		return m.renderMainMenuCard()

	case StateSessionOptions:
		return m.renderSessionOptionsCard()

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

	case StateFeedback:
		return m.renderFeedbackCard()

	case StateRoomKnock:
		return m.renderRoomKnockCard()

	case StateInputAddress:
		return m.renderJoinCard()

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
		f10Hint := "[F10] hide"
		if m.curtainRequiresPassphrase() {
			f10Hint = "[F10] lock"
		}
		return m.renderSessionBox(modeTitle, "[Esc] menu  "+f10Hint+"  [F12] panic", view, chatBoxStyle)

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
			targetAddr := m.peerAddress
			if m.sasTargetAddress != "" {
				targetAddr = m.sasTargetAddress
			}
			var modalContent string
			if m.sasPromptSaveContact {
				modalContent = fmt.Sprintf(
					"%s\n\n"+
						"  ✓ Address Verified Successfully!\n\n"+
						"  Address:  %s.onion\n"+
						"  Nickname: %s\n\n"+
						"  [Enter] Save to Contacts   •   [Esc] Skip",
					TitleStyle.Render(" SAVE VERIFIED CONTACT "),
					targetAddr,
					m.sasNickInput.View(),
				)
			} else {
				modalTitle := " PEER IDENTITY VERIFICATION (SAS) "
				targetLine := ""
				if m.sasTargetLabel != "" {
					targetLine = "  Peer:        " + m.sasTargetLabel + "\n"
				}
				if m.sasTargetIsIdentityFP {
					modalTitle = " PEER IDENTITY FINGERPRINT (VEIL-ID-FP-v1) "
				}
				modalContent = fmt.Sprintf(
					"%s\n\n"+
						"%s"+
						"  NATO Code:   %s\n"+
						"  Fingerprint: %s\n\n"+
						"%s\n\n"+
						"  [Enter / Y] Confirm Verified   •   [Esc / N] Dismiss",
					TitleStyle.Render(modalTitle),
					targetLine,
					PromptStyle.Render(m.sasCode),
					cmdStyle.Render(m.hexFingerprint),
					InfoStyle.Render("Compare these words out-of-band (voice call / in person).\nIf they match on both devices, their Ed25519 key is verified."),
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
			ErrorStyle.Render("⚠  ⚠  ⚠   WARNING: Peer identity does NOT match previously pinned key!   ⚠  ⚠  ⚠"),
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
