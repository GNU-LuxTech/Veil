// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestLicenseFootersAndMainMenuViewer(t *testing.T) {
	for _, burner := range []bool{false, true} {
		m := initialModel(map[string]vault.Contact{}, burner)
		updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
		m = updated.(uiModel)

		// Splash screen displays the subtle GPLv3 no-warranty footer.
		m.state = StateSplash
		if !strings.Contains(m.View(), "NO WARRANTY") || !strings.Contains(m.View(), "GPL-3.0-or-later") {
			t.Fatalf("StateSplash missing GPLv3 notice footer")
		}

		// Main Menu displays the subtle footer and includes the License entry.
		m.state = StateMainMenu
		menuView := m.View()
		if !strings.Contains(menuView, "NO WARRANTY") || !strings.Contains(menuView, "License") {
			t.Fatalf("StateMainMenu (burner=%v) missing License item or footer:\n%s", burner, menuView)
		}

		// Select the "License" menu item by title and press Enter.
		for idx, item := range m.list.Items() {
			if mi, ok := item.(menuItem); ok && mi == "License" {
				m.list.Select(idx)
				break
			}
		}
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m = updated.(uiModel)
		if m.state != StateLicense {
			t.Fatalf("expected StateLicense on selecting License (burner=%v), got %v", burner, m.state)
		}

		view := m.View()
		if !strings.Contains(view, ContactEmail) || !strings.Contains(view, "GPLv3") {
			t.Fatalf("StateLicense missing contact email or GPLv3 notice:\n%s", view)
		}
		if rows := strings.Count(view, "\n") + 1; rows != 28 {
			t.Fatalf("StateLicense rendered %d rows, want exact 28", rows)
		}

		// Scroll down then return to Main Menu with Esc.
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
		m = updated.(uiModel)
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = updated.(uiModel)
		if m.state != StateMainMenu {
			t.Fatalf("expected Esc from StateLicense to return to StateMainMenu, got %v", m.state)
		}
	}
}

func TestChatLicenseSlashCommand(t *testing.T) {
	m := initialModel(map[string]vault.Contact{}, false)
	m.enterChatReset()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(uiModel)

	m.textarea.SetValue("/license")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)

	chatLog := strings.Join(m.messages, "\n")
	for _, want := range []string{ContactEmail, "GPL-3.0-or-later", "NO WARRANTY", "veil --license"} {
		if !strings.Contains(chatLog, want) {
			t.Fatalf("/license output missing %q:\n%s", want, chatLog)
		}
	}
}

func TestWarrantyAndFullLicenseNotices(t *testing.T) {
	full := LicenseFullNotice()
	warranty := WarrantyNotice()
	for _, want := range []string{ContactEmail, "THERE IS NO WARRANTY", "GPLv3 Section 15", "GPLv3 Section 16"} {
		if !strings.Contains(full, want) {
			t.Fatalf("LicenseFullNotice missing %q", want)
		}
		if !strings.Contains(warranty, want) {
			t.Fatalf("WarrantyNotice missing %q", want)
		}
	}
}
