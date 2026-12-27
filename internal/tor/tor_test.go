// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/cretz/bine/control"
)

func TestVerifyExtractedTor(t *testing.T) {
	dir := t.TempDir()
	torPath := filepath.Join(dir, "tor.exe")

	if err := os.WriteFile(torPath, Binary, 0700); err != nil {
		t.Fatalf("write tor.exe failed: %v", err)
	}
	if err := VerifyExtracted(torPath); err != nil {
		t.Fatalf("expected embedded tor.exe to verify cleanly, got %v", err)
	}

	corrupt := append([]byte(nil), Binary[:64]...)
	corrupt[0] ^= 0xFF
	if err := os.WriteFile(torPath, corrupt, 0700); err != nil {
		t.Fatalf("write tampered tor.exe failed: %v", err)
	}
	if err := VerifyExtracted(torPath); !errors.Is(err, ErrTorTampered) {
		t.Fatalf("expected ErrTorTampered, got %v", err)
	}
}

func TestParseCircuitStatusFilteringDedupAndAll(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(false)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	raw := "12 LAUNCHED $AAAA111122223333~init BUILD_FLAGS=NEED_CAPACITY PURPOSE=GENERAL\n" +
		"13 BUILT $1111222233334444~MyGuard,$4444555566667777~BgMid,$88889999AAAABBBB~BgExit PURPOSE=GENERAL\n" +
		"14 BUILT $1111222233334444~MyGuard,$CCCCDDDDEEEEFFFF~HsMid,$9999888877776666~HsDir PURPOSE=HS_SERVICE_HSDIR\n" +
		"15 BUILT $1111222233334444~MyGuard,$2222333344445555~MidRelay,$3333444455556666~RendPoint BUILD_FLAGS=IS_INTERNAL PURPOSE=HS_SERVICE_REND\n"

	// Default filtered view shows only the active HS_SERVICE_REND in compact 1-line format + 1-line background summary.
	parsed := ParseCircuitStatus(raw, false, false)
	joined := strings.Join(parsed, "\n")
	if !strings.Contains(joined, "#15 [HS_SERVICE_REND]  MyGuard (11112222) → MidRelay (22223333) → RendPoint (33334444)") {
		t.Fatalf("expected compact 1-line rendezvous circuit, got:\n%s", joined)
	}
	if !strings.Contains(joined, "+ 2 background Tor circuits (GENERAL: 1, HS_SERVICE_HSDIR: 1)") {
		t.Fatalf("expected background circuit summary line, got:\n%s", joined)
	}
	if strings.Contains(joined, "#13 [GENERAL]") || strings.Contains(joined, "#14 [HS_SERVICE_HSDIR]") {
		t.Fatalf("expected background circuits filtered out of default view:\n%s", joined)
	}
	if !strings.Contains(joined, "peer's circuit is not visible") {
		t.Fatalf("expected privacy note in parsed circuit status")
	}

	// showAll = true (/circuit all) lists every built circuit in compact 1-line format.
	allParsed := ParseCircuitStatus(raw, false, true)
	allJoined := strings.Join(allParsed, "\n")
	for _, want := range []string{"#13 [GENERAL]", "#14 [HS_SERVICE_HSDIR]", "#15 [HS_SERVICE_REND]"} {
		if !strings.Contains(allJoined, want) {
			t.Fatalf("expected %s in /circuit all output:\n%s", want, allJoined)
		}
	}

	// Early bootstrap fallback (only GENERAL circuits) shows 1 GENERAL circuit + background count.
	bootRaw := "10 BUILT $1111222233334444~MyGuard,$2222333344445555~MidA,$3333444455556666~ExitA PURPOSE=GENERAL\n" +
		"11 BUILT $1111222233334444~MyGuard,$4444555566667777~MidB,$5555666677778888~ExitB PURPOSE=GENERAL\n"
	bootParsed := ParseCircuitStatus(bootRaw, false, false)
	bootJoined := strings.Join(bootParsed, "\n")
	if !strings.Contains(bootJoined, "#10 [GENERAL]") || strings.Contains(bootJoined, "#11 [GENERAL]") {
		t.Fatalf("expected single GENERAL fallback circuit during early boot:\n%s", bootJoined)
	}

	// Dedup mode logs circuit #15 once, then suppresses identical repeats until wiped or forceAll.
	firstDedup := ParseCircuitStatus(raw, true, false)
	if len(firstDedup) == 0 {
		t.Fatalf("expected first dedup parse to return circuit #15")
	}
	secondDedup := ParseCircuitStatus(raw, true, false)
	if len(secondDedup) != 0 {
		t.Fatalf("expected second dedup parse to skip already-seen circuit #15, got %v", secondDedup)
	}
	diag.Default.Wipe()
	afterWipe := ParseCircuitStatus(raw, true, false)
	if len(afterWipe) == 0 {
		t.Fatalf("expected circuit #15 logged again after diag.Default.Wipe()")
	}

	empty := ParseCircuitStatus("9 EXTENDED $AAAA~guard PURPOSE=GENERAL\n", false, false)
	if len(empty) != 1 || !strings.Contains(empty[0], "no BUILT Tor circuits yet") {
		t.Fatalf("expected explicit empty-circuit status, got %v", empty)
	}
}

type mockControlGetter struct {
	requestedKeys []string
	values        map[string]string
}

func (m *mockControlGetter) GetInfo(keys ...string) ([]*control.KeyVal, error) {
	m.requestedKeys = append(m.requestedKeys, keys...)
	out := make([]*control.KeyVal, 0, len(keys))
	for _, k := range keys {
		if v, ok := m.values[k]; ok {
			out = append(out, &control.KeyVal{Key: k, Val: v})
		}
	}
	return out, nil
}

func TestQueryCircuitLinesOmitsApparentIP(t *testing.T) {
	mock := &mockControlGetter{
		values: map[string]string{
			"address": "203.0.113.42",
			"circuit-status": "15 BUILT $1111222233334444~MyGuard,$2222333344445555~MidRelay,$3333444455556666~RendPoint PURPOSE=HS_SERVICE_REND\n",
		},
	}

	for _, showAll := range []bool{false, true} {
		mock.requestedKeys = nil
		lines, errLine := queryCircuitLinesFrom(mock, false, showAll)
		if errLine != "" {
			t.Fatalf("showAll=%v returned unexpected error line: %q", showAll, errLine)
		}
		for _, k := range mock.requestedKeys {
			if k == "address" {
				t.Fatalf("showAll=%v queried GetInfo(\"address\") unexpectedly", showAll)
			}
		}
		joined := strings.Join(lines, "\n")
		if strings.Contains(joined, "apparent IP") || strings.Contains(joined, "203.0.113.42") {
			t.Fatalf("showAll=%v leaked apparent IP in output:\n%s", showAll, joined)
		}
		if !strings.Contains(joined, "#15 [HS_SERVICE_REND]") {
			t.Fatalf("showAll=%v missing expected circuit hop output:\n%s", showAll, joined)
		}
	}
}
