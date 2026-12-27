// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package diag

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVerboseHubRingBufferCapAndWipe(t *testing.T) {
	origVerbose := IsEnabled()
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}
	os.Stderr = w
	Default.Wipe()
	SetEnabled(true)
	t.Cleanup(func() {
		_ = w.Close()
		_ = r.Close()
		os.Stderr = origStderr
		SetEnabled(origVerbose)
		Default.Wipe()
	})

	// Drain stderr pipe so writes never block when buffer exceeds OS pipe capacity.
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := r.Read(buf); err != nil {
				return
			}
		}
	}()

	const total = MaxLines + 150
	for i := 0; i < total; i++ {
		Debug("event #%d", i)
	}
	Default.IncDummyTx()
	Default.IncDummyTx()
	Default.IncDummyRx()

	entries, dTx, dRx := Default.Snapshot()
	if len(entries) != MaxLines {
		t.Fatalf("len(entries) = %d, want %d", len(entries), MaxLines)
	}
	if dTx != 2 || dRx != 1 {
		t.Fatalf("cover counters = (%d, %d), want (2, 1)", dTx, dRx)
	}

	tsPattern := regexp.MustCompile(`^\d{2}:\d{2}:\d{2} \[DEBUG\]   event #\d+$`)
	firstLine := entries[0].Plain()
	lastLine := entries[len(entries)-1].Plain()
	if !tsPattern.MatchString(firstLine) {
		t.Fatalf("first buffered line has unexpected format: %q", firstLine)
	}
	if !strings.HasSuffix(firstLine, fmt.Sprintf("event #%d", total-MaxLines)) {
		t.Fatalf("oldest retained line = %q, want suffix event #%d", firstLine, total-MaxLines)
	}
	if !strings.HasSuffix(lastLine, fmt.Sprintf("event #%d", total-1)) {
		t.Fatalf("newest retained line = %q, want suffix event #%d", lastLine, total-1)
	}

	Default.Wipe()
	entries, dTx, dRx = Default.Snapshot()
	if len(entries) != 0 || dTx != 0 || dRx != 0 {
		t.Fatalf("expected empty hub after Wipe, got entries=%d tx=%d rx=%d", len(entries), dTx, dRx)
	}
}

func TestVerboseLevelsPaddingAndTags(t *testing.T) {
	origVerbose := IsEnabled()
	Default.Wipe()
	SetEnabled(true)
	t.Cleanup(func() {
		SetEnabled(origVerbose)
		Default.Wipe()
	})

	Info("verbose mode enabled")
	Circuit("#15 [HS_SERVICE_REND]  MyGuard (11112222) → MidRelay (22223333) → RendPoint (33334444)")
	Circuit("+ 2 background Tor circuits (GENERAL: 2) — /circuit all for full list")
	Debug("performing X25519 ECDH key exchange")
	Warn("RX frame rejected: Poly1305 MAC verification failed")

	entries, _, _ := Default.Snapshot()
	out := FormatEntries(entries, 120)
	for _, want := range []string{"[INFO]", "[CIRCUIT]", "[DEBUG]", "[WARN]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %s tag in formatted drawer output:\n%s", want, out)
		}
	}
	// Expect 3 blank separator lines across INFO->CIRCUIT, CIRCUIT->DEBUG, and DEBUG->WARN.
	blankCount := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			blankCount++
		}
	}
	if blankCount < 3 {
		t.Fatalf("expected at least 3 blank separator lines between category transitions, got %d:\n%s", blankCount, out)
	}
}

func TestClearLogsPreservesCountersAndResetsCircuitDedup(t *testing.T) {
	origVerbose := IsEnabled()
	Default.Wipe()
	SetEnabled(true)
	t.Cleanup(func() {
		SetEnabled(origVerbose)
		Default.Wipe()
	})

	Info("entry before clear")
	Default.IncDummyTx()
	Default.IncDummyRx()
	if !Default.MarkCircuitSeen("sig-1") {
		t.Fatalf("expected first MarkCircuitSeen(sig-1) = true")
	}
	if Default.MarkCircuitSeen("sig-1") {
		t.Fatalf("expected duplicate MarkCircuitSeen(sig-1) = false")
	}

	Default.ClearLogs()
	entries, dTx, dRx := Default.Snapshot()
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries after ClearLogs, got %d", len(entries))
	}
	if dTx != 1 || dRx != 1 {
		t.Fatalf("ClearLogs should preserve cover counters, got (%d, %d)", dTx, dRx)
	}
	if !IsEnabled() {
		t.Fatalf("ClearLogs should keep verbose enabled")
	}
	if !Default.MarkCircuitSeen("sig-1") {
		t.Fatalf("expected MarkCircuitSeen(sig-1) = true again after ClearLogs")
	}
}
