// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package canary

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	veiltor "github.com/GNU-LuxTech/Veil/internal/tor"
	"github.com/GNU-LuxTech/Veil/internal/vault"
)

func withTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(vault.SetDirOverrideForTest(dir))
	return dir
}

func withFakeExecutable(t *testing.T, content []byte) string {
	t.Helper()
	execDir := t.TempDir()
	execPath := filepath.Join(execDir, "fake-veil.exe")
	if err := os.WriteFile(execPath, content, 0700); err != nil {
		t.Fatalf("write fake exec failed: %v", err)
	}
	prev := execPathFunc
	execPathFunc = func() (string, error) { return execPath, nil }
	t.Cleanup(func() { execPathFunc = prev })
	return execPath
}

func TestCanaryPinMatchMismatchAndUpdate(t *testing.T) {
	withTempDir(t)
	execPath := withFakeExecutable(t, []byte("veil-binary-v1"))

	// Read-only check before pin exists must report UNPINNED and write nothing.
	report, err := CheckStatus()
	if err != nil || report.Status != "UNPINNED" {
		t.Fatalf("CheckStatus unpinned = (%+v, %v), want UNPINNED/nil", report, err)
	}
	if _, statErr := os.Stat(PinPath()); !os.IsNotExist(statErr) {
		t.Fatalf("CheckStatus should not create canary.sha256")
	}

	// First run creates TOFU pin.
	report, err = VerifyOrPin(false, false)
	if err != nil || report.Status != "PINNED_FIRST_RUN" {
		t.Fatalf("first VerifyOrPin = (%+v, %v), want PINNED_FIRST_RUN/nil", report, err)
	}

	// Subsequent identical run matches.
	report, err = VerifyOrPin(false, false)
	if err != nil || report.Status != "MATCH" {
		t.Fatalf("second VerifyOrPin = (%+v, %v), want MATCH/nil", report, err)
	}
	report, err = CheckStatus()
	if err != nil || report.Status != "MATCH" {
		t.Fatalf("CheckStatus match = (%+v, %v), want MATCH/nil", report, err)
	}

	// Tampered binary must fail loudly with ErrCanaryMismatch.
	if err := os.WriteFile(execPath, []byte("veil-binary-TAMPERED"), 0700); err != nil {
		t.Fatalf("overwrite fake exec failed: %v", err)
	}
	report, err = VerifyOrPin(false, false)
	if !errors.Is(err, ErrCanaryMismatch) || report.Status != "MISMATCH" {
		t.Fatalf("expected ErrCanaryMismatch, got (%+v, %v)", report, err)
	}
	report, err = CheckStatus()
	if !errors.Is(err, ErrCanaryMismatch) || report.Status != "MISMATCH" {
		t.Fatalf("CheckStatus expected ErrCanaryMismatch, got (%+v, %v)", report, err)
	}

	// Explicit --canary-update re-pins the new binary.
	report, err = VerifyOrPin(true, false)
	if err != nil || report.Status != "UPDATED" {
		t.Fatalf("canary update failed: (%+v, %v)", report, err)
	}
	report, err = VerifyOrPin(false, false)
	if err != nil || report.Status != "MATCH" {
		t.Fatalf("expected MATCH after update, got (%+v, %v)", report, err)
	}
}

func TestCanaryBurnerModeZeroDiskWrites(t *testing.T) {
	dir := withTempDir(t)
	withFakeExecutable(t, []byte("burner-bin"))

	report, err := VerifyOrPin(false, true)
	if err != nil || report.Status != "BURNER_UNPINNED" {
		t.Fatalf("unexpected burner canary result: (%+v, %v)", report, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("burner canary wrote files to disk: %v", entries)
	}
}

func TestVerifyExtractedTor(t *testing.T) {
	dir := t.TempDir()
	torPath := filepath.Join(dir, "tor.exe")

	if err := os.WriteFile(torPath, veiltor.Binary, 0700); err != nil {
		t.Fatalf("write tor.exe failed: %v", err)
	}
	if err := VerifyExtractedTor(torPath); err != nil {
		t.Fatalf("expected embedded tor.exe to verify cleanly, got %v", err)
	}

	corrupt := append([]byte(nil), veiltor.Binary[:64]...)
	corrupt[0] ^= 0xFF
	if err := os.WriteFile(torPath, corrupt, 0700); err != nil {
		t.Fatalf("write tampered tor.exe failed: %v", err)
	}
	if err := VerifyExtractedTor(torPath); !errors.Is(err, ErrTorTampered) {
		t.Fatalf("expected ErrTorTampered, got %v", err)
	}
}
