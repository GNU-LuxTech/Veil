// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestShouldShowSplashFlagRouting(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want bool
	}{
		{name: "plain interactive launch", cfg: Config{}, want: true},
		{name: "burner interactive launch", cfg: Config{BurnerMode: true}, want: true},
		{name: "verbose interactive launch", cfg: Config{Verbose: true}, want: true},
		{name: "auto-accept interactive launch", cfg: Config{AutoAccept: true}, want: true},
		{name: "quiet suppresses splash", cfg: Config{Quiet: true}, want: false},
		{name: "listen bypasses splash", cfg: Config{Listen: true}, want: false},
		{name: "room bypasses splash", cfg: Config{RoomMode: true}, want: false},
		{name: "connect bypasses splash", cfg: Config{Connect: "example.onion"}, want: false},
		{name: "change-passphrase bypasses splash", cfg: Config{ChangePass: true}, want: false},
		{name: "burner with listen bypasses splash", cfg: Config{BurnerMode: true, Listen: true}, want: false},
		{name: "burner with quiet suppresses splash", cfg: Config{BurnerMode: true, Quiet: true}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldShowSplash(tc.cfg); got != tc.want {
				t.Fatalf("shouldShowSplash(%+v) = %v, want %v", tc.cfg, got, tc.want)
			}
		})
	}
}

func TestSplashStandbyPulseAndCleanKeyConsumption(t *testing.T) {
	// Case 1: Dismissing splash with a typed rune transitions cleanly to StateEnterPassphrase
	// without leaking the key into passphraseInput.
	m := initialModel(map[string]vault.Contact{}, false)
	m.state = StateSplash
	m.nextState = StateEnterPassphrase

	if cmd := m.Init(); cmd == nil {
		t.Fatalf("expected non-nil pulse tick command from StateSplash Init()")
	}

	// Window resize must not dismiss standby splash.
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(uiModel)
	if m.state != StateSplash {
		t.Fatalf("WindowSizeMsg dismissed StateSplash unexpectedly: got %v", m.state)
	}

	// Pulse tick toggles brightness while remaining on StateSplash and re-arming the timer.
	if !m.splashPulseOn {
		t.Fatalf("expected splashPulseOn=true initially")
	}
	updated, cmd := m.Update(splashPulseTickMsg{})
	m = updated.(uiModel)
	if m.state != StateSplash || m.splashPulseOn || cmd == nil {
		t.Fatalf("expected splash to stay active with pulse=false and re-armed tick; got state=%v pulse=%v cmdNil=%v", m.state, m.splashPulseOn, cmd == nil)
	}
	updated, cmd = m.Update(splashPulseTickMsg{})
	m = updated.(uiModel)
	if m.state != StateSplash || !m.splashPulseOn || cmd == nil {
		t.Fatalf("expected second pulse tick to restore pulse=true; got state=%v pulse=%v cmdNil=%v", m.state, m.splashPulseOn, cmd == nil)
	}

	// Pressing a letter key transitions to StateEnterPassphrase and consumes the key cleanly.
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = updated.(uiModel)
	if m.state != StateEnterPassphrase {
		t.Fatalf("expected StateEnterPassphrase after dismiss key, got %v", m.state)
	}
	if m.passphraseInput.Value() != "" {
		t.Fatalf("dismiss key leaked into passphraseInput: got %q", m.passphraseInput.Value())
	}
	if cmd == nil {
		t.Fatalf("expected textinput.Blink cmd on entering StateEnterPassphrase")
	}

	// Any stale in-flight pulse tick after leaving StateSplash must stop scheduling new ticks.
	updated, cmd = m.Update(splashPulseTickMsg{})
	m = updated.(uiModel)
	if m.state != StateEnterPassphrase || cmd != nil {
		t.Fatalf("stale splashPulseTickMsg after leaving splash should be a no-op; state=%v cmdNil=%v", m.state, cmd == nil)
	}

	// Case 2: Pressing Enter on burner splash transitions to StateMainMenu without
	// immediately activating the first menu item ("Host a Chat").
	bm := initialModel(map[string]vault.Contact{}, true)
	bm.state = StateSplash
	bm.nextState = StateMainMenu
	updated, _ = bm.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	bm = updated.(uiModel)
	updated, _ = bm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	bm = updated.(uiModel)
	if bm.state != StateMainMenu {
		t.Fatalf("expected Enter on burner splash to enter StateMainMenu (not activate menu item), got %v", bm.state)
	}

	// Case 3: Ctrl+C on StateSplash exits cleanly rather than starting.
	qm := initialModel(map[string]vault.Contact{}, false)
	qm.state = StateSplash
	qm.nextState = StateEnterPassphrase
	_, quitCmd := qm.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if quitCmd == nil {
		t.Fatalf("expected Ctrl+C on StateSplash to return tea.Quit")
	}
	if _, isQuit := quitCmd().(tea.QuitMsg); !isQuit {
		t.Fatalf("expected tea.QuitMsg from Ctrl+C on StateSplash")
	}
}

func TestSplashRenderLayoutBurnerBadgeAndBottomFooter(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 28}, {120, 34}} {
		w, h := size[0], size[1]
		for _, burner := range []bool{false, true} {
			m := initialModel(map[string]vault.Contact{}, burner)
			m.state = StateSplash
			m.nextState = StateEnterPassphrase
			updated, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			m = updated.(uiModel)

			view := m.View()
			lines := strings.Split(view, "\n")
			if len(lines) != h {
				t.Fatalf("StateSplash (%dx%d burner=%v) rendered %d rows, want exact %d", w, h, burner, len(lines), h)
			}

			// Clean/frameless: must not draw rounded box borders.
			if strings.Contains(view, "╭") || strings.Contains(view, "╰") {
				t.Fatalf("StateSplash (%dx%d) should remain frameless, found box border characters", w, h)
			}

			for _, want := range []string{"Ephemeral • Encrypted • Untraced", "Press any key to start", "GPL-3.0-or-later", "NO WARRANTY"} {
				if !strings.Contains(view, want) {
					t.Fatalf("StateSplash (%dx%d burner=%v) missing %q", w, h, burner, want)
				}
			}

			hasBadge := strings.Contains(view, "BURNER MODE · RAM-ONLY")
			if hasBadge != burner {
				t.Fatalf("StateSplash (%dx%d burner=%v) burner badge present=%v, want %v", w, h, burner, hasBadge, burner)
			}

			// Footer must be pinned near the bottom, well below the prompt line.
			promptLine, footerLine := -1, -1
			for idx, line := range lines {
				if strings.Contains(line, "Press any key to start") {
					promptLine = idx
				}
				if strings.Contains(line, "NO WARRANTY") {
					footerLine = idx
				}
			}
			if promptLine < 0 || footerLine < 0 {
				t.Fatalf("failed to locate prompt (%d) or footer (%d) line", promptLine, footerLine)
			}
			if footerLine <= promptLine+2 {
				t.Fatalf("expected footer (%d) to be bottom-pinned below centered prompt (%d) at height %d", footerLine, promptLine, h)
			}
			if footerLine < h-4 {
				t.Fatalf("expected footer (%d) in bottom rows of %d-row viewport", footerLine, h)
			}
		}
	}
}
