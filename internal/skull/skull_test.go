// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package skull

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPlayNukeWaitsForBarrierRevealsStepsAndClearsOnExit(t *testing.T) {
	var out bytes.Buffer
	events := make(chan string, 8)
	waitDone := make(chan struct{})
	var shredFinished atomic.Bool

	go func() {
		time.Sleep(40 * time.Millisecond)
		events <- "SHREDDED VAULT.KEY"
		events <- "DELETED ~/.veil/ DIRECTORY"
		close(events)
		shredFinished.Store(true)
		close(waitDone)
	}()

	err := Play(context.Background(), Options{
		Writer:         &out,
		GlitchDuration: 60 * time.Millisecond,
		LaughDuration:  220 * time.Millisecond,
		RevealInterval: 10 * time.Millisecond,
		FPS:            30,
		LaughText:      "AHAHA!",
		Banner:         "NUKE COMPLETE — ALL TRACES ERASED",
		InitialStatus:  []string{"WIPED RAM & SESSION KEYS"},
		StatusEvents:   events,
		WaitDone:       waitDone,
		Color:          BoolPtr(false),
		ClearOnExit:    true,
		Center:         true,
		Force:          true,
		Seed:           42,
		Width:          100,
		Height:         34,
	})
	if err != nil {
		t.Fatalf("Play returned unexpected error: %v", err)
	}
	if !shredFinished.Load() {
		t.Fatalf("Play returned before WaitDone barrier closed")
	}

	rendered := out.String()
	for _, want := range []string{
		"[✓] WIPED RAM & SESSION KEYS",
		"[✓] SHREDDED VAULT.KEY",
		"[✓] DELETED ~/.veil/ DIRECTORY",
		"NUKE COMPLETE — ALL TRACES ERASED",
		"AH",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected rendered nuke output to contain %q", want)
		}
	}
	if !strings.HasSuffix(rendered, ansiClearScreenAndScrollback+"\x1b[0m\x1b[?25h") {
		t.Fatalf("expected output to finish with screen/scrollback clear + cursor restore")
	}
}

func TestPlayCanceledContextStillWaitsForShredBarrier(t *testing.T) {
	var out bytes.Buffer
	waitDone := make(chan struct{})
	var shredFinished atomic.Bool

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	go func() {
		time.Sleep(40 * time.Millisecond)
		shredFinished.Store(true)
		close(waitDone)
	}()

	_ = Play(ctx, Options{
		Writer:         &out,
		GlitchDuration: 500 * time.Millisecond,
		LaughDuration:  500 * time.Millisecond,
		WaitDone:       waitDone,
		ClearOnExit:    true,
		Force:          true,
		Color:          BoolPtr(false),
	})

	if !shredFinished.Load() {
		t.Fatalf("canceled Play returned before WaitDone closed — background shred would be cut short")
	}
}

func TestIsAllowedInteractiveShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		for _, allowed := range []string{
			`C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
			`C:\Program Files\PowerShell\7\pwsh.exe`,
			`C:\Windows\System32\cmd.exe`,
			"bash.exe",
		} {
			if !isAllowedInteractiveShell(allowed) {
				t.Fatalf("expected %q to be allowed interactive shell", allowed)
			}
		}
	} else {
		for _, allowed := range []string{"/bin/bash", "zsh", "-zsh", "/usr/bin/fish", "sh"} {
			if !isAllowedInteractiveShell(allowed) {
				t.Fatalf("expected %q to be allowed interactive shell", allowed)
			}
		}
	}

	for _, denied := range []string{
		`C:\Windows\explorer.exe`,
		`C:\Users\dev\AppData\Local\Programs\Microsoft VS Code\Code.exe`,
		"go.exe",
		"skull.test.exe",
		"systemd",
		"",
	} {
		if isAllowedInteractiveShell(denied) {
			t.Fatalf("expected %q to be rejected from interactive shell close allowlist", denied)
		}
	}
}
