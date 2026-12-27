// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/cretz/bine/tor"
	"github.com/cretz/bine/torutil"
	torutil_ed25519 "github.com/cretz/bine/torutil/ed25519"
)

func withTempVeilDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(vault.SetDirOverrideForTest(dir))
	return dir
}

func TestExecutePanicWipesMemoryAndPreservesDisk(t *testing.T) {
	dir := withTempVeilDir(t)
	vaultFile := filepath.Join(dir, "vault.key")
	if err := os.WriteFile(vaultFile, []byte("keep-on-disk"), 0600); err != nil {
		t.Fatalf("write vault.key failed: %v", err)
	}

	var out bytes.Buffer
	exitCode := -1
	clipCalls := 0
	prevExit := panicExitFunc
	prevOut := panicOut
	prevClip := panicClearClipboardFunc
	panicExitFunc = func(code int) { exitCode = code }
	panicOut = &out
	panicClearClipboardFunc = func() error {
		clipCalls++
		return nil
	}
	t.Cleanup(func() {
		panicExitFunc = prevExit
		panicOut = prevOut
		panicClearClipboardFunc = prevClip
	})

	rk := bytes.Repeat([]byte{0xAA}, vault.KeySize)
	id := ed25519.PrivateKey(bytes.Repeat([]byte{0xBB}, ed25519.PrivateKeySize))
	tp := []byte("temp-secret")
	cp := []byte("curr-secret")
	np := []byte("new-secret")

	m := initialModel(map[string]vault.Contact{
		"alice": {Name: "Alice", Address: "aliceonion", PubKey: "pk", Verified: true},
	}, false)
	m.rootKey = rk
	m.myIdentity = id
	m.tempPassBuf = tp
	m.changePassCurBuf = cp
	m.changePassNewBuf = np
	m.messages = []string{"secret message 1", "secret message 2"}
	m.peerAddress = "aliceonion"
	m.peerNick = "Alice"
	m.sasCode = "ALPHA - BRAVO - CHARLIE - DELTA"
	m.hexFingerprint = "1122-3344-5566-7788"
	m.copyStatusMsg = "copied"

	executePanic(&m, false)

	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0", exitCode)
	}
	if clipCalls != 1 {
		t.Fatalf("clipCalls = %d, want 1", clipCalls)
	}
	if out.String() != ansiClearScrollback {
		t.Fatalf("expected ANSI scrollback clear sequence, got %q", out.String())
	}
	for name, buf := range map[string][]byte{"rootKey": rk, "identity": id, "tempPass": tp, "curPass": cp, "newPass": np} {
		for _, b := range buf {
			if b != 0 {
				t.Fatalf("buffer %s was not zeroed by executePanic", name)
			}
		}
	}
	if m.messages != nil || m.contacts != nil || m.peerAddress != "" || m.sasCode != "" || m.copyStatusMsg != "" {
		t.Fatalf("expected model state cleared after panic")
	}
	if _, err := os.Stat(vaultFile); err != nil {
		t.Fatalf("expected vault.key preserved on RAM-only /panic, got %v", err)
	}
}

func TestExecutePanicShredDeletesVeilDir(t *testing.T) {
	dir := withTempVeilDir(t)
	for _, name := range []string{"vault.key", "identity.key", "contacts.json", "canary.sha256"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("sensitive-data-payload"), 0600); err != nil {
			t.Fatalf("write %s failed: %v", name, err)
		}
	}
	for _, rel := range []string{
		filepath.Join("tor-connect", "state"),
		filepath.Join("tor-connect", "tor.log"),
		filepath.Join("tor-connect", "lock"),
		filepath.Join("tor-connect", "tor.exe"),
		filepath.Join("tor-listen", "state"),
		filepath.Join("tor-listen", "tor.log"),
	} {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatalf("mkdir %s failed: %v", filepath.Dir(full), err)
		}
		if err := os.WriteFile(full, []byte("tor-session-artifact"), 0600); err != nil {
			t.Fatalf("write %s failed: %v", rel, err)
		}
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd failed: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir(%s) failed: %v", dir, err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(origWD)
	})

	var out bytes.Buffer
	exitCode := -1
	clipCalls := 0
	prevExit := panicExitFunc
	prevOut := panicOut
	prevClip := panicClearClipboardFunc
	panicExitFunc = func(code int) { exitCode = code }
	panicOut = &out
	panicClearClipboardFunc = func() error {
		clipCalls++
		return nil
	}
	t.Cleanup(func() {
		panicExitFunc = prevExit
		panicOut = prevOut
		panicClearClipboardFunc = prevClip
	})

	m := initialModel(map[string]vault.Contact{}, false)
	executePanic(&m, true)

	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0", exitCode)
	}
	if clipCalls != 1 {
		t.Fatalf("clipCalls = %d, want 1", clipCalls)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected temp veil dir shredded and deleted, stat err=%v", err)
	}
}

func TestSafeCopyHostWaitAndChatCommands(t *testing.T) {
	var copied []string
	prev := copyClipboardFunc
	copyClipboardFunc = func(text string) error {
		copied = append(copied, text)
		return nil
	}
	t.Cleanup(func() {
		copyClipboardFunc = prev
	})

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}
	expectedOwnOnion := torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(pub)) + ".onion"

	// 1. Host wait screen 'c' hotkey
	m := initialModel(map[string]vault.Contact{}, false)
	m.state = StateLoading
	m.isServer = true
	m.onion = &tor.OnionService{ID: "testonionaddr"}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = updated.(uiModel)
	if len(copied) != 1 || copied[0] != "testonionaddr.onion" {
		t.Fatalf("host wait copy got %v, want [testonionaddr.onion]", copied)
	}
	if !strings.Contains(m.copyStatusMsg, "Win+V") {
		t.Fatalf("expected Win+V confirmation in copyStatusMsg, got %q", m.copyStatusMsg)
	}

	// 2. Chat /copy command uses derived identity onion when m.onion is nil
	m.onion = nil
	m.myIdentity = priv
	m.state = StateChat
	m.textarea.SetValue("/copy")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if len(copied) != 2 || copied[1] != expectedOwnOnion {
		t.Fatalf("/copy got %v, want %q", copied, expectedOwnOnion)
	}

	// 3. Chat /copy peer command copies peerAddress + ".onion"
	m.peerAddress = "peeronionxyz123"
	m.textarea.SetValue("/copy peer")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if len(copied) != 3 || copied[2] != "peeronionxyz123.onion" {
		t.Fatalf("/copy peer got %v, want peeronionxyz123.onion", copied)
	}
}
