// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package vault

import (
	"crypto/rand"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ShredFile overwrites a regular file's contents with random bytes, then zeros, syncing each pass,
// before removing it from disk. Best-effort on modern journaling/SSD filesystems.
func ShredFile(path string) error {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	size := info.Size()
	if size > 0 {
		// Pass 1: random bytes
		if _, err := f.Seek(0, io.SeekStart); err == nil {
			_, _ = io.CopyN(f, rand.Reader, size)
			_ = f.Sync()
		}
		// Pass 2: zeros
		if _, err := f.Seek(0, io.SeekStart); err == nil {
			buf := make([]byte, 32768)
			remaining := size
			for remaining > 0 {
				chunk := int64(len(buf))
				if remaining < chunk {
					chunk = remaining
				}
				if _, wErr := f.Write(buf[:chunk]); wErr != nil {
					break
				}
				remaining -= chunk
			}
			_ = f.Sync()
		}
	}
	_ = f.Close()
	return os.Remove(path)
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func pathWithinDir(target, dir string) bool {
	t := filepath.Clean(target)
	d := filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		t = strings.ToLower(t)
		d = strings.ToLower(d)
	}
	rel, err := filepath.Rel(d, t)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func resolveSelfExecutable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(exe)
}

func onlySelfExeRemains(dir, selfExe string) bool {
	if selfExe == "" || !pathWithinDir(selfExe, dir) {
		return false
	}
	foundOther := false
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !samePath(path, selfExe) {
			foundOther = true
			return fs.SkipAll
		}
		return nil
	})
	return !foundOther
}

// ShredVeilDir shreds known secret/pin files and Tor session artifacts inside ~/.veil/,
// moves CWD out of ~/.veil/ if needed, and removes the directory tree with brief retries.
// If the running veil.exe itself resides inside ~/.veil/, it skips self-deletion while still
// shredding every data file and Tor subdirectory.
func ShredVeilDir() error {
	return ShredVeilDirWithProgress(nil)
}

// ShredVeilDirWithProgress performs the full ~/.veil/ shred and removal sequence while
// invoking onEvent (when non-nil) immediately after each real artifact category is destroyed.
func ShredVeilDirWithProgress(onEvent func(string)) error {
	emit := func(msg string) {
		if onEvent != nil && msg != "" {
			onEvent(msg)
		}
	}

	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	dir = filepath.Clean(dir)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		emit("NO LOCAL VAULT ON DISK (~/.veil/ ABSENT)")
		return nil
	}

	if cwd, err := os.Getwd(); err == nil && pathWithinDir(cwd, dir) {
		_ = os.Chdir(os.TempDir())
	}

	// Terminate any remaining Veil-owned tor.exe running strictly out of ~/.veil/
	// (e.g. orphaned Tor daemons or a second local test instance) so Windows releases
	// locks on tor.exe, lock, state, and tor.log before shredding.
	if killed := terminateVeilTorProcesses(dir); killed > 0 {
		emit("KILLED VEIL TOR PROCESS")
	}

	selfExe := resolveSelfExecutable()
	selfInside := selfExe != "" && pathWithinDir(selfExe, dir)

	var (
		knownFiles  = map[string]string{} // lowercase basename -> full path
		torFiles    []string
		otherFiles  []string
		hasTorSubdr bool
	)

	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := strings.ToLower(d.Name())
			if name == "tor-listen" || name == "tor-connect" {
				hasTorSubdr = true
			}
			return nil
		}
		if samePath(path, selfExe) {
			return nil
		}
		rel, rErr := filepath.Rel(dir, path)
		if rErr == nil {
			first := strings.ToLower(strings.Split(filepath.ToSlash(rel), "/")[0])
			if first == "tor-listen" || first == "tor-connect" {
				torFiles = append(torFiles, path)
				return nil
			}
		}
		base := strings.ToLower(filepath.Base(path))
		switch base {
		case "vault.key", "identity.key", "contacts.json", "canary.sha256":
			if filepath.Dir(path) == dir {
				knownFiles[base] = path
				return nil
			}
		}
		otherFiles = append(otherFiles, path)
		return nil
	})

	// Shred known high-value vault artifacts in a crisp deterministic order.
	knownOrder := []struct {
		key   string
		label string
	}{
		{"vault.key", "VAULT.KEY"},
		{"identity.key", "IDENTITY.KEY"},
		{"contacts.json", "CONTACTS.JSON"},
		{"canary.sha256", "CANARY.SHA256"},
	}
	for _, item := range knownOrder {
		if path, ok := knownFiles[item.key]; ok {
			if err := ShredFile(path); err == nil {
				emit("SHREDDED " + item.label)
			} else {
				emit("LOCKED: " + item.label)
			}
		}
	}

	torDirsGone := func() bool {
		_, errL := os.Stat(filepath.Join(dir, "tor-listen"))
		_, errC := os.Stat(filepath.Join(dir, "tor-connect"))
		return os.IsNotExist(errL) && os.IsNotExist(errC)
	}

	// Shred/remove Tor session artifacts (tor.exe is unlinked directly; logs/state are overwritten).
	if len(torFiles) > 0 || hasTorSubdr {
		for _, path := range torFiles {
			base := strings.ToLower(filepath.Base(path))
			parent := strings.ToLower(filepath.Base(filepath.Dir(path)))
			if (base == "tor.exe" || base == "tor") && (parent == "tor-listen" || parent == "tor-connect") {
				_ = os.Remove(path)
				continue
			}
			_ = ShredFile(path)
		}
		for attempt := 0; attempt < 10; attempt++ {
			_ = os.RemoveAll(filepath.Join(dir, "tor-listen"))
			_ = os.RemoveAll(filepath.Join(dir, "tor-connect"))
			if torDirsGone() {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if torDirsGone() {
			emit("REMOVED TOR ARTIFACTS")
		} else {
			emit("TOR ARTIFACTS STILL LOCKED")
		}
	}

	if len(otherFiles) > 0 {
		allRemoved := true
		for _, path := range otherFiles {
			if err := ShredFile(path); err != nil {
				allRemoved = false
			}
		}
		if allRemoved {
			emit("SHREDDED REMAINING VAULT FILES")
		} else {
			emit("SOME VAULT FILES STILL LOCKED")
		}
	}

	var lastErr error
	for attempt := 0; attempt < 15; attempt++ {
		_ = os.RemoveAll(filepath.Join(dir, "tor-listen"))
		_ = os.RemoveAll(filepath.Join(dir, "tor-connect"))
		if !selfInside {
			lastErr = os.RemoveAll(dir)
			if _, statErr := os.Stat(dir); os.IsNotExist(statErr) {
				emit("DELETED ~/.veil/ DIRECTORY")
				return nil
			}
		} else {
			if entries, readErr := os.ReadDir(dir); readErr == nil {
				for _, entry := range entries {
					p := filepath.Join(dir, entry.Name())
					if samePath(p, selfExe) {
						continue
					}
					_ = os.RemoveAll(p)
				}
			}
			if onlySelfExeRemains(dir, selfExe) {
				emit("PURGED ~/.veil/ (veil.exe KEPT)")
				return nil
			}
		}
		time.Sleep(150 * time.Millisecond)
	}

	if _, statErr := os.Stat(dir); os.IsNotExist(statErr) {
		emit("DELETED ~/.veil/ DIRECTORY")
		return nil
	}
	if selfInside && onlySelfExeRemains(dir, selfExe) {
		emit("PURGED ~/.veil/ (veil.exe KEPT)")
		return nil
	}
	emit("~/.veil/ LOCKED BY ANOTHER PROCESS")
	return lastErr
}
