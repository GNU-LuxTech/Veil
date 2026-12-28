// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// enterChatReset transitions cleanly into StateChat with FocusInput active and auto-tail enabled.
func (m *uiModel) enterChatReset() {
	m.state = StateChat
	m.chatFocus = FocusInput
	m.chatAutoTail = true
	m.showChatBanner = !m.quietMode
	m.chatBannerLines = nil
	m.textarea.Focus()
	m.recalcLayout()
}

// setChatFocus switches keyboard focus among FocusInput, FocusChat, and FocusDiagnostics.
func (m *uiModel) setChatFocus(target ChatFocus) tea.Cmd {
	if target == FocusDiagnostics && !m.showVerboseDrawer {
		target = FocusInput
	}
	m.chatFocus = target
	if target == FocusInput && !m.showSASModal {
		m.textarea.Focus()
		return textarea.Blink
	}
	m.textarea.Blur()
	return nil
}

// cycleChatFocus cycles forward (Tab) or backward (Shift+Tab) across the active framed panes:
// Input -> Chat -> Diagnostics (if visible) -> Input.
func (m *uiModel) cycleChatFocus(forward bool) tea.Cmd {
	order := []ChatFocus{FocusInput, FocusChat}
	if m.showVerboseDrawer {
		order = append(order, FocusDiagnostics)
	}
	idx := 0
	for i, f := range order {
		if f == m.chatFocus {
			idx = i
			break
		}
	}
	if forward {
		idx = (idx + 1) % len(order)
	} else {
		idx = (idx - 1 + len(order)) % len(order)
	}
	return m.setChatFocus(order[idx])
}

// renderChatWelcomeBanner renders a centered, responsive Veil opening header with a quiet
// mission-first /support notice and centered session status lines at the top of a newly opened
// 1:1 chat or group room. It re-centers dynamically on resize, scrolls away naturally as chat
// progresses, and clears on /clear.
// formatShortDuration formats Go durations cleanly for UI display (e.g. "5m" instead of "5m0s").
func formatShortDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

func renderChatWelcomeBanner(wrapW, viewH int, statusLines []string, autoLockAfter time.Duration) string {
	centerLine := func(s string) string {
		return lipgloss.NewStyle().Width(wrapW).Align(lipgloss.Center).Render(s)
	}
	divW := min(74, max(20, wrapW-8))
	divider := centerLine(dividerStyle.Render(strings.Repeat("─", divW)))

	var lines []string
	if viewH >= 14 && wrapW >= 40 {
		logo := lipgloss.PlaceHorizontal(wrapW, lipgloss.Center, splashLogoStyle.Render(splashLogoASCII))
		subtitle := centerLine(splashSubtitleStyle.Render("Ephemeral • Encrypted • Untraced  ·  RAM-only session (zero disk logs)"))
		support1 := centerLine(InfoStyle.Render("Free & open-source forever (GPLv3), built independently with zero tracking."))
		support2 := centerLine(
			InfoStyle.Render("Enjoying Veil? Type ") +
				cmdStyle.Render("/support") +
				InfoStyle.Render(" to help fund development & a future security audit."),
		)
		lines = []string{
			"",
			logo,
			subtitle,
			"",
			support1,
			support2,
			"",
			divider,
		}
	} else {
		// Compact fallback for tight terminals (e.g. 80x24 with -v Diagnostics Drawer open)
		// so the initial session status / room address remains immediately visible.
		compactHead := centerLine(TitleStyle.Render("Veil") + "  " + splashSubtitleStyle.Render("Ephemeral • Encrypted • Untraced"))
		compactSupport := centerLine(
			InfoStyle.Render("Free & open-source (GPLv3) · Type ") +
				cmdStyle.Render("/support") +
				InfoStyle.Render(" to back independent dev & audit"),
		)
		lines = []string{
			compactHead,
			compactSupport,
			divider,
		}
	}

	if len(statusLines) > 0 || autoLockAfter > 0 {
		lines = append(lines, "")
		for _, sl := range statusLines {
			lines = append(lines, centerLine(sl))
		}
		if autoLockAfter > 0 {
			autoLine := InfoStyle.Render(fmt.Sprintf("Auto-lock active (%s idle → F10 Privacy Curtain · /autolock off to disable)", formatShortDuration(autoLockAfter)))
			lines = append(lines, centerLine(autoLine))
		}
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

// refreshChatViewport soft-wraps all chat messages to m.viewport.Width so long lines never
// clip the Chat Box border, and auto-tails only when m.chatAutoTail is active.
func (m *uiModel) refreshChatViewport() {
	wrapW := m.viewport.Width
	if wrapW < 20 {
		wrapW = 76
	}
	if !m.showChatBanner && len(m.chatBannerLines) == 0 && len(m.messages) == 0 {
		m.viewport.SetContent("")
		return
	}
	wrapStyle := lipgloss.NewStyle().Width(wrapW)
	parts := make([]string, 0, len(m.messages)+len(m.chatBannerLines)+1)
	if m.showChatBanner {
		parts = append(parts, renderChatWelcomeBanner(wrapW, m.viewport.Height, m.chatBannerLines, m.autoLockAfter))
	} else if len(m.chatBannerLines) > 0 {
		// --quiet mode: suppress ASCII logo/support banner while preserving opening status lines.
		for _, sl := range m.chatBannerLines {
			parts = append(parts, wrapStyle.Render(sl))
		}
	}
	for i, msg := range m.messages {
		meta := chatBoxMeta{kind: chatBoxPlain}
		if i < len(m.msgMeta) {
			meta = m.msgMeta[i]
		}
		switch meta.kind {
		case chatBoxHuman:
			parts = append(parts, renderChatMessageBox(meta.sender, meta.timestamp, msg, meta.titleColor, meta.borderColor, wrapW))
		case chatBoxSystem:
			sysCap := min(86, wrapW)
			parts = append(parts, renderSystemBox(meta.sender, msg, meta.titleColor, meta.borderColor, sysCap))
		case chatBoxSystemBlock:
			title := meta.sender
			body := msg
			if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
				title = stripANSI(msg[:idx])
				body = msg[idx+1:]
			}
			parts = append(parts, renderSystemBox(title, body, meta.titleColor, meta.borderColor, wrapW))
		default:
			parts = append(parts, wrapStyle.Render(msg))
		}
	}
	m.viewport.SetContent(strings.Join(parts, "\n"))
	if m.chatAutoTail {
		m.viewport.GotoBottom()
	}
}

// handleChatScroll processes scrolling keys when FocusChat owns keyboard focus.
func (m *uiModel) handleChatScroll(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyUp:
		m.viewport.LineUp(1)
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyDown:
		m.viewport.LineDown(1)
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyPgUp:
		m.viewport.HalfViewUp()
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyPgDown:
		m.viewport.HalfViewDown()
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyHome:
		m.viewport.GotoTop()
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyEnd:
		m.viewport.GotoBottom()
		m.chatAutoTail = true
		return true
	default:
		switch msg.String() {
		case "k":
			m.viewport.LineUp(1)
			m.chatAutoTail = m.viewport.AtBottom()
			return true
		case "j":
			m.viewport.LineDown(1)
			m.chatAutoTail = m.viewport.AtBottom()
			return true
		}
		return false
	}
}

// verboseDrawerOuterHeight returns the total terminal rows reserved for the bottom drawer
// (including rounded border and header line), ~30% of window height clamped to [5, 12].
func (m uiModel) verboseDrawerOuterHeight() int {
	if !m.showVerboseDrawer || !m.supportsVerboseDrawer() {
		return 0
	}
	h := m.windowHeight
	if h <= 0 {
		h = 24
	}
	outer := h * 30 / 100
	if outer < 5 {
		outer = 5
	}
	if outer > 12 {
		outer = 12
	}
	minAbove := 7
	if m.state == StateChat {
		minAbove = 9 // 6-row min Chat Box + 3-row Input Box
	}
	if h-outer < minAbove {
		outer = h - minAbove
		if outer < 4 {
			outer = 4
		}
	}
	return outer
}

const (
	passphraseCardWidth     = 66
	mainMenuCardWidth       = 66
	joinCardWidth           = 72
	privacyCurtainCardWidth = 72
	sessionOptionsCardWidth = 78
	feedbackCardWidth       = 80
)

// cardOuterWidth clamps a preferred centered card width so it fits cleanly on narrow terminals.
func (m uiModel) cardOuterWidth(preferred int) int {
	w := m.windowWidth
	if w <= 0 {
		w = 80
	}
	maxW := w - 4
	if maxW < 36 {
		maxW = max(24, w-2)
	}
	if preferred > maxW {
		return maxW
	}
	return preferred
}

// cardInnerWidth returns the usable content width inside a centered card (excluding 2 border + 4 pad cols).
func (m uiModel) cardInnerWidth(preferred int) int {
	return max(20, m.cardOuterWidth(preferred)-6)
}

// joinContactsListSpec returns the nested width, bounded height, and pagination mode for Saved Contacts.
func (m uiModel) joinContactsListSpec() (w, h int, paginate bool) {
	innerW := m.cardInnerWidth(joinCardWidth)
	w = max(16, innerW-4) // nested rounded border (2) + horizontal padding (2)

	winH := m.windowHeight
	if winH <= 0 {
		winH = 24
	}
	maxH := winH - 20
	if maxH < 2 {
		maxH = 2
	}
	if maxH > 8 {
		maxH = 8
	}

	idealH := len(m.contacts) * 2
	if idealH <= 0 {
		return w, 2, false
	}
	if idealH <= maxH {
		return w, idealH, false
	}
	return w, maxH, true
}

// rebuildContactsList rebuilds the Saved Contacts list sized for the centered Join card.
func (m *uiModel) rebuildContactsList() {
	cw, ch, paginate := m.joinContactsListSpec()
	m.contactsList = buildContactsList(m.contacts, cw, ch, paginate)
}

// placeCenteredWithFooter centers content above the quiet bottom-pinned GPLv3 LicenseFooterLine
// with exact terminal row budgeting across all pre-session screens.
func (m uiModel) placeCenteredWithFooter(content string) string {
	w, h := m.windowWidth, m.windowHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}

	footerW := max(20, w-4)
	footerText := InfoStyle.Copy().
		Width(footerW).
		Align(lipgloss.Center).
		Render(LicenseFooterLine)
	footerBlock := lipgloss.PlaceHorizontal(w, lipgloss.Center, footerText)

	contentH := lipgloss.Height(content)
	footerH := lipgloss.Height(footerBlock)

	// Tight terminal fallback: keep everything vertically centered without clipping.
	if h < contentH+footerH+1 {
		combined := lipgloss.JoinVertical(lipgloss.Center, content, "", footerBlock)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, combined)
	}

	bottomPad := 0
	if h >= contentH+footerH+3 {
		bottomPad = 1
	}
	bodyH := h - footerH - bottomPad
	topArea := lipgloss.Place(w, bodyH, lipgloss.Center, lipgloss.Center, content)

	if bottomPad > 0 {
		return lipgloss.JoinVertical(lipgloss.Left, topArea, footerBlock, "")
	}
	return lipgloss.JoinVertical(lipgloss.Left, topArea, footerBlock)
}

// renderNestedInputBox wraps a single-line textinput inside a rounded box matching the #27 Input Box.
func renderNestedInputBox(inputView string, innerW int, focused bool) string {
	border := dimStyle
	if focused {
		border = focusedBoxStyle
	}
	return border.Copy().
		Width(max(16, innerW-2)).
		Padding(0, 1).
		Render(inputView)
}

// renderCenteredCard renders a compact Veil Purple rounded card with internal Veil pill header,
// optional right badge, subtle divider, body, and muted hints above the bottom-pinned GPLv3 footer.
func (m uiModel) renderCenteredCard(preferredOuterW int, title, rightBadge, body, footerHint string) string {
	outerW := m.cardOuterWidth(preferredOuterW)
	boxW := max(24, outerW-2)
	innerW := max(20, boxW-4)

	left := TitleStyle.Render("Veil") + "  " + verboseInfoStyle.Render(title)
	header := renderBoxHeader(left, rightBadge, innerW)
	divider := dividerStyle.Render(strings.Repeat("─", innerW))

	parts := []string{header, divider, "", body}
	if footerHint != "" {
		hint := InfoStyle.Copy().Width(innerW).Render(footerHint)
		parts = append(parts, "", hint)
	}

	card := focusedBoxStyle.Copy().
		Width(boxW).
		Padding(0, 2).
		Render(strings.Join(parts, "\n"))

	return m.placeCenteredWithFooter(card)
}

// recalcLayout sizes all framed TUI containers, viewports, and inputs with exact row budgeting.
func (m *uiModel) recalcLayout() {
	w := m.windowWidth
	h := m.windowHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}

	menuInnerW := m.cardInnerWidth(mainMenuCardWidth)
	menuH := max(1, len(m.list.Items()))
	m.list.SetSize(menuInnerW, menuH)

	passNestedW := max(16, m.cardInnerWidth(passphraseCardWidth)-4)
	m.passphraseInput.Width = max(12, passNestedW-3)
	m.joinNickInput.Width = max(12, passNestedW-3)
	curtainNestedW := max(16, m.cardInnerWidth(privacyCurtainCardWidth)-4)
	m.curtainPassInput.Width = max(12, curtainNestedW-3)
	if m.state == StateSessionOptions {
		optNestedW := max(16, m.cardInnerWidth(sessionOptionsCardWidth)-4)
		m.roomPassInput.Width = max(12, optNestedW-3)
	} else {
		m.roomPassInput.Width = max(12, passNestedW-3)
	}

	joinNestedW := max(16, m.cardInnerWidth(joinCardWidth)-4)
	m.textinput.Width = max(12, joinNestedW-3)

	feedbackNestedW := max(16, m.cardInnerWidth(feedbackCardWidth)-4)
	m.feedbackTitleInput.Width = max(12, feedbackNestedW-3)
	m.feedbackBodyInput.SetWidth(feedbackNestedW)
	if h <= 25 {
		m.feedbackBodyInput.SetHeight(2)
	} else {
		m.feedbackBodyInput.SetHeight(3)
	}

	drawerOuterH := m.verboseDrawerOuterHeight()
	// Chat Box (top) + Input Box (3 rows outer: 1 typing line + 2 borders) + Diagnostics Box (bottom).
	const inputOuterH = 3
	chatOuterH := h - inputOuterH - drawerOuterH
	if chatOuterH < 6 {
		chatOuterH = 6
	}
	innerW := max(20, w-4) // 2 rounded border cols + 2 horizontal padding cols
	// Chat Box inner chrome: 2 border rows + 1 header row + 1 divider row = 4 rows.
	m.viewport.Width = innerW
	m.viewport.Height = max(2, chatOuterH-4)
	m.licenseViewport.Width = innerW
	m.licenseViewport.Height = max(2, h-4)
	m.supportViewport.Width = innerW
	m.supportViewport.Height = max(2, h-4)
	m.textarea.SetWidth(innerW)

	if drawerOuterH > 0 {
		m.verboseViewport.Width = innerW
		m.verboseViewport.Height = max(1, drawerOuterH-3) // 2 border rows + 1 header row
	}

	cw, ch, paginate := m.joinContactsListSpec()
	m.contactsList.SetShowPagination(paginate)
	m.contactsList.SetSize(cw, ch)
}

// syncLicenseViewport soft-wraps the full GPLv3 notice to fit m.licenseViewport.Width.
func (m *uiModel) syncLicenseViewport() {
	wrapW := m.licenseViewport.Width
	if wrapW < 20 {
		wrapW = 76
	}
	wrapped := lipgloss.NewStyle().Width(wrapW).Render(LicenseFullNotice())
	m.licenseViewport.SetContent(wrapped)
}

// syncSupportViewport soft-wraps the support notice (plus optional copy feedback) to m.supportViewport.Width.
func (m *uiModel) syncSupportViewport() {
	wrapW := m.supportViewport.Width
	if wrapW < 20 {
		wrapW = 76
	}
	body := SupportFullNotice()
	if m.supportStatusMsg != "" {
		body = m.supportStatusMsg + "\n\n" + body
	}
	wrapped := lipgloss.NewStyle().Width(wrapW).Render(body)
	m.supportViewport.SetContent(wrapped)
}

// syncVerboseViewport pulls the latest RAM ring buffer and cover counters into verboseViewport.
func (m *uiModel) syncVerboseViewport() {
	entries, dTx, dRx := diag.Default.Snapshot()
	m.verboseDummyTx = dTx
	m.verboseDummyRx = dRx
	m.verboseViewport.SetContent(diag.FormatEntries(entries, m.verboseViewport.Width))
	if m.verboseAutoTail {
		m.verboseViewport.GotoBottom()
	}
}

// toggleVerboseDrawerVisibility strictly hides or re-opens the diagnostics drawer container
// when verbose mode is already active (launched with -v or enabled via /verbose on).
// It never activates or disables verbose capture itself.
func (m *uiModel) toggleVerboseDrawerVisibility() tea.Cmd {
	if !diag.IsEnabled() {
		return nil
	}
	m.showVerboseDrawer = !m.showVerboseDrawer
	if !m.showVerboseDrawer {
		var focusCmd tea.Cmd
		if m.chatFocus == FocusDiagnostics {
			focusCmd = m.setChatFocus(FocusInput)
		}
		m.recalcLayout()
		m.refreshChatViewport()
		return focusCmd
	}

	m.verboseAutoTail = true
	m.recalcLayout()
	m.refreshChatViewport()
	m.syncVerboseViewport()
	return nil
}

// setVerboseModeUI explicitly turns live verbose capture ON (/verbose on) or OFF (/verbose off).
// Turning ON always opens the drawer (never closes it) and refreshes Tor circuit hops asynchronously.
func (m *uiModel) setVerboseModeUI(enable bool) tea.Cmd {
	wasEnabled := diag.IsEnabled()
	diag.SetEnabled(enable)
	m.showVerboseDrawer = enable

	if !enable {
		var focusCmd tea.Cmd
		if m.chatFocus == FocusDiagnostics {
			focusCmd = m.setChatFocus(FocusInput)
		}
		m.recalcLayout()
		m.refreshChatViewport()
		return focusCmd
	}

	m.verboseAutoTail = true
	m.recalcLayout()
	m.refreshChatViewport()
	if !wasEnabled {
		diag.Info("verbose mode enabled via /verbose on (RAM-only, Ctrl+L hides/shows drawer)")
	}
	m.syncVerboseViewport()
	if m.t != nil {
		return fetchTorCircuitCmd(m.t, true)
	}
	return nil
}

// handleVerboseScroll processes navigation keys for the diagnostics drawer viewport.
// Returns true if the key was consumed.
func (m *uiModel) handleVerboseScroll(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyUp:
		m.verboseViewport.LineUp(1)
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyDown:
		m.verboseViewport.LineDown(1)
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyPgUp:
		m.verboseViewport.HalfViewUp()
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyPgDown:
		m.verboseViewport.HalfViewDown()
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyHome:
		m.verboseViewport.GotoTop()
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyEnd:
		m.verboseViewport.GotoBottom()
		m.verboseAutoTail = true
		return true
	default:
		switch msg.String() {
		case "k":
			if m.chatFocus == FocusDiagnostics {
				m.verboseViewport.LineUp(1)
				m.verboseAutoTail = m.verboseViewport.AtBottom()
				return true
			}
		case "j":
			if m.chatFocus == FocusDiagnostics {
				m.verboseViewport.LineDown(1)
				m.verboseAutoTail = m.verboseViewport.AtBottom()
				return true
			}
		}
		return false
	}
}

// renderBoxHeader formats a single-line box header with left title/status and right-aligned hints.
func renderBoxHeader(left, right string, innerW int) string {
	if innerW < 20 {
		innerW = 20
	}
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	if rw > 0 && lw+rw+2 <= innerW {
		gap := strings.Repeat(" ", innerW-lw-rw)
		return left + gap + right
	}
	return lipgloss.NewStyle().MaxWidth(innerW).Render(left)
}

// shortOnion abbreviates a 56-char Tor v3 onion ID for tight single-line headers
// (e.g., "xergprunqc...n57a.onion") while leaving short test IDs intact.
func shortOnion(id string) string {
	id = strings.TrimSuffix(id, ".onion")
	if len(id) > 18 {
		return id[:10] + "..." + id[len(id)-4:] + ".onion"
	}
	return id + ".onion"
}

// renderChatBox renders the top framed Chat container with internal header, divider, and messages.
func (m uiModel) renderChatBox() string {
	w, h := m.windowWidth, m.windowHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	const inputOuterH = 3
	chatOuterH := max(6, h-inputOuterH-m.verboseDrawerOuterHeight())
	innerW := max(20, w-4)

	tailBadge := ""
	if !m.chatAutoTail {
		tailBadge = " " + PromptStyle.Render("[PAUSED — End]")
	}
	var left, right string
	if m.roomMode {
		maxP := m.roomMaxPeers
		if m.roomHub != nil {
			maxP = m.roomHub.MaxPeers()
		} else if m.roomClient != nil {
			maxP = m.roomClient.MaxPeers()
		}
		count := len(m.roomRoster)
		if count == 0 {
			count = 1
		}
		roomLabel := fmt.Sprintf("ROOM (%d/%d)", count, maxP)
		if m.roomIsHost {
			if m.onion != nil && m.onion.ID != "" {
				roomLabel += " · " + shortOnion(m.onion.ID)
			}
		} else {
			hostLbl := shortOnion(m.peerAddress)
			if m.peerNick != "" {
				hostLbl = m.peerNick
				if m.peerVerified {
					hostLbl += " [✓]"
				}
			}
			roomLabel += " · Host: " + hostLbl
		}
		extra := ""
		if m.roomLocked {
			extra += " " + ErrorStyle.Render("[LOCKED]")
		}
		if m.roomIsHost && m.roomPendingCount > 0 {
			extra += " " + PromptStyle.Render(fmt.Sprintf("[%d PENDING — /who]", m.roomPendingCount))
		}
		left = TitleStyle.Render("Veil") + " " + verboseInfoStyle.Render(roomLabel) + extra + tailBadge
		f10Label := "[F10] hide"
		if m.curtainRequiresPassphrase() {
			f10Label = "[F10] lock"
		}
		if m.chatFocus == FocusChat {
			right = InfoStyle.Render("[↑↓/PgUp/PgDn] [Tab] [Esc] input")
		} else {
			r1 := InfoStyle.Render("[/who] [/exit] [/help] " + f10Label + " [F12] panic")
			r2 := InfoStyle.Render("[/who] [/exit] [/help] [F12] panic")
			switch {
			case lipgloss.Width(left)+lipgloss.Width(r1)+2 <= innerW:
				right = r1
			case lipgloss.Width(left)+lipgloss.Width(r2)+2 <= innerW:
				right = r2
			default:
				right = InfoStyle.Render("[/who] [/help] [F12] panic")
			}
		}
	} else {
		onionDisplay := shortOnion(m.peerAddress)
		peerLabel := onionDisplay
		if m.peerNick != "" {
			badge := " (unverified)"
			if m.peerVerified {
				badge = " [✓ VERIFIED]"
			}
			peerLabel = m.peerNick + badge + " (" + onionDisplay + ")"
		}
		left = TitleStyle.Render("Veil") + " " + verboseInfoStyle.Render(peerLabel) + tailBadge
		f10Label := "[F10] hide"
		if m.curtainRequiresPassphrase() {
			f10Label = "[F10] lock"
		}
		if m.chatFocus == FocusChat {
			right = InfoStyle.Render("[↑↓/PgUp/PgDn] [Tab] [Esc] input")
		} else {
			r1 := InfoStyle.Render("[/exit] [/help] " + f10Label + " [F12] panic")
			r2 := InfoStyle.Render("[/exit]  [/help]  [F12] panic")
			switch {
			case lipgloss.Width(left)+lipgloss.Width(r1)+2 <= innerW:
				right = r1
			case lipgloss.Width(left)+lipgloss.Width(r2)+2 <= innerW:
				right = r2
			default:
				right = InfoStyle.Render("[/help]  [F12] panic")
			}
		}
	}

	header := renderBoxHeader(left, right, innerW)
	divider := dividerStyle.Render(strings.Repeat("─", innerW))
	body := header + "\n" + divider + "\n" + m.viewport.View()

	border := chatBoxStyle
	if m.chatFocus == FocusChat {
		border = focusedBoxStyle
	}
	return border.Copy().
		Width(max(20, w-2)).
		Height(max(4, chatOuterH-2)).
		Padding(0, 1).
		Render(body)
}

// renderInputBox renders the compact 3-row framed Input container around m.textarea,
// embedding live slash-command hints directly in the top border when typing "/..." (0 extra rows).
func (m uiModel) renderInputBox() string {
	w := m.windowWidth
	if w <= 0 {
		w = 80
	}
	outerW := max(22, w)
	if m.state == StateChat && m.chatFocus == FocusInput && !m.showSASModal {
		if hint := slashHintLine(m.textarea.Value(), m.roomMode, m.roomIsHost, max(16, outerW-6)); hint != "" {
			innerW := outerW - 4
			bStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#6124DF"))
			hintStyled := cmdStyle.Render(hint)
			topFill := max(1, outerW-5-lipgloss.Width(hintStyled))
			topLine := bStyle.Render("╭─ ") + hintStyled + bStyle.Render(" "+strings.Repeat("─", topFill)+"╮")

			midContent := strings.Split(m.textarea.View(), "\n")[0]
			midPad := max(0, innerW-lipgloss.Width(midContent))
			midLine := bStyle.Render("│ ") + midContent + strings.Repeat(" ", midPad) + bStyle.Render(" │")
			botLine := bStyle.Render("╰" + strings.Repeat("─", outerW-2) + "╯")
			return topLine + "\n" + midLine + "\n" + botLine
		}
	}

	border := dimStyle
	if m.chatFocus == FocusInput {
		border = focusedBoxStyle
	}
	return border.Copy().
		Width(max(20, w-2)).
		Height(1).
		Padding(0, 1).
		Render(m.textarea.View())
}

// renderVerboseDrawer renders the bottom framed Diagnostics container.
func (m uiModel) renderVerboseDrawer() string {
	outerH := m.verboseDrawerOuterHeight()
	if outerH <= 0 {
		return ""
	}
	w := m.windowWidth
	if w <= 0 {
		w = 80
	}
	innerW := max(20, w-4)

	coverBadge := fmt.Sprintf("cover TX:%d RX:%d", m.verboseDummyTx, m.verboseDummyRx)
	var controls string
	if m.state == StateChat {
		if m.chatFocus == FocusDiagnostics {
			controls = "[↑↓/PgUp/PgDn] [Tab/Esc] input [Ctrl+L] hide"
		} else {
			controls = "[Tab] focus [Ctrl+L] hide"
		}
	} else {
		controls = "[↑↓/PgUp/PgDn] [Ctrl+L] hide"
	}
	tailNote := ""
	if !m.verboseAutoTail {
		tailNote = " " + PromptStyle.Render("[PAUSED — End]")
	}

	header := drawerTitleStyle.Render("DIAGNOSTICS (-v)") +
		tailNote +
		InfoStyle.Render("  │  "+coverBadge+"  │  "+controls)
	header = lipgloss.NewStyle().MaxWidth(innerW).Render(header)

	body := header + "\n" + m.verboseViewport.View()
	borderStyle := dimStyle
	if m.chatFocus == FocusDiagnostics {
		borderStyle = focusedBoxStyle
	}
	return borderStyle.Copy().
		Width(max(20, w-2)).
		Height(max(2, outerH-2)).
		Padding(0, 1).
		Render(body)
}

// renderSessionBox wraps pre-chat session screens (Loading, Prompt, KeyMismatch, FatalError)
// in a matching rounded top container anchored seamlessly above the Diagnostics drawer.
func (m uiModel) renderSessionBox(title, rightHint, content string, border lipgloss.Style) string {
	w, h := m.windowWidth, m.windowHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	outerH := m.verboseDrawerOuterHeight()
	topOuterH := max(6, h-outerH)
	innerW := max(20, w-4)

	left := TitleStyle.Render("Veil") + "  " + verboseInfoStyle.Render(title)
	right := InfoStyle.Render(rightHint)
	header := renderBoxHeader(left, right, innerW)
	divider := dividerStyle.Render(strings.Repeat("─", innerW))
	body := header + "\n" + divider + "\n" + content

	topBox := border.Copy().
		Width(max(20, w-2)).
		Height(max(4, topOuterH-2)).
		Padding(0, 1).
		Render(body)

	if outerH > 0 {
		return lipgloss.JoinVertical(lipgloss.Left, topBox, m.renderVerboseDrawer())
	}
	return topBox
}
