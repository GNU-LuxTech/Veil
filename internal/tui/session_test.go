// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/protocol"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	tea "github.com/charmbracelet/bubbletea"
)

func TestChangePassphraseStateFlow(t *testing.T) {
	withTempVeilDir(t)

	rk, err := vault.Create([]byte("alpha-pass"))
	if err != nil {
		t.Fatalf("vault.Create failed: %v", err)
	}

	m := initialModel(map[string]vault.Contact{}, false)
	m.rootKey = rk
	m.state = StateChangePassphrase
	m.changePassFromMenu = true
	m.changePassStep = 0

	submit := func(model tea.Model, text string) uiModel {
		um := model.(uiModel)
		um.passphraseInput.SetValue(text)
		next, _ := um.Update(tea.KeyMsg{Type: tea.KeyEnter})
		return next.(uiModel)
	}

	// Wrong current passphrase stays at step 0 with error.
	m = submit(m, "wrong-cur")
	if m.changePassStep != 0 || m.passphraseErr == "" {
		t.Fatalf("expected step 0 error on wrong current pass, got step=%d err=%q", m.changePassStep, m.passphraseErr)
	}

	// Valid current passphrase advances to step 1.
	m = submit(m, "alpha-pass")
	if m.changePassStep != 1 {
		t.Fatalf("expected step 1, got %d", m.changePassStep)
	}

	// Mismatched confirm resets to step 1.
	m = submit(m, "beta-pass")
	m = submit(m, "gamma-pass")
	if m.changePassStep != 1 || m.passphraseErr == "" {
		t.Fatalf("expected step 1 mismatch error, got step=%d err=%q", m.changePassStep, m.passphraseErr)
	}

	// Matching new passphrase re-wraps vault.key and returns to StateMainMenu.
	m = submit(m, "beta-pass")
	m = submit(m, "beta-pass")
	if m.state != StateMainMenu || m.passphraseErr != "" {
		t.Fatalf("expected StateMainMenu after rewrap, got state=%v err=%q", m.state, m.passphraseErr)
	}

	if _, err := vault.Unlock([]byte("alpha-pass")); err == nil {
		t.Fatalf("old passphrase still unlocked vault.key")
	}
	if _, err := vault.Unlock([]byte("beta-pass")); err != nil {
		t.Fatalf("new passphrase failed to unlock vault.key: %v", err)
	}
}

func TestServerAutoAcceptAndMismatchSendsAcceptByte(t *testing.T) {
	t.Run("autoAccept writes 0x01", func(t *testing.T) {
		serverConn, clientConn := net.Pipe()
		defer serverConn.Close()
		defer clientConn.Close()

		m := initialModel(map[string]vault.Contact{
			"alice": {Name: "Alice", Address: "aliceaddr", PubKey: "samekey", Verified: true},
		}, false)
		m.state = StateLoading
		m.isServer = true
		m.autoAccept = true

		gotCh := make(chan byte, 1)
		errCh := make(chan error, 1)
		go func() {
			b := make([]byte, 1)
			_, err := io.ReadFull(clientConn, b)
			if err != nil {
				errCh <- err
				return
			}
			gotCh <- b[0]
		}()

		updated, _ := m.Update(incomingConnectionMsg{
			conn:        serverConn,
			peerAddress: "aliceaddr",
			peerPubB64:  "samekey",
		})
		if updated.(uiModel).state != StateChat {
			t.Fatalf("expected StateChat after autoAccept, got %v", updated.(uiModel).state)
		}
		select {
		case err := <-errCh:
			t.Fatalf("client failed reading accept byte: %v", err)
		case b := <-gotCh:
			if b != 0x01 {
				t.Fatalf("got accept byte 0x%02x, want 0x01", b)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("client hung waiting for 0x01 accept byte")
		}
	})

	t.Run("mismatch accept writes 0x01", func(t *testing.T) {
		serverConn, clientConn := net.Pipe()
		defer serverConn.Close()
		defer clientConn.Close()

		m := initialModel(map[string]vault.Contact{}, false)
		m.state = StateKeyMismatchWarning
		m.isServer = true
		m.conn = serverConn

		gotCh := make(chan byte, 1)
		go func() {
			b := make([]byte, 1)
			if _, err := io.ReadFull(clientConn, b); err == nil {
				gotCh <- b[0]
			}
		}()

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
		if updated.(uiModel).state != StateChat {
			t.Fatalf("expected StateChat, got %v", updated.(uiModel).state)
		}
		select {
		case b := <-gotCh:
			if b != 0x01 {
				t.Fatalf("got byte 0x%02x, want 0x01", b)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("client hung waiting for 0x01 on mismatch override")
		}
	})

	t.Run("mismatch reject writes 0x00", func(t *testing.T) {
		serverConn, clientConn := net.Pipe()
		defer serverConn.Close()
		defer clientConn.Close()

		m := initialModel(map[string]vault.Contact{}, false)
		m.state = StateKeyMismatchWarning
		m.isServer = true
		m.conn = serverConn

		gotCh := make(chan byte, 1)
		go func() {
			b := make([]byte, 1)
			if _, err := io.ReadFull(clientConn, b); err == nil {
				gotCh <- b[0]
			}
		}()

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		if updated.(uiModel).state != StateMainMenu {
			t.Fatalf("expected StateMainMenu, got %v", updated.(uiModel).state)
		}
		select {
		case b := <-gotCh:
			if b != 0x00 {
				t.Fatalf("got byte 0x%02x, want 0x00", b)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("client hung waiting for 0x00 on mismatch reject")
		}
	})
}

func TestStartReaderSurfacesTamperedFrameWithoutDrop(t *testing.T) {
	_, cPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, sPriv, _ := ed25519.GenerateKey(rand.Reader)
	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	sCh := make(chan *protocol.SessionConn, 1)
	go func() {
		res, err := protocol.PerformHandshake(sConn, true, sPriv)
		if err != nil {
			sCh <- nil
			return
		}
		sCh <- res.Session
	}()
	cRes, err := protocol.PerformHandshake(cConn, false, cPriv)
	if err != nil {
		t.Fatalf("client handshake failed: %v", err)
	}
	sSess := <-sCh
	if sSess == nil {
		t.Fatalf("server handshake failed")
	}

	stream := startReader(sSess)

	go func() {
		_ = cRes.Session.SendFrame(protocol.MsgTypeChat, []byte("hello over veil"))
	}()

	select {
	case got := <-stream.ch:
		if got.system || got.content != "hello over veil" {
			t.Fatalf("got msg %+v, want %q", got, "hello over veil")
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for chat message")
	}

	// Send corrupted frame bytes — reader must emit a system tampering warning without dropping.
	badFrame := make([]byte, 24+16+4)
	badFrame[len(badFrame)-1] = 0xAA
	lenBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBuf, uint16(len(badFrame)))
	go func() {
		_, _ = cConn.Write(lenBuf)
		_, _ = cConn.Write(badFrame)
	}()

	select {
	case got := <-stream.ch:
		if !got.system || !bytes.Contains([]byte(got.content), []byte("Decryption failed")) {
			t.Fatalf("expected tampering warning, got %+v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for tampering warning")
	}
}
