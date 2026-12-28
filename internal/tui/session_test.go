// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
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

func newConnectedSessionPair(t *testing.T) (serverConn, clientConn net.Conn, serverSess, clientSess *protocol.SessionConn) {
	t.Helper()
	_, cPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, sPriv, _ := ed25519.GenerateKey(rand.Reader)
	clientConn, serverConn = net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	sCh := make(chan *protocol.SessionConn, 1)
	go func() {
		res, err := protocol.PerformHandshake(serverConn, true, sPriv)
		if err != nil {
			sCh <- nil
			return
		}
		sCh <- res.Session
	}()
	cRes, err := protocol.PerformHandshake(clientConn, false, cPriv)
	if err != nil {
		t.Fatalf("client handshake failed: %v", err)
	}
	serverSess = <-sCh
	if serverSess == nil {
		t.Fatalf("server handshake failed")
	}
	return serverConn, clientConn, serverSess, cRes.Session
}

func TestServerAutoAcceptAndMismatchSendsAcceptDecision(t *testing.T) {
	t.Run("autoAccept sends AEAD accepted decision", func(t *testing.T) {
		serverConn, _, serverSess, clientSess := newConnectedSessionPair(t)

		m := initialModel(map[string]vault.Contact{
			"alice": {Name: "Alice", Address: "aliceaddr", PubKey: "samekey", Verified: true},
		}, false)
		m.state = StateLoading
		m.isServer = true
		m.autoAccept = true

		decCh := make(chan protocol.SessionDecision, 1)
		errCh := make(chan error, 1)
		go func() {
			dec, err := protocol.ReadSessionDecision(clientSess)
			if err != nil {
				errCh <- err
				return
			}
			decCh <- dec
		}()

		updated, _ := m.Update(incomingConnectionMsg{
			conn:        serverConn,
			sess:        serverSess,
			peerAddress: "aliceaddr",
			peerPubB64:  "samekey",
		})
		if updated.(uiModel).state != StateChat {
			t.Fatalf("expected StateChat after autoAccept, got %v", updated.(uiModel).state)
		}
		select {
		case err := <-errCh:
			t.Fatalf("client failed reading AEAD decision: %v", err)
		case dec := <-decCh:
			if !dec.Accepted {
				t.Fatalf("got decision %+v, want Accepted=true", dec)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("client hung waiting for AEAD accept decision")
		}
	})

	t.Run("mismatch accept sends AEAD accepted decision", func(t *testing.T) {
		serverConn, _, serverSess, clientSess := newConnectedSessionPair(t)

		m := initialModel(map[string]vault.Contact{}, false)
		m.state = StateKeyMismatchWarning
		m.isServer = true
		m.conn = serverConn
		m.sess = serverSess

		decCh := make(chan protocol.SessionDecision, 1)
		go func() {
			if dec, err := protocol.ReadSessionDecision(clientSess); err == nil {
				decCh <- dec
			}
		}()

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
		if updated.(uiModel).state != StateChat {
			t.Fatalf("expected StateChat, got %v", updated.(uiModel).state)
		}
		select {
		case dec := <-decCh:
			if !dec.Accepted {
				t.Fatalf("got decision %+v, want Accepted=true", dec)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("client hung waiting for AEAD accept on mismatch override")
		}
	})

	t.Run("mismatch reject sends AEAD rejected decision", func(t *testing.T) {
		serverConn, _, serverSess, clientSess := newConnectedSessionPair(t)

		m := initialModel(map[string]vault.Contact{}, false)
		m.state = StateKeyMismatchWarning
		m.isServer = true
		m.conn = serverConn
		m.sess = serverSess

		decCh := make(chan protocol.SessionDecision, 1)
		go func() {
			if dec, err := protocol.ReadSessionDecision(clientSess); err == nil {
				decCh <- dec
			}
		}()

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		if updated.(uiModel).state != StateMainMenu {
			t.Fatalf("expected StateMainMenu, got %v", updated.(uiModel).state)
		}
		select {
		case dec := <-decCh:
			if dec.Accepted {
				t.Fatalf("got decision %+v, want Accepted=false", dec)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("client hung waiting for AEAD reject on mismatch reject")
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

func TestOnionGateRejectsSecondCallerWhenBusyAndAcceptsAfterRelease(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, peer1Priv, _ := ed25519.GenerateKey(rand.Reader)
	_, peer2Priv, _ := ed25519.GenerateKey(rand.Reader)
	_, peer3Priv, _ := ed25519.GenerateKey(rand.Reader)

	gate := newOnionGate(ln)

	// Start listening for Caller 1 via acceptFromGateCmd.
	accept1Ch := make(chan tea.Msg, 1)
	go func() {
		accept1Ch <- acceptFromGateCmd(gate, hostPriv)()
	}()

	// Caller 1 dials and completes handshake.
	c1, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("caller 1 dial failed: %v", err)
	}
	defer c1.Close()

	hs1, err := protocol.PerformHandshake(c1, false, peer1Priv)
	if err != nil || hs1 == nil {
		t.Fatalf("caller 1 handshake failed: %v", err)
	}
	var srvMsg1 incomingConnectionMsg
	select {
	case raw := <-accept1Ch:
		var ok bool
		srvMsg1, ok = raw.(incomingConnectionMsg)
		if !ok {
			t.Fatalf("expected incomingConnectionMsg for caller 1, got %T (%v)", raw, raw)
		}
		defer srvMsg1.conn.Close()
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for server to accept caller 1")
	}

	// While Host is busy with Caller 1, Caller 2 must immediately receive ErrHostBusy.
	c2, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("caller 2 dial failed: %v", err)
	}
	defer c2.Close()

	hs2, err := protocol.PerformHandshake(c2, false, peer2Priv)
	if hs2 != nil || !errors.Is(err, protocol.ErrHostBusy) {
		t.Fatalf("expected caller 2 to receive ErrHostBusy while host busy, got res=%v err=%v", hs2, err)
	}

	// Simulate Host rejecting Caller 1 and releasing the gate.
	_ = srvMsg1.conn.Close()
	gate.release()

	accept3Ch := make(chan tea.Msg, 1)
	go func() {
		accept3Ch <- acceptFromGateCmd(gate, hostPriv)()
	}()

	// Caller 3 dials after release and must succeed.
	c3, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("caller 3 dial failed: %v", err)
	}
	defer c3.Close()

	hs3, err := protocol.PerformHandshake(c3, false, peer3Priv)
	if err != nil || hs3 == nil {
		t.Fatalf("caller 3 handshake failed after gate release: %v", err)
	}
	select {
	case raw := <-accept3Ch:
		srvMsg3, ok := raw.(incomingConnectionMsg)
		if !ok {
			t.Fatalf("expected incomingConnectionMsg for caller 3, got %T (%v)", raw, raw)
		}
		_ = srvMsg3.conn.Close()
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for server to accept caller 3 after gate release")
	}
}
