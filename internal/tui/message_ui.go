// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// chatBoxKind controls how refreshChatViewport() dynamically renders an entry in m.messages.
// Keeping logical content in m.messages and box metadata in m.msgMeta allows every chat box
// and system box to re-wrap and re-frame cleanly on live terminal resize.
type chatBoxKind int

const (
	chatBoxPlain       chatBoxKind = iota // raw/pre-rendered entry (progress card, blank separator, or direct test injection)
	chatBoxHuman                          // Option 2A compact left-aligned rounded human chat box
	chatBoxSystem                         // Compact left-aligned rounded single-line system notice box
	chatBoxSystemBlock                    // Titled left-aligned rounded multi-line command output box (/help, /who, /support, etc.)
)

type chatBoxMeta struct {
	kind        chatBoxKind
	sender      string
	timestamp   string
	titleColor  string
	borderColor string
}

// roomPeerPalette defines harmonious (titleColor, borderColor) pairs assigned
// deterministically to distinct participants in Ephemeral Group Rooms.
var roomPeerPalette = [][2]string{
	{"205", "#9B4D8A"}, // Magenta / rose-plum
	{"81", "#2B7A9B"},  // Sky cyan / steel blue
	{"141", "#6D4CBB"}, // Soft violet / royal purple
	{"214", "#9E6B24"}, // Warm amber / bronze
	{"210", "#A64B5A"}, // Coral rose / muted crimson
	{"111", "#4769A6"}, // Periwinkle / slate blue
}

func peerPaletteColors(key string) (titleColor, borderColor string) {
	if key == "" {
		return "205", "#9B4D8A"
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	pair := roomPeerPalette[int(h.Sum32())%len(roomPeerPalette)]
	return pair[0], pair[1]
}

// chatClockFunc returns the local HH:MM timestamp for RAM-only chat message boxes.
// Never transmitted over the wire; swappable in unit tests.
var chatClockFunc = func() string {
	return time.Now().Format("15:04")
}

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return ansiEscapeRe.ReplaceAllString(s, "")
}

// trimRightPad strips trailing space padding added by Lipgloss Width(), including
// spaces immediately before a trailing ANSI reset sequence.
func trimRightPad(s string) string {
	s = strings.TrimRight(s, " ")
	if strings.HasSuffix(s, "\x1b[0m") {
		inner := strings.TrimRight(strings.TrimSuffix(s, "\x1b[0m"), " ")
		return inner + "\x1b[0m"
	}
	return s
}

// truncateVisual trims s to at most maxCols terminal cells, appending "…" if shortened.
func truncateVisual(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxCols {
		return s
	}
	runes := []rune(s)
	var b strings.Builder
	w := 0
	for _, r := range runes {
		rw := lipgloss.Width(string(r))
		if w+rw+1 > maxCols {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

// systemMetaFor derives semantic title & border colors for system messages.
func systemMetaFor(msg string, kind chatBoxKind) chatBoxMeta {
	plain := stripANSI(msg)
	lower := strings.ToLower(plain)

	switch {
	case strings.Contains(plain, "Screen-capture / remote software detected") ||
		strings.Contains(plain, "Incoming file offer") ||
		strings.Contains(plain, "🔒") ||
		strings.Contains(lower, "join request") ||
		strings.Contains(lower, "was kicked"):
		return chatBoxMeta{kind: kind, sender: "Notice", titleColor: "220", borderColor: "#9E7B2F"}

	case strings.Contains(plain, "⚠") ||
		strings.Contains(lower, "error") ||
		strings.Contains(lower, "failed") ||
		strings.Contains(lower, "blocked") ||
		strings.Contains(lower, "tamper") ||
		strings.Contains(lower, "closed the room") ||
		strings.Contains(lower, "disconnected"):
		return chatBoxMeta{kind: kind, sender: "Alert", titleColor: "196", borderColor: "#B83B4D"}

	case strings.Contains(plain, "✓") ||
		strings.Contains(plain, "🔓") ||
		strings.Contains(lower, "joined the room") ||
		strings.Contains(lower, "accepted") ||
		strings.Contains(lower, "sent file offer"):
		return chatBoxMeta{kind: kind, sender: "System", titleColor: "75", borderColor: "#3A7280"}

	default:
		return chatBoxMeta{kind: kind, sender: "System", titleColor: "245", borderColor: "#484163"}
	}
}

// renderPurpleGradientBar renders a sleek heavy-line (━) progress track with a TrueColor
// Veil Purple (#6124DF -> #C084FC -> #E879F9) gradient over a visible muted-purple (─) track.
func renderPurpleGradientBar(filled, total int) string {
	if total <= 0 {
		return ""
	}
	if filled < 0 {
		filled = 0
	}
	if filled > total {
		filled = total
	}

	const (
		r0, g0, b0 = 97.0, 36.0, 223.0   // #6124DF (Veil Purple)
		r1, g1, b1 = 192.0, 132.0, 252.0 // #C084FC (Bright Violet)
		r2, g2, b2 = 232.0, 121.0, 249.0 // #E879F9 (Leading Glow)
	)

	var out strings.Builder
	for i := 0; i < filled; i++ {
		t := 0.0
		if total > 1 {
			t = float64(i) / float64(total-1)
		}
		var r, g, b float64
		if t < 0.75 {
			u := t / 0.75
			r = r0 + (r1-r0)*u
			g = g0 + (g1-g0)*u
			b = b0 + (b1-b0)*u
		} else {
			u := (t - 0.75) / 0.25
			r = r1 + (r2-r1)*u
			g = g1 + (g2-g1)*u
			b = b1 + (b2-b1)*u
		}
		hex := fmt.Sprintf("#%02X%02X%02X", int(math.Round(r)), int(math.Round(g)), int(math.Round(b)))
		out.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Bold(true).Render("━"))
	}
	if unfilled := total - filled; unfilled > 0 {
		track := lipgloss.NewStyle().Foreground(lipgloss.Color("#5A5078")).Render(strings.Repeat("─", unfilled))
		out.WriteString(track)
	}
	return out.String()
}

// renderProgressCard renders Option 1B: a compact Veil Purple rounded mini transfer card
// containing the filename header, TrueColor purple gradient line bar, percentage, ETA,
// throughput, and 32 KiB AEAD badge. Every line is padded to an exact uniform outer width.
func renderProgressCard(fileName string, transferred, total int64, startTime time.Time, isSending bool, maxOuterW int) string {
	if total <= 0 {
		total = 1
	}
	if transferred < 0 {
		transferred = 0
	}
	pct := float64(transferred) / float64(total) * 100.0
	if math.IsNaN(pct) || pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}

	elapsed := time.Since(startTime).Seconds()
	var speed float64
	if elapsed > 0 {
		speed = float64(transferred) / elapsed
	}
	remaining := total - transferred
	if remaining < 0 {
		remaining = 0
	}
	etaStr := "--:--"
	if speed > 0 && remaining > 0 {
		etaSec := int(float64(remaining) / speed)
		etaStr = fmt.Sprintf("%02d:%02d", etaSec/60, etaSec%60)
	} else if remaining == 0 {
		etaStr = "00:00"
	}

	outerW := 58
	if maxOuterW > 0 && maxOuterW < outerW {
		outerW = maxOuterW
	}
	if outerW < 38 {
		outerW = 38
	}
	innerW := outerW - 4

	borderHex := "#6124DF"
	arrow := lipgloss.NewStyle().Foreground(lipgloss.Color("#C084FC")).Bold(true).Render("↑")
	if !isSending {
		borderHex = "#7C3AED"
		arrow = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Bold(true).Render("↓")
	}
	bStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(borderHex))

	if fileName == "" {
		if isSending {
			fileName = "Uploading file"
		} else {
			fileName = "Downloading file"
		}
	}
	maxTitleW := max(10, innerW-6)
	safeName := truncateVisual(fileName, maxTitleW)
	titleStyled := arrow + " " + lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFDF5")).Bold(true).Render(safeName)
	titleW := lipgloss.Width(titleStyled)

	topFill := max(1, outerW-5-titleW)
	topLine := bStyle.Render("╭─ ") + titleStyled + bStyle.Render(" "+strings.Repeat("─", topFill)+"╮")

	pctText := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFDF5")).Bold(true).Render(fmt.Sprintf("%5.1f%%", pct))
	etaText := InfoStyle.Render("ETA " + etaStr)
	sep := dividerStyle.Render(" · ")
	rightBarMeta := "  " + pctText + sep + etaText
	barLen := innerW - lipgloss.Width(rightBarMeta)
	if barLen < 10 {
		barLen = 10
	}
	filled := int(math.Round(pct / 100.0 * float64(barLen)))
	if filled > barLen {
		filled = barLen
	}
	row1Content := renderPurpleGradientBar(filled, barLen) + rightBarMeta

	metaText := fmt.Sprintf("%s / %s  ·  %s/s  ·  32 KiB AEAD",
		formatSize(transferred), formatSize(total), formatSize(int64(speed)))
	metaText = truncateVisual(metaText, innerW)
	row2Content := InfoStyle.Render(metaText)

	padRow := func(content string) string {
		pad := innerW - lipgloss.Width(content)
		if pad < 0 {
			pad = 0
		}
		return bStyle.Render("│ ") + content + strings.Repeat(" ", pad) + bStyle.Render(" │")
	}

	bottomLine := bStyle.Render("╰" + strings.Repeat("─", outerW-2) + "╯")

	return strings.Join([]string{
		topLine,
		padRow(row1Content),
		padRow(row2Content),
		bottomLine,
	}, "\n")
}

// renderTitledRoundedBox renders a compact auto-fit left-aligned rounded box with an
// embedded top-border title, soft-wrapping body lines cleanly to maxOuterW and measuring
// trimmed visual widths so short messages stay snug rather than stretching full width.
func renderTitledRoundedBox(headerStyled, body string, bodyDefaultStyle lipgloss.Style, borderColor string, maxOuterW int) string {
	capW := maxOuterW
	if capW < 24 {
		capW = 24
	}
	maxInnerW := capW - 4 // "│ " + content + " │"

	bStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(borderColor))
	headerW := lipgloss.Width(headerStyled)

	preStyled := strings.Contains(body, "\x1b[")
	wrappedBody := lipgloss.NewStyle().Width(maxInnerW).Render(body)
	rawLines := strings.Split(wrappedBody, "\n")
	if len(rawLines) == 0 {
		rawLines = []string{""}
	}

	// Trim Lipgloss Width() right-padding before measuring so short lines stay compact.
	trimmedLines := make([]string, len(rawLines))
	contentW := 0
	for i, l := range rawLines {
		t := trimRightPad(l)
		trimmedLines[i] = t
		if w := lipgloss.Width(t); w > contentW {
			contentW = w
		}
	}

	innerW := contentW
	if minInnerForHeader := headerW + 2; minInnerForHeader > innerW {
		innerW = minInnerForHeader
	}
	if innerW > maxInnerW {
		innerW = maxInnerW
	}
	outerW := innerW + 4

	topFill := max(1, outerW-5-headerW) // "╭─ " (3) + header + " " (1) + fill + "╮" (1)
	topLine := bStyle.Render("╭─ ") + headerStyled + bStyle.Render(" "+strings.Repeat("─", topFill)+"╮")

	lines := make([]string, 0, len(trimmedLines)+2)
	lines = append(lines, topLine)
	for _, tl := range trimmedLines {
		renderedLine := tl
		if !preStyled {
			if lipgloss.Width(renderedLine) > innerW {
				renderedLine = truncateVisual(renderedLine, innerW)
			}
			renderedLine = bodyDefaultStyle.Render(renderedLine)
		}
		pad := innerW - lipgloss.Width(renderedLine)
		if pad < 0 {
			pad = 0
		}
		lines = append(lines, bStyle.Render("│ ")+renderedLine+strings.Repeat(" ", pad)+bStyle.Render(" │"))
	}
	lines = append(lines, bStyle.Render("╰"+strings.Repeat("─", outerW-2)+"╯"))

	return strings.Join(lines, "\n")
}

// renderChatMessageBox renders Option 2A: a compact left-aligned rounded chat message box
// capped to an ergonomic 74-col reading column with sender + local HH:MM timestamp.
func renderChatMessageBox(sender, timestamp, body, titleColor, borderColor string, maxOuterW int) string {
	capW := 74
	if maxOuterW > 0 && maxOuterW < capW {
		capW = maxOuterW
	}
	if capW < 24 {
		capW = 24
	}
	safeSender := truncateVisual(sender, max(8, capW-14))
	headerStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(titleColor)).Bold(true).Render(safeSender)
	if timestamp != "" {
		headerStyled += InfoStyle.Render(" · " + timestamp)
	}
	bodyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	return renderTitledRoundedBox(headerStyled, body, bodyStyle, borderColor, capW)
}

// renderSystemBox renders a compact left-aligned rounded box for system notices and
// multi-line command outputs (/help, /license, /support, /feedback, /who, /circuit).
func renderSystemBox(title, body, titleColor, borderColor string, maxOuterW int) string {
	capW := maxOuterW
	if capW < 24 {
		capW = 24
	}
	safeTitle := truncateVisual(strings.TrimSuffix(strings.TrimSpace(title), ":"), max(8, capW-10))
	if safeTitle == "" {
		safeTitle = "System"
	}
	headerStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(titleColor)).Bold(true).Render(safeTitle)
	return renderTitledRoundedBox(headerStyled, body, InfoStyle, borderColor, capW)
}

// chatContentWidth returns the safe usable inner width inside the Chat Box viewport.
func (m uiModel) chatContentWidth() int {
	if m.viewport.Width >= 24 {
		return m.viewport.Width
	}
	if m.windowWidth >= 28 {
		return m.windowWidth - 4
	}
	return 74
}

func (m *uiModel) syncMsgMetaLen() {
	for len(m.msgMeta) < len(m.messages) {
		m.msgMeta = append(m.msgMeta, chatBoxMeta{kind: chatBoxPlain})
	}
	if len(m.msgMeta) > len(m.messages) {
		m.msgMeta = m.msgMeta[:len(m.messages)]
	}
}

func (m *uiModel) appendMessageEntry(raw string, meta chatBoxMeta) {
	m.syncMsgMetaLen()
	m.messages = append(m.messages, raw)
	m.msgMeta = append(m.msgMeta, meta)
}

func (m *uiModel) setMessageEntry(idx int, raw string, meta chatBoxMeta) {
	m.syncMsgMetaLen()
	if idx >= 0 && idx < len(m.messages) {
		m.messages[idx] = raw
		m.msgMeta[idx] = meta
	} else {
		m.appendMessageEntry(raw, meta)
	}
}

// appendChatMessage records a human chat message rendered inside a compact left-aligned
// rounded box (Option 2A) with color-coded borders and a local RAM-only HH:MM timestamp.
func (m *uiModel) appendChatMessage(sender, body string, isSelf, isMismatch bool, colorKey string) {
	var titleColor, borderColor string
	switch {
	case isMismatch:
		titleColor, borderColor = "196", "196"
	case isSelf:
		titleColor, borderColor = "86", "#2B7A6F"
	default:
		titleColor, borderColor = peerPaletteColors(colorKey)
	}
	m.appendMessageEntry(body, chatBoxMeta{
		kind:        chatBoxHuman,
		sender:      sender,
		timestamp:   chatClockFunc(),
		titleColor:  titleColor,
		borderColor: borderColor,
	})
}
