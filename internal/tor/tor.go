// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/vault"
	binetor "github.com/cretz/bine/tor"
)

// ErrTorTampered indicates the extracted tor.exe on disk does not match the embedded Binary hash.
var ErrTorTampered = errors.New("extracted tor.exe integrity check failed")

// DataDir returns the Tor daemon data directory for the listener or connector role.
func DataDir(isListener bool) string {
	suffix := "connect"
	if isListener {
		suffix = "listen"
	}
	dir, err := vault.ConfigDir()
	if err != nil {
		return ".veil-tor-data-" + suffix
	}
	return filepath.Join(dir, "tor-"+suffix)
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

// VerifyExtracted verifies that the extracted tor.exe on disk matches the embedded Binary SHA-256.
func VerifyExtracted(extractedExe string) error {
	expected := sha256Bytes(Binary)
	actual, err := sha256File(extractedExe)
	if err != nil {
		return fmt.Errorf("%w: unable to hash %s: %v", ErrTorTampered, extractedExe, err)
	}
	if !strings.EqualFold(expected, actual) {
		return fmt.Errorf("%w: %s hash %s does not match embedded tor.exe hash %s", ErrTorTampered, extractedExe, actual, expected)
	}
	return nil
}

// Extract ensures tor.exe is extracted into the role's data directory and verifies its SHA-256 hash.
func Extract(isListener bool) (string, error) {
	dataDir := DataDir(isListener)
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create Tor data directory: %w", err)
	}
	exePath := filepath.Join(dataDir, "tor.exe")
	if _, err := os.Stat(exePath); os.IsNotExist(err) {
		if err := os.WriteFile(exePath, Binary, 0700); err != nil {
			return "", fmt.Errorf("failed to extract tor.exe: %w", err)
		}
	}
	if err := VerifyExtracted(exePath); err != nil {
		return "", err
	}
	return exePath, nil
}

// StopForPanic shuts down Tor and forces process cancellation + wait so Windows releases
// handles on tor.exe, lock, state, and tor.log before shredding ~/.veil/.
func StopForPanic(t *binetor.Tor) {
	if t == nil {
		return
	}
	procCancel := t.ProcessCancelFunc
	proc := t.Process
	_ = t.Close()
	if procCancel != nil {
		procCancel()
	}
	if proc != nil {
		done := make(chan struct{})
		go func() {
			_ = proc.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}
