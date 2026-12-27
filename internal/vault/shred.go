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
	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	dir = filepath.Clean(dir)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}

	if cwd, err := os.Getwd(); err == nil && pathWithinDir(cwd, dir) {
		_ = os.Chdir(os.TempDir())
	}

	selfExe := resolveSelfExecutable()
	selfInside := selfExe != "" && pathWithinDir(selfExe, dir)

	var filesToRemove []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if samePath(path, selfExe) {
			return nil
		}
		filesToRemove = append(filesToRemove, path)
		return nil
	})

	for _, path := range filesToRemove {
		base := strings.ToLower(filepath.Base(path))
		parent := strings.ToLower(filepath.Base(filepath.Dir(path)))
		if (base == "tor.exe" || base == "tor") && (parent == "tor-listen" || parent == "tor-connect") {
			_ = os.Remove(path)
			continue
		}
		_ = ShredFile(path)
	}

	var lastErr error
	for attempt := 0; attempt < 15; attempt++ {
		_ = os.RemoveAll(filepath.Join(dir, "tor-listen"))
		_ = os.RemoveAll(filepath.Join(dir, "tor-connect"))
		if !selfInside {
			lastErr = os.RemoveAll(dir)
			if _, statErr := os.Stat(dir); os.IsNotExist(statErr) {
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
				return nil
			}
		}
		time.Sleep(150 * time.Millisecond)
	}

	if _, statErr := os.Stat(dir); os.IsNotExist(statErr) {
		return nil
	}
	if selfInside && onlySelfExeRemains(dir, selfExe) {
		return nil
	}
	return lastErr
}
