package main

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"path/filepath"
	"testing"
)

func TestExecutePanicWipesMemoryAndPreservesDisk(t *testing.T) {
	dir := withTempVeilDir(t)
	vaultFile := filepath.Join(dir, "vault.key")
	if err := os.WriteFile(vaultFile, []byte("keep-on-disk"), 0600); err != nil {
		t.Fatalf("write vault.key failed: %v", err)
	}

	var out bytes.Buffer
	exitCode := -1
	prevExit := panicExitFunc
	prevOut := panicOut
	panicExitFunc = func(code int) { exitCode = code }
	panicOut = &out
	t.Cleanup(func() {
		panicExitFunc = prevExit
		panicOut = prevOut
	})

	rk := bytes.Repeat([]byte{0xAA}, vaultKeySize)
	id := ed25519.PrivateKey(bytes.Repeat([]byte{0xBB}, ed25519.PrivateKeySize))
	tp := []byte("temp-secret")
	cp := []byte("curr-secret")
	np := []byte("new-secret")

	m := initialModel(map[string]Contact{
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

	executePanic(&m, false)

	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0", exitCode)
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
	if m.messages != nil || m.contacts != nil || m.peerAddress != "" || m.sasCode != "" {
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

	var out bytes.Buffer
	exitCode := -1
	prevExit := panicExitFunc
	prevOut := panicOut
	panicExitFunc = func(code int) { exitCode = code }
	panicOut = &out
	t.Cleanup(func() {
		panicExitFunc = prevExit
		panicOut = prevOut
	})

	m := initialModel(map[string]Contact{}, false)
	executePanic(&m, true)

	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0", exitCode)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected temp veil dir shredded and deleted, stat err=%v", err)
	}
}
