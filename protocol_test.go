package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"fmt"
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
		sess *sessionConn
		sas  string
		fp   string
		pub  string
		err  error
	}

	sCh := make(chan hsResult, 1)
	go func() {
		addr, sess, sas, fp, pub, err := performHandshake(sConn, true, sPriv)
		sCh <- hsResult{addr, sess, sas, fp, pub, err}
	}()

	cAddr, cSess, cSAS, cFP, _, cErr := performHandshake(cConn, false, cPriv)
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

	stream := startReader(sRes.sess)

	wantMsg := "hello over veil"
	go func() {
		_ = cSess.SendFrame(MsgTypeChat, []byte(wantMsg))
	}()

	select {
	case got := <-stream.ch:
		if got.system || got.content != wantMsg {
			t.Fatalf("got msg %+v, want %q", got, wantMsg)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for chat message")
	}

	// Verify tampered frame triggers decryption failure warning without dropping session.
	badFrame := make([]byte, cSess.sendAEAD.NonceSize()+16+4)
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

func TestDirectionalHKDFRejectsReflection(t *testing.T) {
	cEdPub, _, _ := ed25519.GenerateKey(rand.Reader)
	sEdPub, _, _ := ed25519.GenerateKey(rand.Reader)
	cX := bytes.Repeat([]byte{0x11}, 32)
	sX := bytes.Repeat([]byte{0x22}, 32)
	secret := bytes.Repeat([]byte{0xAA}, 32)

	cSend, cRecv, err := deriveSessionKeys(secret, cX, sX, cEdPub, sEdPub, false)
	if err != nil {
		t.Fatalf("client deriveSessionKeys failed: %v", err)
	}
	sSend, sRecv, err := deriveSessionKeys(secret, sX, cX, sEdPub, cEdPub, true)
	if err != nil {
		t.Fatalf("server deriveSessionKeys failed: %v", err)
	}

	nonce := bytes.Repeat([]byte{0x05}, cSend.NonceSize())
	ct := cSend.Seal(nil, nonce, []byte("client->server"), nil)

	// Server receives cleanly.
	if pt, err := sRecv.Open(nil, nonce, ct, nil); err != nil || string(pt) != "client->server" {
		t.Fatalf("server failed to open client frame: %v", err)
	}
	// Reflecting the client's own frame back into cRecv MUST fail.
	if _, err := cRecv.Open(nil, nonce, ct, nil); err == nil {
		t.Fatalf("reflection attack succeeded: cRecv opened frame sealed by cSend")
	}
	// Server->Client frame must not open under sRecv.
	sCT := sSend.Seal(nil, nonce, []byte("server->client"), nil)
	if _, err := sRecv.Open(nil, nonce, sCT, nil); err == nil {
		t.Fatalf("reflection attack succeeded: sRecv opened frame sealed by sSend")
	}
	if pt, err := cRecv.Open(nil, nonce, sCT, nil); err != nil || string(pt) != "server->client" {
		t.Fatalf("client failed to open server frame: %v", err)
	}
}

func TestPaddedFramingUniformWireSizes(t *testing.T) {
	cEdPub, _, _ := ed25519.GenerateKey(rand.Reader)
	sEdPub, _, _ := ed25519.GenerateKey(rand.Reader)
	secret := bytes.Repeat([]byte{0x99}, 32)
	cSend, _, _ := deriveSessionKeys(secret, bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32), cEdPub, sEdPub, false)

	captureWireLen := func(msgType byte, payload []byte) int {
		clientEnd, serverEnd := net.Pipe()
		defer clientEnd.Close()
		defer serverEnd.Close()

		sc := newSessionConn(clientEnd, cSend, cSend)
		done := make(chan int, 1)
		go func() {
			var total int
			buf := make([]byte, 4096)
			for {
				n, err := serverEnd.Read(buf)
				total += n
				if err != nil {
					break
				}
			}
			done <- total
		}()
		if err := sc.SendFrame(msgType, payload); err != nil {
			t.Fatalf("SendFrame failed: %v", err)
		}
		_ = clientEnd.Close()
		return <-done
	}

	// 2B and 400B chat messages + dummy frame must all serialize to exactly 554 bytes (2 + 24 + 512 + 16).
	if l := captureWireLen(MsgTypeChat, []byte("hi")); l != 554 {
		t.Fatalf("2B chat wire len = %d, want 554", l)
	}
	if l := captureWireLen(MsgTypeChat, bytes.Repeat([]byte("a"), 400)); l != 554 {
		t.Fatalf("400B chat wire len = %d, want 554", l)
	}
	if l := captureWireLen(MsgTypeDummy, nil); l != 554 {
		t.Fatalf("dummy wire len = %d, want 554", l)
	}
	// 600B chat rounds up to 1024B bucket -> 2 + 24 + 1024 + 16 = 1066 bytes.
	if l := captureWireLen(MsgTypeChat, bytes.Repeat([]byte("b"), 600)); l != 1066 {
		t.Fatalf("600B chat wire len = %d, want 1066", l)
	}
	// 17B partial chunk and full 32768B chunk must both serialize to 32813 bytes (2 + 24 + 32771 + 16).
	if l := captureWireLen(MsgTypeFileChunk, bytes.Repeat([]byte("c"), 17)); l != 32813 {
		t.Fatalf("17B file chunk wire len = %d, want 32813", l)
	}
	if l := captureWireLen(MsgTypeFileChunk, bytes.Repeat([]byte("d"), fileChunkSize)); l != 32813 {
		t.Fatalf("32KiB file chunk wire len = %d, want 32813", l)
	}
}

func TestCoverTrafficSilentDiscardAndConcurrency(t *testing.T) {
	_, cPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, sPriv, _ := ed25519.GenerateKey(rand.Reader)
	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	sCh := make(chan *sessionConn, 1)
	go func() {
		_, sess, _, _, _, err := performHandshake(sConn, true, sPriv)
		if err != nil {
			sCh <- nil
			return
		}
		sCh <- sess
	}()
	_, cSess, _, _, _, err := performHandshake(cConn, false, cPriv)
	if err != nil {
		t.Fatalf("client handshake failed: %v", err)
	}
	sSess := <-sCh
	if sSess == nil {
		t.Fatalf("server handshake failed")
	}

	stream := startReader(sSess)
	cSess.StartCoverTraffic(5*time.Millisecond, 15*time.Millisecond)
	defer cSess.StopCoverTraffic()

	const wantCount = 20
	go func() {
		for i := 0; i < wantCount; i++ {
			_ = cSess.SendFrame(MsgTypeChat, []byte(fmt.Sprintf("msg-%d", i)))
			time.Sleep(2 * time.Millisecond)
		}
	}()

	received := 0
	timeout := time.After(4 * time.Second)
	for received < wantCount {
		select {
		case msg := <-stream.ch:
			if msg.system {
				t.Fatalf("unexpected system/dummy message: %+v", msg)
			}
			want := fmt.Sprintf("msg-%d", received)
			if msg.content != want {
				t.Fatalf("msg[%d] = %q, want %q", received, msg.content, want)
			}
			received++
		case <-timeout:
			t.Fatalf("timed out after receiving %d/%d messages", received, wantCount)
		}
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
	origVerbose := isVerboseEnabled()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}
	os.Stderr = w
	vHub.Wipe()
	setVerboseEnabled(true)
	t.Cleanup(func() {
		os.Stderr = origStderr
		setVerboseEnabled(origVerbose)
		vHub.Wipe()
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

	if bytes.Contains(out, []byte("showing 8 bytes only")) && bytes.Contains(out, []byte("session key derived")) {
		t.Fatalf("verbose output still leaks session key prefix:\n%s", string(out))
	}
	if !bytes.Contains(out, []byte("key material not shown")) {
		t.Fatalf("expected sanitized session key message in verbose output:\n%s", string(out))
	}
}
