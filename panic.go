package main

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
)

const ansiClearScrollback = "\033[2J\033[3J\033[H"

// Swappable hooks for isolated unit testing without terminating the test runner.
var (
	panicExitFunc = os.Exit
	panicOut      io.Writer = os.Stdout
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

// shredVeilDir shreds known secret/pin files in the Veil config directory and removes the directory tree.
func shredVeilDir() error {
	dir, err := veilConfigDir()
	if err != nil {
		return err
	}
	for _, name := range []string{"vault.key", "identity.key", "contacts.json", "canary.sha256"} {
		_ = shredFile(filepath.Join(dir, name))
	}
	return os.RemoveAll(dir)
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
		_ = m.t.Close()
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
	m.passphraseErr = ""
	m.loadingMsg = ""
	m.fatalError = ""

	m.viewport.SetContent("")
	m.textarea.Reset()
	m.passphraseInput.SetValue("")
	m.textinput.SetValue("")
	m.joinNickInput.SetValue("")
	m.sasNickInput.SetValue("")

	runtime.GC()
	debug.FreeOSMemory()
}

// executePanic executes the emergency wipe sequence, optionally shreds ~/.veil/ on disk,
// clears the terminal and scrollback buffer, and exits cleanly.
func executePanic(m *uiModel, shredDisk bool) {
	wipeModelMemory(m)
	if shredDisk {
		_ = shredVeilDir()
	}
	_, _ = fmt.Fprint(panicOut, ansiClearScrollback)
	panicExitFunc(0)
}
