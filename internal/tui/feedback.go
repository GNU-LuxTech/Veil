// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	GitHubIssuesURL    = RepoURL + "/issues"
	GitHubIssuesNewURL = RepoURL + "/issues/new"
)

// FeedbackCategory categorizes user feedback in the guided StateFeedback wizard.
type FeedbackCategory int

const (
	FeedbackBug FeedbackCategory = iota
	FeedbackFeature
	FeedbackSecurity
)

func (c FeedbackCategory) Label() string {
	switch c {
	case FeedbackFeature:
		return "Feature / Idea"
	case FeedbackSecurity:
		return "Security Notice"
	default:
		return "Bug Report"
	}
}

func (c FeedbackCategory) TitlePrefix() string {
	switch c {
	case FeedbackFeature:
		return "[Feature] "
	case FeedbackSecurity:
		return "[Security] "
	default:
		return "[Bug] "
	}
}

func (c FeedbackCategory) GitHubLabel() string {
	switch c {
	case FeedbackFeature:
		return "enhancement"
	case FeedbackBug:
		return "bug"
	default:
		return ""
	}
}

func (c FeedbackCategory) Hint() string {
	switch c {
	case FeedbackFeature:
		return "Suggest a new command, UX refinement, or workflow idea."
	case FeedbackSecurity:
		return "Private disclosure via " + ContactEmail + " (never public GitHub)."
	default:
		return "Report a crash, TUI glitch, or unexpected behavior."
	}
}

// Swappable external URL launcher hook for isolated unit testing (never pops a browser in tests).
var openExternalURLFunc = openExternalURL

// FeedbackFullNotice returns the CLI --feedback summary.
func FeedbackFullNotice() string {
	return `Veil — Feedback, Bug Reports & Security Disclosures
===================================================

Veil runs with zero central telemetry servers — feedback is 100% manual
and opt-in.

Channels:
  - Bugs & Feature Ideas (GitHub Issues):
      ` + GitHubIssuesURL + `

  - Direct Email & Private Security Disclosures:
      ` + ContactEmail + `

Tip: Open "Feedback" from Veil's Main Menu for the guided in-app builder
(drafts your report locally, lets you copy it safely with Win+V excluded,
or opens a pre-filled GitHub Issue / Email link after explicit outside-Tor
confirmation).

Security Note: Please report potential vulnerabilities privately to
` + ContactEmail + ` rather than opening a public GitHub issue.`
}

// FeedbackChatNotice returns the concise local-only notice printed by /feedback in chat.
func FeedbackChatNotice() string {
	return "Veil Feedback (100% manual — zero telemetry / zero central servers):\n" +
		"  GitHub Issues (bugs & ideas): " + GitHubIssuesURL + "\n" +
		"  Email & Security Disclosures: " + ContactEmail + "\n" +
		"Tip: Open \"Feedback\" from Main Menu for the guided builder (pre-filled links & safe Win+V-excluded copy).\n" +
		"Security issues: always report privately via email, never as a public GitHub issue."
}

// sanitizedEnvBlock returns strictly non-identifying build/runtime metadata.
// Never includes .onion addresses, IPs, hostnames, usernames, contacts, or file paths.
func sanitizedEnvBlock() string {
	return fmt.Sprintf("- OS/Arch: `%s/%s`\n- Go Runtime: `%s`", runtime.GOOS, runtime.GOARCH, runtime.Version())
}

// buildFeedbackMarkdown formats the user's draft as clean Markdown for GitHub Issues and clipboard copy.
func buildFeedbackMarkdown(cat FeedbackCategory, title, details string, includeEnv bool) string {
	t := strings.TrimSpace(title)
	d := strings.TrimSpace(details)
	if d == "" {
		d = "(no additional details provided)"
	}
	var b strings.Builder
	b.WriteString("### Category\n")
	b.WriteString(cat.Label())
	b.WriteString("\n\n### Summary\n")
	b.WriteString(t)
	b.WriteString("\n\n### Details\n")
	b.WriteString(d)
	if includeEnv {
		b.WriteString("\n\n### System Info\n")
		b.WriteString(sanitizedEnvBlock())
	}
	return b.String()
}

// buildFeedbackPlainText formats the user's draft as clean plain text (no raw Markdown) for mail clients.
func buildFeedbackPlainText(cat FeedbackCategory, title, details string, includeEnv bool) string {
	t := strings.TrimSpace(title)
	d := strings.TrimSpace(details)
	if d == "" {
		d = "(no additional details provided)"
	}
	var b strings.Builder
	b.WriteString("Category: ")
	b.WriteString(cat.Label())
	b.WriteString("\nSummary:  ")
	b.WriteString(t)
	b.WriteString("\n\nDetails:\n")
	b.WriteString(d)
	if includeEnv {
		b.WriteString(fmt.Sprintf("\n\nSystem Info:\n- OS/Arch: %s/%s\n- Go Runtime: %s", runtime.GOOS, runtime.GOARCH, runtime.Version()))
	}
	return b.String()
}

func truncateForURL(s string, maxRunes int, suffix string) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "\n\n" + suffix
}

// buildGitHubIssueURL returns a pre-filled GitHub new-issue URL for Bug/Feature drafts.
// Returns "" for Security Notices so private disclosures are never routed to public GitHub.
func buildGitHubIssueURL(cat FeedbackCategory, title, details string, includeEnv bool) string {
	if cat == FeedbackSecurity {
		return ""
	}
	fullTitle := cat.TitlePrefix() + strings.TrimSpace(title)
	body := truncateForURL(
		buildFeedbackMarkdown(cat, title, details, includeEnv),
		3500,
		"*(truncated for URL length — use Copy formatted report inside Veil for full text)*",
	)
	q := url.Values{}
	q.Set("title", fullTitle)
	q.Set("body", body)
	if lbl := cat.GitHubLabel(); lbl != "" {
		q.Set("labels", lbl)
	}
	return GitHubIssuesNewURL + "?" + q.Encode()
}

// buildMailtoURL returns a pre-filled mailto: URL addressed strictly to ContactEmail.
// Uses %20 for spaces so desktop mail clients do not render literal '+' characters.
func buildMailtoURL(cat FeedbackCategory, title, details string, includeEnv bool) string {
	subj := "Veil " + cat.TitlePrefix() + strings.TrimSpace(title)
	body := truncateForURL(
		buildFeedbackPlainText(cat, title, details, includeEnv),
		1200,
		"(truncated for mailto URL — use Copy formatted report inside Veil for full text)",
	)
	q := url.Values{}
	q.Set("subject", subj)
	q.Set("body", body)
	encoded := strings.ReplaceAll(q.Encode(), "+", "%20")
	return "mailto:" + ContactEmail + "?" + encoded
}

// validateFeedbackURL enforces a strict URL allowlist so OS URL handlers can never be
// invoked with arbitrary schemes, domains, or control characters.
func validateFeedbackURL(rawURL string) error {
	if rawURL == "" || strings.ContainsAny(rawURL, "\r\n\x00") {
		return errors.New("invalid feedback URL")
	}
	if strings.HasPrefix(rawURL, GitHubIssuesNewURL+"?") {
		return nil
	}
	if strings.HasPrefix(rawURL, "mailto:"+ContactEmail+"?") {
		return nil
	}
	return errors.New("URL blocked by feedback allowlist")
}

func openExternalURL(rawURL string) error {
	if err := validateFeedbackURL(rawURL); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// rundll32 invokes ShellExecute directly without cmd.exe metacharacter (&, |, ^, %) parsing.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	case "darwin":
		cmd = exec.Command("open", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	return cmd.Start()
}

func (m *uiModel) resetFeedbackWizard() {
	m.feedbackStep = 0
	m.feedbackCat = FeedbackBug
	m.feedbackFocus = 0
	m.feedbackIncludeEnv = true
	m.feedbackErr = ""
	m.feedbackStatusMsg = ""
	m.feedbackConfirmURL = ""
	m.feedbackConfirmLabel = ""
	m.feedbackTitleInput.SetValue("")
	m.feedbackBodyInput.Reset()
	m.feedbackTitleInput.Blur()
	m.feedbackBodyInput.Blur()
}

func (m *uiModel) setFeedbackDraftFocus(idx int) tea.Cmd {
	m.feedbackFocus = (idx + 4) % 4
	m.feedbackErr = ""
	switch m.feedbackFocus {
	case 0:
		m.feedbackBodyInput.Blur()
		m.feedbackTitleInput.Focus()
		return textinput.Blink
	case 1:
		m.feedbackTitleInput.Blur()
		m.feedbackBodyInput.Focus()
		return textarea.Blink
	default:
		m.feedbackTitleInput.Blur()
		m.feedbackBodyInput.Blur()
		return nil
	}
}

func (m *uiModel) advanceFeedbackToDeliver() {
	if strings.TrimSpace(m.feedbackTitleInput.Value()) == "" {
		m.setFeedbackDraftFocus(0)
		m.feedbackErr = "Please enter a short title before continuing."
		return
	}
	m.feedbackErr = ""
	m.feedbackStatusMsg = ""
	m.feedbackConfirmURL = ""
	m.feedbackConfirmLabel = ""
	m.feedbackTitleInput.Blur()
	m.feedbackBodyInput.Blur()
	m.feedbackStep = 2
}

func (m uiModel) updateFeedback(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.feedbackStep {
	// ── Step 1/3: Category Selection ──────────────────────────────
	case 0:
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			switch keyMsg.Type {
			case tea.KeyEsc:
				m.resetFeedbackWizard()
				m.state = StateMainMenu
				return m, nil
			case tea.KeyLeft, tea.KeyShiftTab:
				m.feedbackCat = FeedbackCategory((int(m.feedbackCat) + 2) % 3)
				return m, nil
			case tea.KeyRight, tea.KeyTab:
				m.feedbackCat = FeedbackCategory((int(m.feedbackCat) + 1) % 3)
				return m, nil
			case tea.KeyEnter:
				m.feedbackStep = 1
				m.recalcLayout()
				return m, m.setFeedbackDraftFocus(0)
			default:
				switch keyMsg.String() {
				case "1":
					m.feedbackCat = FeedbackBug
					return m, nil
				case "2":
					m.feedbackCat = FeedbackFeature
					return m, nil
				case "3":
					m.feedbackCat = FeedbackSecurity
					return m, nil
				case "h", "H":
					m.feedbackCat = FeedbackCategory((int(m.feedbackCat) + 2) % 3)
					return m, nil
				case "l", "L":
					m.feedbackCat = FeedbackCategory((int(m.feedbackCat) + 1) % 3)
					return m, nil
				case "q", "Q":
					m.resetFeedbackWizard()
					m.state = StateMainMenu
					return m, nil
				}
			}
		}
		return m, nil

	// ── Step 2/3: Draft Title, Details & Sanitized Env Toggle ─────
	case 1:
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			switch keyMsg.Type {
			case tea.KeyEsc:
				m.feedbackTitleInput.Blur()
				m.feedbackBodyInput.Blur()
				m.feedbackErr = ""
				m.feedbackStep = 0
				return m, nil
			case tea.KeyTab:
				return m, m.setFeedbackDraftFocus(m.feedbackFocus + 1)
			case tea.KeyShiftTab:
				return m, m.setFeedbackDraftFocus(m.feedbackFocus - 1)
			case tea.KeyCtrlS:
				m.advanceFeedbackToDeliver()
				return m, nil
			case tea.KeyEnter:
				switch m.feedbackFocus {
				case 0:
					return m, m.setFeedbackDraftFocus(1)
				case 2:
					return m, m.setFeedbackDraftFocus(3)
				case 3:
					m.advanceFeedbackToDeliver()
					return m, nil
				}
			case tea.KeySpace:
				if m.feedbackFocus == 2 {
					m.feedbackIncludeEnv = !m.feedbackIncludeEnv
					return m, nil
				}
				if m.feedbackFocus == 3 {
					m.advanceFeedbackToDeliver()
					return m, nil
				}
			default:
				if keyMsg.String() == " " {
					if m.feedbackFocus == 2 {
						m.feedbackIncludeEnv = !m.feedbackIncludeEnv
						return m, nil
					}
					if m.feedbackFocus == 3 {
						m.advanceFeedbackToDeliver()
						return m, nil
					}
				}
			}
		}

		if m.feedbackFocus == 0 {
			var cmd tea.Cmd
			m.feedbackTitleInput, cmd = m.feedbackTitleInput.Update(msg)
			return m, cmd
		}
		if m.feedbackFocus == 1 {
			var cmd tea.Cmd
			m.feedbackBodyInput, cmd = m.feedbackBodyInput.Update(msg)
			return m, cmd
		}
		return m, nil

	// ── Step 3/3: Delivery Channel & Outside-Tor OPSEC Gate ───────
	default:
		keyMsg, ok := msg.(tea.KeyMsg)
		if !ok {
			return m, nil
		}

		// Explicit outside-Tor confirmation prompt active.
		if m.feedbackConfirmURL != "" {
			switch strings.ToLower(keyMsg.String()) {
			case "y":
				targetURL := m.feedbackConfirmURL
				label := m.feedbackConfirmLabel
				m.feedbackConfirmURL = ""
				m.feedbackConfirmLabel = ""
				if err := openExternalURLFunc(targetURL); err != nil {
					m.feedbackStatusMsg = ErrorStyle.Render("Could not open " + label + ": " + err.Error())
				} else {
					m.feedbackStatusMsg = cmdStyle.Render("✓ Opened pre-filled feedback in your " + label + ".")
				}
				return m, nil
			case "n", "esc":
				m.feedbackConfirmURL = ""
				m.feedbackConfirmLabel = ""
				m.feedbackStatusMsg = InfoStyle.Render("Canceled — nothing left Tor. You can still copy safely offline.")
				return m, nil
			}
			return m, nil
		}

		if keyMsg.Type == tea.KeyEsc {
			m.feedbackStatusMsg = ""
			m.feedbackStep = 1
			m.recalcLayout()
			return m, m.setFeedbackDraftFocus(0)
		}

		title := m.feedbackTitleInput.Value()
		details := m.feedbackBodyInput.Value()

		copySafely := func(label, text string) {
			if err := copyClipboardFunc(text); err != nil {
				m.feedbackStatusMsg = ErrorStyle.Render("Clipboard copy failed: " + err.Error())
			} else {
				m.feedbackStatusMsg = cmdStyle.Render("✓ Copied " + label + " safely (offline · Win+V & Cloud excluded).")
			}
		}

		switch strings.ToLower(keyMsg.String()) {
		case "q":
			m.resetFeedbackWizard()
			m.state = StateMainMenu
			return m, nil
		case "1":
			if m.feedbackCat == FeedbackSecurity {
				m.feedbackConfirmURL = buildMailtoURL(m.feedbackCat, title, details, m.feedbackIncludeEnv)
				m.feedbackConfirmLabel = "mail client"
				m.feedbackStatusMsg = ""
			} else {
				m.feedbackConfirmURL = buildGitHubIssueURL(m.feedbackCat, title, details, m.feedbackIncludeEnv)
				m.feedbackConfirmLabel = "external browser"
				m.feedbackStatusMsg = ""
			}
			return m, nil
		case "2":
			if m.feedbackCat == FeedbackSecurity {
				copySafely("security report", buildFeedbackMarkdown(m.feedbackCat, title, details, m.feedbackIncludeEnv))
			} else {
				m.feedbackConfirmURL = buildMailtoURL(m.feedbackCat, title, details, m.feedbackIncludeEnv)
				m.feedbackConfirmLabel = "mail client"
				m.feedbackStatusMsg = ""
			}
			return m, nil
		case "3":
			if m.feedbackCat == FeedbackSecurity {
				copySafely(ContactEmail, ContactEmail)
			} else {
				copySafely("formatted report", buildFeedbackMarkdown(m.feedbackCat, title, details, m.feedbackIncludeEnv))
			}
			return m, nil
		case "4":
			if m.feedbackCat != FeedbackSecurity {
				copySafely("GitHub Issue URL", buildGitHubIssueURL(m.feedbackCat, title, details, m.feedbackIncludeEnv))
			}
			return m, nil
		}
		return m, nil
	}
}

func (m uiModel) renderFeedbackCard() string {
	switch m.feedbackStep {
	// ── Step 1/3: Category Selection ──────────────────────────────
	case 0:
		innerW := m.cardInnerWidth(feedbackCardWidth)
		cats := []FeedbackCategory{FeedbackBug, FeedbackFeature, FeedbackSecurity}
		pills := make([]string, len(cats))
		for i, c := range cats {
			text := fmt.Sprintf("[%d] %s", i+1, c.Label())
			switch {
			case c == m.feedbackCat:
				pills[i] = optSelectedStyle.Render(text)
			case c == FeedbackSecurity:
				pills[i] = optLockedStyle.Render(text)
			default:
				pills[i] = optUncheckedStyle.Render(text)
			}
		}
		var row string
		if innerW >= 59 {
			joined := lipgloss.JoinHorizontal(lipgloss.Center, pills[0], " ", pills[1], " ", pills[2])
			row = lipgloss.PlaceHorizontal(innerW, lipgloss.Center, joined)
		} else {
			row = lipgloss.JoinVertical(lipgloss.Left, pills...)
		}

		body := strings.Join([]string{
			lipgloss.NewStyle().Width(innerW).Render("What kind of feedback would you like to send?"),
			"",
			row,
			"",
			InfoStyle.Copy().Width(innerW).Render("▸ " + m.feedbackCat.Hint()),
		}, "\n")

		return m.renderCenteredCard(
			feedbackCardWidth,
			"Feedback",
			InfoStyle.Render("Step 1/3"),
			body,
			"[←→/1-3] select · [Enter] next · [Esc] menu",
		)

	// ── Step 2/3: Guided Draft Form ───────────────────────────────
	case 1:
		innerW := m.cardInnerWidth(feedbackCardWidth)
		titleLabel := InfoStyle.Render("Title")
		bodyLabel := InfoStyle.Render("Details")
		if m.feedbackFocus == 0 {
			titleLabel = verboseInfoStyle.Render("Title")
		}
		if m.feedbackFocus == 1 {
			bodyLabel = verboseInfoStyle.Render("Details")
		}

		detailsBorder := dimStyle
		if m.feedbackFocus == 1 {
			detailsBorder = focusedBoxStyle
		}
		detailsBox := detailsBorder.Copy().
			Width(max(16, innerW-2)).
			Padding(0, 1).
			Render(m.feedbackBodyInput.View())

		envBox := "[ ]"
		if m.feedbackIncludeEnv {
			envBox = "[X]"
		}
		envText := envBox + " Allow basic system info (OS/Go)"
		var envPill string
		if m.feedbackFocus == 2 {
			envPill = optSelectedStyle.Render(envText)
		} else if m.feedbackIncludeEnv {
			envPill = optCheckedStyle.Render(envText)
		} else {
			envPill = optUncheckedStyle.Render(envText)
		}

		var contPill string
		if m.feedbackFocus == 3 {
			contPill = optSelectedStyle.Render("Continue →")
		} else {
			contPill = optUncheckedStyle.Render("[ Continue → ]")
		}

		actionRow := renderBoxHeader(envPill, contPill, innerW)

		parts := []string{
			titleLabel,
			renderNestedInputBox(m.feedbackTitleInput.View(), innerW, m.feedbackFocus == 0),
			bodyLabel,
			detailsBox,
			"",
			actionRow,
		}
		if m.feedbackFocus == 2 {
			preview := fmt.Sprintf("▸ Adds only: %s/%s · %s (no IP, .onion, or paths)", runtime.GOOS, runtime.GOARCH, runtime.Version())
			parts = append(parts, "", InfoStyle.Copy().Width(innerW).Render(preview))
		}
		if m.feedbackErr != "" {
			parts = append(parts, "", ErrorStyle.Copy().Width(innerW).Render(m.feedbackErr))
		}

		return m.renderCenteredCard(
			feedbackCardWidth,
			"Feedback · "+m.feedbackCat.Label(),
			InfoStyle.Render("Step 2/3"),
			strings.Join(parts, "\n"),
			"[Tab] next · [Space] toggle · [Ctrl+S] continue · [Esc] back",
		)

	// ── Step 3/3: Delivery Channel & Outside-Tor OPSEC Gate ───────
	default:
		innerW := m.cardInnerWidth(feedbackCardWidth)
		summaryTitle := strings.TrimSpace(m.feedbackTitleInput.Value())
		headerLine := lipgloss.NewStyle().Width(innerW).Render(
			InfoStyle.Render("Ready to share: ") + verboseInfoStyle.Render("\""+summaryTitle+"\""),
		)

		var options []string
		var opsecLine string
		if m.feedbackCat == FeedbackSecurity {
			options = []string{
				"  " + verboseInfoStyle.Render("[1] Open pre-filled Email") + "          " + InfoStyle.Render("(mail app, outside Tor)"),
				"  " + verboseInfoStyle.Render("[2] Copy security report safely") + "    " + InfoStyle.Render("(offline · Win+V excluded)"),
				"  " + verboseInfoStyle.Render("[3] Copy "+ContactEmail) + "  " + InfoStyle.Render("(offline · Win+V excluded)"),
			}
			opsecLine = PromptStyle.Copy().Width(innerW).Render("Security reports go privately to " + ContactEmail + " — never public GitHub.")
		} else {
			options = []string{
				"  " + verboseInfoStyle.Render("[1] Open pre-filled GitHub Issue") + "   " + InfoStyle.Render("(browser, outside Tor)"),
				"  " + verboseInfoStyle.Render("[2] Open pre-filled Email") + "          " + InfoStyle.Render("(mail app, outside Tor)"),
				"  " + verboseInfoStyle.Render("[3] Copy formatted report safely") + "   " + InfoStyle.Render("(offline · Win+V excluded)"),
				"  " + verboseInfoStyle.Render("[4] Copy GitHub Issue URL safely") + "   " + InfoStyle.Render("(offline · Win+V excluded)"),
			}
			opsecLine = PromptStyle.Copy().Width(innerW).Render("⚠ Options [1]-[2] leave Tor and use your regular OS network.")
		}

		parts := []string{
			headerLine,
			"",
			strings.Join(options, "\n"),
			"",
			opsecLine,
		}

		footerHint := "[1-4] choose · [Esc] edit draft · [q] menu"
		if m.feedbackCat == FeedbackSecurity {
			footerHint = "[1-3] choose · [Esc] edit draft · [q] menu"
		}

		if m.feedbackConfirmURL != "" {
			confirmText := ErrorStyle.Copy().Width(innerW).Render(
				"⚠ Launch external " + m.feedbackConfirmLabel + " OUTSIDE Tor? Your normal IP/OS network will be used. [y/N]",
			)
			parts = append(parts, "", confirmText)
			footerHint = "[y] launch outside Tor · [n/Esc] cancel"
		} else if m.feedbackStatusMsg != "" {
			parts = append(parts, "", lipgloss.NewStyle().Width(innerW).Render(m.feedbackStatusMsg))
		}

		return m.renderCenteredCard(
			feedbackCardWidth,
			"Feedback · Send ("+m.feedbackCat.Label()+")",
			InfoStyle.Render("Step 3/3"),
			strings.Join(parts, "\n"),
			footerHint,
		)
	}
}
