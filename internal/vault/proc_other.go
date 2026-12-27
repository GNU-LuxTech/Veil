// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build !windows

package vault

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// isVeilManagedTorPath reports whether exePath is a Veil-extracted Tor binary strictly
// inside veilDir (never matching Tor Browser or external Tor installations).
func isVeilManagedTorPath(exePath, veilDir string) bool {
	if exePath == "" || veilDir == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(filepath.Clean(exePath)))
	if base != "tor.exe" && base != "tor" {
		return false
	}
	return pathWithinDir(exePath, veilDir)
}

// terminateVeilTorProcesses kills any running tor process whose binary resides strictly
// inside veilDir (best-effort via /proc on Linux).
func terminateVeilTorProcesses(veilDir string) int {
	if veilDir == "" {
		return 0
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	killed := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 1 {
			continue
		}
		exePath, err := os.Readlink(filepath.Join("/proc", entry.Name(), "exe"))
		if err != nil {
			continue
		}
		exePath = strings.TrimSuffix(exePath, " (deleted)")
		if !isVeilManagedTorPath(exePath, veilDir) {
			continue
		}
		if syscall.Kill(pid, syscall.SIGKILL) == nil {
			killed++
		}
	}
	if killed > 0 {
		time.Sleep(150 * time.Millisecond)
	}
	return killed
}
