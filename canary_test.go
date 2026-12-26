package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func withFakeExecutable(t *testing.T, content []byte) string {
	t.Helper()
	execDir := t.TempDir()
	execPath := filepath.Join(execDir, "fake-veil.exe")
	if err := os.WriteFile(execPath, content, 0700); err != nil {
		t.Fatalf("write fake exec failed: %v", err)
	}
	prev := canaryExecPathFunc
	canaryExecPathFunc = func() (string, error) { return execPath, nil }
	t.Cleanup(func() { canaryExecPathFunc = prev })
	return execPath
}

func TestCanaryPinMatchMismatchAndUpdate(t *testing.T) {
	withTempVeilDir(t)
	execPath := withFakeExecutable(t, []byte("veil-binary-v1"))

	// Read-only check before pin exists must report UNPINNED and write nothing.
	report, err := checkCanaryStatus()
	if err != nil || report.Status != "UNPINNED" {
		t.Fatalf("checkCanaryStatus unpinned = (%+v, %v), want UNPINNED/nil", report, err)
	}
	if _, statErr := os.Stat(canaryPinPath()); !os.IsNotExist(statErr) {
		t.Fatalf("checkCanaryStatus should not create canary.sha256")
	}

	// First run creates TOFU pin.
	report, err = verifyOrPinCanary(false, false)
	if err != nil || report.Status != "PINNED_FIRST_RUN" {
		t.Fatalf("first verifyOrPinCanary = (%+v, %v), want PINNED_FIRST_RUN/nil", report, err)
	}

	// Subsequent identical run matches.
	report, err = verifyOrPinCanary(false, false)
	if err != nil || report.Status != "MATCH" {
		t.Fatalf("second verifyOrPinCanary = (%+v, %v), want MATCH/nil", report, err)
	}
	report, err = checkCanaryStatus()
	if err != nil || report.Status != "MATCH" {
		t.Fatalf("checkCanaryStatus match = (%+v, %v), want MATCH/nil", report, err)
	}

	// Tampered binary must fail loudly with ErrCanaryMismatch.
	if err := os.WriteFile(execPath, []byte("veil-binary-TAMPERED"), 0700); err != nil {
		t.Fatalf("overwrite fake exec failed: %v", err)
	}
	report, err = verifyOrPinCanary(false, false)
	if !errors.Is(err, ErrCanaryMismatch) || report.Status != "MISMATCH" {
		t.Fatalf("expected ErrCanaryMismatch, got (%+v, %v)", report, err)
	}
	report, err = checkCanaryStatus()
	if !errors.Is(err, ErrCanaryMismatch) || report.Status != "MISMATCH" {
		t.Fatalf("checkCanaryStatus expected ErrCanaryMismatch, got (%+v, %v)", report, err)
	}

	// Explicit --canary-update re-pins the new binary.
	report, err = verifyOrPinCanary(true, false)
	if err != nil || report.Status != "UPDATED" {
		t.Fatalf("canary update failed: (%+v, %v)", report, err)
	}
	report, err = verifyOrPinCanary(false, false)
	if err != nil || report.Status != "MATCH" {
		t.Fatalf("expected MATCH after update, got (%+v, %v)", report, err)
	}
}

func TestCanaryBurnerModeZeroDiskWrites(t *testing.T) {
	dir := withTempVeilDir(t)
	withFakeExecutable(t, []byte("burner-bin"))

	report, err := verifyOrPinCanary(false, true)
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

	if err := os.WriteFile(torPath, torBinary, 0700); err != nil {
		t.Fatalf("write tor.exe failed: %v", err)
	}
	if err := verifyExtractedTor(torPath); err != nil {
		t.Fatalf("expected embedded tor.exe to verify cleanly, got %v", err)
	}

	corrupt := append([]byte(nil), torBinary[:64]...)
	corrupt[0] ^= 0xFF
	if err := os.WriteFile(torPath, corrupt, 0700); err != nil {
		t.Fatalf("write tampered tor.exe failed: %v", err)
	}
	if err := verifyExtractedTor(torPath); !errors.Is(err, ErrTorTampered) {
		t.Fatalf("expected ErrTorTampered, got %v", err)
	}
}
