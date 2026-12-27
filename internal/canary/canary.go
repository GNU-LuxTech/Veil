// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package canary

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	veiltor "github.com/GNU-LuxTech/Veil/internal/tor"
	"github.com/GNU-LuxTech/Veil/internal/vault"
)

var (
	// ErrCanaryMismatch indicates the live veil.exe or embedded tor.exe differs from ~/.veil/canary.sha256.
	ErrCanaryMismatch = errors.New("binary canary mismatch detected")

	// ErrTorTampered indicates the extracted tor.exe on disk does not match the embedded binary hash.
	ErrTorTampered = veiltor.ErrTorTampered

	// Swappable hook for unit tests.
	execPathFunc = os.Executable
)

// Pin stores the locally pinned SHA-256 digests of veil.exe and embedded tor.exe.
type Pin struct {
	VeilSHA256 string `json:"veil_sha256"`
	TorSHA256  string `json:"tor_sha256"`
	PinnedAt   string `json:"pinned_at"`
}

// Report describes the outcome of a startup or CLI canary verification check.
type Report struct {
	ExecPath   string
	VeilSHA256 string
	TorSHA256  string
	PinnedVeil string
	PinnedTor  string
	Status     string // "MATCH", "PINNED_FIRST_RUN", "UPDATED", "UNPINNED", "BURNER_UNPINNED", "MISMATCH"
}

// PinPath returns the path to ~/.veil/canary.sha256 (or test override).
func PinPath() string {
	dir, err := vault.ConfigDir()
	if err != nil {
		return ".veil-canary.sha256"
	}
	return filepath.Join(dir, "canary.sha256")
}

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func currentHashes() (execPath, veilHash, torHash string, err error) {
	execPath, err = execPathFunc()
	if err != nil {
		return "", "", "", fmt.Errorf("failed to resolve executable path: %w", err)
	}
	veilHash, err = sha256File(execPath)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to hash %s: %w", execPath, err)
	}
	torHash = sha256Bytes(veiltor.Binary)
	return execPath, veilHash, torHash, nil
}

func loadPin() (*Pin, error) {
	data, err := os.ReadFile(PinPath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read canary.sha256: %w", err)
	}
	var pin Pin
	if err := json.Unmarshal(data, &pin); err != nil {
		return nil, fmt.Errorf("failed to parse canary.sha256: %w", err)
	}
	return &pin, nil
}

func savePin(veilHash, torHash string) error {
	pin := Pin{
		VeilSHA256: strings.ToLower(veilHash),
		TorSHA256:  strings.ToLower(torHash),
		PinnedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	data, err := json.MarshalIndent(pin, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize canary pin: %w", err)
	}
	return vault.AtomicWriteFile(PinPath(), data, 0600)
}

// CheckStatus performs a read-only comparison of the live executable and embedded tor.exe
// against ~/.veil/canary.sha256 without creating or modifying the pin file.
func CheckStatus() (Report, error) {
	execPath, veilHash, torHash, err := currentHashes()
	if err != nil {
		return Report{}, err
	}
	report := Report{
		ExecPath:   execPath,
		VeilSHA256: veilHash,
		TorSHA256:  torHash,
	}
	pin, err := loadPin()
	if err != nil {
		return report, err
	}
	if pin == nil {
		report.Status = "UNPINNED"
		return report, nil
	}
	report.PinnedVeil = pin.VeilSHA256
	report.PinnedTor = pin.TorSHA256
	if strings.EqualFold(pin.VeilSHA256, veilHash) && strings.EqualFold(pin.TorSHA256, torHash) {
		report.Status = "MATCH"
		return report, nil
	}
	report.Status = "MISMATCH"
	return report, fmt.Errorf("%w: expected veil=%s tor=%s, got veil=%s tor=%s",
		ErrCanaryMismatch, pin.VeilSHA256, pin.TorSHA256, veilHash, torHash)
}

// VerifyOrPin verifies the running binary against ~/.veil/canary.sha256, pins it on first run,
// or updates the pin when update is true. In burner mode no disk file is read or written.
func VerifyOrPin(update, burner bool) (Report, error) {
	execPath, veilHash, torHash, err := currentHashes()
	if err != nil {
		return Report{}, err
	}
	report := Report{
		ExecPath:   execPath,
		VeilSHA256: veilHash,
		TorSHA256:  torHash,
	}
	if burner {
		report.Status = "BURNER_UNPINNED"
		return report, nil
	}
	if update {
		if err := savePin(veilHash, torHash); err != nil {
			return report, err
		}
		report.PinnedVeil = veilHash
		report.PinnedTor = torHash
		report.Status = "UPDATED"
		return report, nil
	}
	pin, err := loadPin()
	if err != nil {
		return report, err
	}
	if pin == nil {
		if err := savePin(veilHash, torHash); err != nil {
			return report, err
		}
		report.PinnedVeil = veilHash
		report.PinnedTor = torHash
		report.Status = "PINNED_FIRST_RUN"
		return report, nil
	}
	report.PinnedVeil = pin.VeilSHA256
	report.PinnedTor = pin.TorSHA256
	if strings.EqualFold(pin.VeilSHA256, veilHash) && strings.EqualFold(pin.TorSHA256, torHash) {
		report.Status = "MATCH"
		return report, nil
	}
	report.Status = "MISMATCH"
	return report, fmt.Errorf("%w: expected veil=%s tor=%s, got veil=%s tor=%s",
		ErrCanaryMismatch, pin.VeilSHA256, pin.TorSHA256, veilHash, torHash)
}

// VerifyExtractedTor verifies that the extracted tor.exe on disk matches the embedded tor.exe SHA-256.
func VerifyExtractedTor(extractedExe string) error {
	return veiltor.VerifyExtracted(extractedExe)
}
