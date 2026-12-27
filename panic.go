package main

import (
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/cretz/bine/tor"
)

const ansiClearScrollback = "\033[2J\033[3J\033[H"

// Swappable hooks for isolated unit testing without terminating the test runner
// or wiping the developer's live clipboard.
var (
	panicExitFunc           = os.Exit
	panicOut                io.Writer = os.Stdout
	panicClearClipboardFunc = clearClipboardAndHistory
)

// shredFile overwrites a regular file's contents with random bytes, then zeros, syncing each pass,
// before removing it from disk. Best-effort on modern journaling/SSD filesystems.
func shredFile(path string) error {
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

// stopTorForPanic shuts down Tor and forces process cancellation + wait so Windows releases
// handles on tor.exe, lock, state, and tor.log before shredding ~/.veil/.
func stopTorForPanic(t *tor.Tor) {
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

// shredVeilDir shreds known secret/pin files and Tor session artifacts inside ~/.veil/,
// moves CWD out of ~/.veil/ if needed, and removes the directory tree with brief retries.
// If the running veil.exe itself resides inside ~/.veil/, it skips self-deletion while still
// shredding every data file and Tor subdirectory.
func shredVeilDir() error {
	dir, err := veilConfigDir()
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
		_ = shredFile(path)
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

// wipeModelMemory performs best-effort in-memory scrubbing of keys, passphrases, session state,
// and UI buffers, closes network/Tor/file handles, and prompts the Go GC to release freed pages.
// Note: Go's garbage collector and immutable strings prevent guaranteeing 100% physical DRAM erasure.
func wipeModelMemory(m *uiModel) {
	if m == nil {
		return
	}

	if m.sess != nil {
		_ = m.sess.Close()
		m.sess = nil
	} else if m.conn != nil {
		_ = m.conn.Close()
	}
	m.conn = nil

	if m.activeTransfer != nil && m.activeTransfer.OutputFile != nil {
		_ = m.activeTransfer.OutputFile.Close()
		m.activeTransfer.OutputFile = nil
	}
	m.activeTransfer = nil
	m.pendingOffer = nil
	m.sendingFilePath = ""

	if m.onion != nil {
		_ = m.onion.Close()
		m.onion = nil
	}
	if m.t != nil {
		stopTorForPanic(m.t)
		m.t = nil
	}

	// Zero mutable secret byte slices.
	wipeBytes(m.rootKey)
	wipeBytes(m.myIdentity)
	wipeBytes(m.tempPassBuf)
	wipeBytes(m.changePassCurBuf)
	wipeBytes(m.changePassNewBuf)
	m.rootKey = nil
	m.myIdentity = nil
	m.tempPassBuf = nil
	m.changePassCurBuf = nil
	m.changePassNewBuf = nil

	// Clear chat messages and contacts map.
	for i := range m.messages {
		m.messages[i] = ""
	}
	m.messages = nil
	for k := range m.contacts {
		m.contacts[k] = Contact{}
		delete(m.contacts, k)
	}
	m.contacts = nil

	// Clear metadata strings and input widgets.
	m.peerAddress = ""
	m.peerNick = ""
	m.peerPubB64 = ""
	m.sasCode = ""
	m.hexFingerprint = ""
	m.menuStatusMsg = ""
	m.joinStatusMsg = ""
	m.copyStatusMsg = ""
	m.passphraseErr = ""
	m.loadingMsg = ""
	m.fatalError = ""

	m.viewport.SetContent("")
	m.verboseViewport.SetContent("")
	m.chatFocus = FocusInput
	m.chatAutoTail = true
	m.verboseDummyTx = 0
	m.verboseDummyRx = 0
	m.textarea.Reset()
	m.passphraseInput.SetValue("")
	m.textinput.SetValue("")
	m.joinNickInput.SetValue("")
	m.sasNickInput.SetValue("")
	vHub.Wipe()

	runtime.GC()
	debug.FreeOSMemory()
}

// executePanic executes the emergency wipe sequence, clears the active clipboard and
// unpinned Windows Clipboard History (Win+V), optionally shreds ~/.veil/ on disk,
// clears the terminal and scrollback buffer, and exits cleanly.
func executePanic(m *uiModel, shredDisk bool) {
	wipeModelMemory(m)
	_ = panicClearClipboardFunc()
	if shredDisk {
		_ = shredVeilDir()
	}
	_, _ = fmt.Fprint(panicOut, ansiClearScrollback)
	panicExitFunc(0)
}
