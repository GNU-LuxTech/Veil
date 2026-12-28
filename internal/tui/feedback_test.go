// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestFeedbackURLAllowlistAndEncoding(t *testing.T) {
	bugURL := buildGitHubIssueURL(FeedbackBug, "Menu glitch", "Steps to reproduce", true)
	if !strings.HasPrefix(bugURL, GitHubIssuesNewURL+"?") || !strings.Contains(bugURL, "labels=bug") {
		t.Fatalf("unexpected bug GitHub URL: %q", bugURL)
	}
	if err := validateFeedbackURL(bugURL); err != nil {
		t.Fatalf("valid bug GitHub URL rejected: %v", err)
	}

	featURL := buildGitHubIssueURL(FeedbackFeature, "New shortcut", "Details here", false)
	if !strings.Contains(featURL, "labels=enhancement") || strings.Contains(featURL, "System+Info") {
		t.Fatalf("unexpected feature GitHub URL: %q", featURL)
	}

	// Security reports must NEVER produce a public GitHub Issue URL.
	if secURL := buildGitHubIssueURL(FeedbackSecurity, "Key leak", "Private details", true); secURL != "" {
		t.Fatalf("expected empty GitHub URL for FeedbackSecurity, got %q", secURL)
	}

	mailURL := buildMailtoURL(FeedbackSecurity, "Auth bug", "Repro steps", true)
	if !strings.HasPrefix(mailURL, "mailto:"+ContactEmail+"?") {
		t.Fatalf("unexpected mailto URL: %q", mailURL)
	}
	if strings.Contains(mailURL, "+") || strings.Contains(mailURL, "%23%23%23") || !strings.Contains(mailURL, "System%20Info") {
		t.Fatalf("mailto URL should be clean plain text with %%20 spaces and System Info heading: %q", mailURL)
	}
	if err := validateFeedbackURL(mailURL); err != nil {
		t.Fatalf("valid mailto URL rejected: %v", err)
	}

	for _, bad := range []string{
		"",
		"https://evil.example/issues/new?title=hi",
		"mailto:attacker@evil.example?subject=hi",
		"javascript:alert(1)",
		"file:///C:/Windows/System32/cmd.exe",
		GitHubIssuesNewURL + "?title=ok\r\nSet-Cookie: bad",
	} {
		if err := validateFeedbackURL(bad); err == nil {
			t.Fatalf("expected validateFeedbackURL to block %q", bad)
		}
	}
}

func TestFeedbackWizardBugFlowOPSECGateAndSafeCopy(t *testing.T) {
	var opened []string
	var copied []string
	prevOpen := openExternalURLFunc
	prevCopy := copyClipboardFunc
	openExternalURLFunc = func(rawURL string) error {
		if err := validateFeedbackURL(rawURL); err != nil {
			return err
		}
		opened = append(opened, rawURL)
		return nil
	}
	copyClipboardFunc = func(text string) error {
		copied = append(copied, text)
		return nil
	}
	t.Cleanup(func() {
		openExternalURLFunc = prevOpen
		copyClipboardFunc = prevCopy
	})

	m := initialModel(map[string]vault.Contact{}, false)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// Open Feedback from Main Menu.
	found := false
	for idx, item := range m.list.Items() {
		if mi, ok := item.(menuItem); ok && mi == "Feedback" {
			m.list.Select(idx)
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Feedback item missing from Main Menu")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.state != StateFeedback || m.feedbackStep != 0 {
		t.Fatalf("expected StateFeedback step 0, got state=%v step=%d", m.state, m.feedbackStep)
	}

	// Step 1/3 -> Enter advances to Step 2/3 (Bug Report).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.feedbackStep != 1 {
		t.Fatalf("expected feedbackStep=1, got %d", m.feedbackStep)
	}

	// Empty title validation blocks advancing via Ctrl+S.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = updated.(uiModel)
	if m.feedbackStep != 1 || m.feedbackErr == "" {
		t.Fatalf("expected validation error on empty title, got step=%d err=%q", m.feedbackStep, m.feedbackErr)
	}

	// Fill Title and Details, toggle system info off & back on via real Windows Spacebar (KeyRunes{' '}).
	m.feedbackTitleInput.SetValue("Spacebar toggle test")
	m.feedbackBodyInput.SetValue("Detailed bug notes here.")
	m.setFeedbackDraftFocus(2)
	draftView := m.View()
	if !strings.Contains(draftView, "Allow basic system info (OS/Go)") || !strings.Contains(draftView, "Adds only:") {
		t.Fatalf("expected clear system info label and transparent preview when focused:\n%s", draftView)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(uiModel)
	if m.feedbackIncludeEnv {
		t.Fatalf("expected Spacebar to toggle feedbackIncludeEnv=false")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(uiModel)
	if !m.feedbackIncludeEnv {
		t.Fatalf("expected second Spacebar to restore feedbackIncludeEnv=true")
	}

	// Tab to Continue button (focus 3) and press Enter -> Step 3/3.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.feedbackStep != 2 {
		t.Fatalf("expected feedbackStep=2 after Continue, got %d", m.feedbackStep)
	}

	// Verify exact row budgets across viewports on Step 3/3 (and Steps 0-1).
	for _, size := range [][2]int{{80, 24}, {100, 28}, {120, 34}} {
		w, h := size[0], size[1]
		updated, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		m = updated.(uiModel)
		for _, step := range []int{0, 1, 2} {
			m.feedbackStep = step
			view := m.View()
			if rows := strings.Count(view, "\n") + 1; rows != h {
				t.Fatalf("StateFeedback step=%d (%dx%d) rendered %d rows, want exact %d", step, w, h, rows, h)
			}
		}
	}
	m.feedbackStep = 2

	// Press '1' (Open pre-filled GitHub Issue): must NOT open immediately — shows outside-Tor gate!
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = updated.(uiModel)
	if len(opened) != 0 || m.feedbackConfirmURL == "" {
		t.Fatalf("expected outside-Tor confirmation gate before launching browser; opened=%v confirm=%q", opened, m.feedbackConfirmURL)
	}
	if !strings.Contains(m.View(), "OUTSIDE Tor") {
		t.Fatalf("expected OUTSIDE Tor warning in confirmation view:\n%s", m.View())
	}

	// Press 'n' -> cancels cleanly without leaving Tor.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated.(uiModel)
	if len(opened) != 0 || m.feedbackConfirmURL != "" {
		t.Fatalf("expected 'n' to cancel external launch")
	}

	// Press '1' then 'y' -> launches allowlisted GitHub Issue URL.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = updated.(uiModel)
	if len(opened) != 1 || !strings.HasPrefix(opened[0], GitHubIssuesNewURL+"?") {
		t.Fatalf("expected 1 allowlisted GitHub Issue launch, got %v", opened)
	}

	// Press '3' -> copies full Markdown report safely offline.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	m = updated.(uiModel)
	if len(copied) != 1 || !strings.Contains(copied[0], "Spacebar toggle test") || !strings.Contains(copied[0], "OS/Arch:") {
		t.Fatalf("expected formatted report copied safely, got %v", copied)
	}
	if !strings.Contains(m.feedbackStatusMsg, "Win+V") {
		t.Fatalf("expected Win+V confirmation in status msg, got %q", m.feedbackStatusMsg)
	}
}

func TestFeedbackWizardSecurityNoticeBlocksPublicGitHub(t *testing.T) {
	var opened []string
	var copied []string
	prevOpen := openExternalURLFunc
	prevCopy := copyClipboardFunc
	openExternalURLFunc = func(rawURL string) error {
		opened = append(opened, rawURL)
		return nil
	}
	copyClipboardFunc = func(text string) error {
		copied = append(copied, text)
		return nil
	}
	t.Cleanup(func() {
		openExternalURLFunc = prevOpen
		copyClipboardFunc = prevCopy
	})

	m := initialModel(map[string]vault.Contact{}, false)
	m.state = StateFeedback
	m.resetFeedbackWizard()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)

	// Pick [3] Security Notice -> Enter -> fill title -> Ctrl+S -> Step 3/3.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	m.feedbackTitleInput.SetValue("Handshake edge case")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = updated.(uiModel)

	view := m.View()
	if strings.Contains(view, "Open pre-filled GitHub Issue") {
		t.Fatalf("Security Notice must NOT expose public GitHub Issue option:\n%s", view)
	}
	if !strings.Contains(view, ContactEmail) {
		t.Fatalf("Security Notice must route privately to %s:\n%s", ContactEmail, view)
	}

	// [1] -> [y] opens mailto: (never GitHub); [3] copies email safely; [4] is no-op.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = updated.(uiModel)
	if len(opened) != 1 || !strings.HasPrefix(opened[0], "mailto:"+ContactEmail+"?") {
		t.Fatalf("expected mailto launch for Security Notice, got %v", opened)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	m = updated.(uiModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'4'}})
	m = updated.(uiModel)
	if len(copied) != 1 || copied[0] != ContactEmail {
		t.Fatalf("expected only ContactEmail copied and key '4' ignored, got %v", copied)
	}
}

func TestChatFeedbackSlashCommand(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(uiModel)

	m.textarea.SetValue("/feedback")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)

	chatLog := strings.Join(m.messages, "\n")
	for _, want := range []string{GitHubIssuesURL, ContactEmail, "zero central servers", "Main Menu"} {
		if !strings.Contains(chatLog, want) {
			t.Fatalf("/feedback output missing %q:\n%s", want, chatLog)
		}
	}
}
