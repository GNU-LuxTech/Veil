package main

import (
	"bytes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"os"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cretz/bine/torutil"
	torutil_ed25519 "github.com/cretz/bine/torutil/ed25519"
)

func TestSanitizeDownloadName(t *testing.T) {
	valid := []string{"notes.txt", "archive.tar.gz", "my file (1).pdf"}
	for _, name := range valid {
		got, err := sanitizeDownloadName(name)
		if err != nil || got != name {
			t.Fatalf("sanitizeDownloadName(%q) = (%q, %v), want (%q, nil)", name, got, err, name)
		}
	}

	invalid := []string{
		"",
		"   ",
		".",
		"..",
		"../../evil.exe",
		`..\..\evil.exe`,
		`C:\Windows\System32\cmd.exe`,
		"/etc/passwd",
		"bad\x00name.txt",
		"sub/file.txt",
	}
	for _, name := range invalid {
		if got, err := sanitizeDownloadName(name); err == nil {
			t.Fatalf("sanitizeDownloadName(%q) succeeded with %q, want error", name, got)
		}
	}
}

func TestPerformHandshakeAndFrameRoundTrip(t *testing.T) {
	cPub, cPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("client GenerateKey failed: %v", err)
	}
	sPub, sPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("server GenerateKey failed: %v", err)
	}

	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	type hsResult struct {
		addr string
		aead cipher.AEAD
		sas  string
		fp   string
		pub  string
		err  error
	}

	sCh := make(chan hsResult, 1)
	go func() {
		addr, aead, sas, fp, pub, err := performHandshake(sConn, true, sPriv)
		sCh <- hsResult{addr, aead, sas, fp, pub, err}
	}()

	cAddr, cAEAD, cSAS, cFP, _, cErr := performHandshake(cConn, false, cPriv)
	if cErr != nil {
		t.Fatalf("client handshake failed: %v", cErr)
	}
	sRes := <-sCh
	if sRes.err != nil {
		t.Fatalf("server handshake failed: %v", sRes.err)
	}

	wantCAddr := torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(sPub))
	wantSAddr := torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(cPub))
	if cAddr != wantCAddr || sRes.addr != wantSAddr {
		t.Fatalf("onion address mismatch: client got %s (want %s), server got %s (want %s)", cAddr, wantCAddr, sRes.addr, wantSAddr)
	}
	if cSAS != sRes.sas || cFP != sRes.fp {
		t.Fatalf("SAS mismatch: client (%s, %s) vs server (%s, %s)", cSAS, cFP, sRes.sas, sRes.fp)
	}

	// Verify encrypted frame delivery via startReader.
	stream := startReader(sConn, sRes.aead)

	wantMsg := "hello over veil"
	go func() {
		_ = sendFrame(cConn, cAEAD, MsgTypeChat, []byte(wantMsg))
	}()

	select {
	case got := <-stream.ch:
		if got.system || got.content != wantMsg {
			t.Fatalf("got msg %+v, want %q", got, wantMsg)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for chat message")
	}

	// Verify tampered frame triggers decryption failure warning instead of leaking plaintext.
	badFrame := make([]byte, cAEAD.NonceSize()+16+4)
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

func TestServerAutoAcceptAndMismatchSendsAcceptByte(t *testing.T) {
	t.Run("autoAccept writes 0x01", func(t *testing.T) {
		serverConn, clientConn := net.Pipe()
		defer serverConn.Close()
		defer clientConn.Close()

		m := initialModel(map[string]Contact{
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

		m := initialModel(map[string]Contact{}, false)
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

		m := initialModel(map[string]Contact{}, false)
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

func TestVerboseModeDoesNotLeakSessionKey(t *testing.T) {
	origStderr := os.Stderr
	origVerbose := verboseMode
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}
	os.Stderr = w
	verboseMode = true
	t.Cleanup(func() {
		os.Stderr = origStderr
		verboseMode = origVerbose
	})

	_, cPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, sPriv, _ := ed25519.GenerateKey(rand.Reader)
	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	done := make(chan struct{})
	go func() {
		_, _, _, _, _, _ = performHandshake(sConn, true, sPriv)
		close(done)
	}()
	_, _, _, _, _, err = performHandshake(cConn, false, cPriv)
	if err != nil {
		t.Fatalf("handshake failed: %v", err)
	}
	<-done
	_ = w.Close()

	out, _ := io.ReadAll(r)
	_ = r.Close()

	if bytes.Contains(out, []byte("showing 8 bytes only")) && bytes.Contains(out, []byte("session key derived via SHA-256(ECDH secret):")) {
		t.Fatalf("verbose output still leaks session key prefix:\n%s", string(out))
	}
	if !bytes.Contains(out, []byte("key material not shown")) {
		t.Fatalf("expected sanitized session key message in verbose output:\n%s", string(out))
	}
}
