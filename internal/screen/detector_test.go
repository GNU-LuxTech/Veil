// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package screen

import (
	"reflect"
	"testing"
)

func TestMatchCaptureProcessesDeduplicatesAndIncludesOverlays(t *testing.T) {
	running := []string{
		"explorer.exe",
		"svchost.exe",
		"Discord.exe",
		"Discord.exe",
		"Discord.exe",
		"GameBar.exe",
		"GameBarFTServer.exe",
		"nvcontainer.exe",
		"NVIDIA Overlay.exe",
		"obs64.exe",
		"AnyDesk.exe",
		"powershell.exe",
	}

	got := MatchCaptureProcesses(running)
	want := []string{"AnyDesk", "Discord", "NVIDIA Overlay", "OBS Studio", "Xbox Game Bar"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MatchCaptureProcesses() = %v, want %v", got, want)
	}
}

func TestMatchCaptureProcessesReturnsNilWhenClean(t *testing.T) {
	running := []string{"explorer.exe", "powershell.exe", "veil.exe", "tor.exe"}
	if got := MatchCaptureProcesses(running); got != nil {
		t.Fatalf("expected nil when no capture tools match, got %v", got)
	}
}

func TestDetectCaptureAppsDoesNotPanic(t *testing.T) {
	// Smoke-test live OS snapshot on Windows (or clean nil stub on non-Windows).
	_ = DetectCaptureApps()
}
