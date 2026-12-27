// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestSupportMainMenuViewerAndCopyHotkeys(t *testing.T) {
	var copied []string
	prev := copyClipboardFunc
	copyClipboardFunc = func(text string) error {
		copied = append(copied, text)
		return nil
	}
	t.Cleanup(func() { copyClipboardFunc = prev })

	for _, burner := range []bool{false, true} {
		copied = nil
		m := initialModel(map[string]vault.Contact{}, burner)
		updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
		m = updated.(uiModel)

		// Find and select "Support Veil" from Main Menu.
		found := false
		for idx, item := range m.list.Items() {
			if mi, ok := item.(menuItem); ok && mi == "Support Veil" {
				m.list.Select(idx)
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("Support Veil menu item missing (burner=%v)", burner)
		}

		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m = updated.(uiModel)
		if m.state != StateSupport {
			t.Fatalf("expected StateSupport, got %v", m.state)
		}

		view := m.View()
		if !strings.Contains(view, "Support Veil") || !strings.Contains(view, GitHubSponsorsURL) {
			t.Fatalf("StateSupport missing title or GitHub Sponsors URL:\n%s", view)
		}
		if rows := strings.Count(view, "\n") + 1; rows != 28 {
			t.Fatalf("StateSupport rendered %d rows, want exact 28", rows)
		}

		// Keys 1-4 safely copy GitHub Sponsors, XMR, BTC, and Lightning addresses.
		want := []struct {
			key   rune
			value string
		}{
			{'1', GitHubSponsorsURL},
			{'2', MoneroAddress},
			{'3', BitcoinAddress},
			{'4', LightningAddress},
		}
		for i, tc := range want {
			updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{tc.key}})
			m = updated.(uiModel)
			if len(copied) != i+1 || copied[i] != tc.value {
				t.Fatalf("key %q copied %v, want %q", tc.key, copied, tc.value)
			}
			if !strings.Contains(m.supportStatusMsg, "Win+V") {
				t.Fatalf("expected Win+V confirmation in supportStatusMsg after key %q, got %q", tc.key, m.supportStatusMsg)
			}
		}

		// Esc returns cleanly to Main Menu and clears transient copy status.
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = updated.(uiModel)
		if m.state != StateMainMenu || m.supportStatusMsg != "" {
			t.Fatalf("expected StateMainMenu with cleared supportStatusMsg, got state=%v msg=%q", m.state, m.supportStatusMsg)
		}
	}
}

func TestChatSupportSlashCommand(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(uiModel)

	m.textarea.SetValue("/support")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)

	chatLog := strings.Join(m.messages, "\n")
	for _, want := range []string{GitHubSponsorsURL, MoneroAddress, BitcoinAddress, LightningAddress} {
		if !strings.Contains(chatLog, want) {
			t.Fatalf("/support output missing %q:\n%s", want, chatLog)
		}
	}
}
