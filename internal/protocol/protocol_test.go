// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package protocol

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/cretz/bine/torutil"
	torutil_ed25519 "github.com/cretz/bine/torutil/ed25519"
)

func TestSanitizeDownloadName(t *testing.T) {
	valid := []string{"notes.txt", "archive.tar.gz", "my file (1).pdf"}
	for _, name := range valid {
		got, err := SanitizeDownloadName(name)
		if err != nil || got != name {
			t.Fatalf("SanitizeDownloadName(%q) = (%q, %v), want (%q, nil)", name, got, err, name)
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
		if got, err := SanitizeDownloadName(name); err == nil {
			t.Fatalf("SanitizeDownloadName(%q) succeeded with %q, want error", name, got)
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

	type hsOut struct {
		res *HandshakeResult
		err error
	}
	sCh := make(chan hsOut, 1)
	go func() {
		res, err := PerformHandshake(sConn, true, sPriv)
		sCh <- hsOut{res, err}
	}()

	cRes, cErr := PerformHandshake(cConn, false, cPriv)
	if cErr != nil {
		t.Fatalf("client handshake failed: %v", cErr)
	}
	sOut := <-sCh
	if sOut.err != nil {
		t.Fatalf("server handshake failed: %v", sOut.err)
	}
	sRes := sOut.res

	wantCAddr := torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(sPub))
	wantSAddr := torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(cPub))
	if cRes.PeerAddress != wantCAddr || sRes.PeerAddress != wantSAddr {
		t.Fatalf("onion address mismatch: client got %s (want %s), server got %s (want %s)", cRes.PeerAddress, wantCAddr, sRes.PeerAddress, wantSAddr)
	}
	if cRes.SASCode != sRes.SASCode || cRes.HexFingerprint != sRes.HexFingerprint {
		t.Fatalf("SAS mismatch: client (%s, %s) vs server (%s, %s)", cRes.SASCode, cRes.HexFingerprint, sRes.SASCode, sRes.HexFingerprint)
	}

	wantMsg := "hello over veil"
	go func() {
		_ = cRes.Session.SendFrame(MsgTypeChat, []byte(wantMsg))
	}()

	msgType, payload, err := sRes.Session.ReadFrame()
	if err != nil || msgType != MsgTypeChat || string(payload) != wantMsg {
		t.Fatalf("ReadFrame got (%v, %q, %v), want (%v, %q, nil)", msgType, string(payload), err, MsgTypeChat, wantMsg)
	}

	// Verify tampered frame returns ErrFrameTampered without breaking subsequent frames.
	badFrame := make([]byte, cRes.Session.sendAEAD.NonceSize()+16+4)
	badFrame[len(badFrame)-1] = 0xAA
	lenBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBuf, uint16(len(badFrame)))
	go func() {
		_, _ = cConn.Write(lenBuf)
		_, _ = cConn.Write(badFrame)
	}()

	if _, _, err := sRes.Session.ReadFrame(); !errors.Is(err, ErrFrameTampered) {
		t.Fatalf("expected ErrFrameTampered, got %v", err)
	}
}

func TestPaddedFramingUniformWireSizes(t *testing.T) {
	cEdPub, _, _ := ed25519.GenerateKey(rand.Reader)
	sEdPub, _, _ := ed25519.GenerateKey(rand.Reader)
	secret := bytes.Repeat([]byte{0x99}, 32)
	cSend, _, _ := crypto.DeriveSessionKeys(secret, bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32), cEdPub, sEdPub, false)

	captureWireLen := func(msgType byte, payload []byte) int {
		clientEnd, serverEnd := net.Pipe()
		defer clientEnd.Close()
		defer serverEnd.Close()

		sc := NewSessionConn(clientEnd, cSend, cSend)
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
	if l := captureWireLen(MsgTypeFileChunk, bytes.Repeat([]byte("d"), FileChunkSize)); l != 32813 {
		t.Fatalf("32KiB file chunk wire len = %d, want 32813", l)
	}
}

func TestCoverTrafficSilentDiscardAndConcurrency(t *testing.T) {
	_, cPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, sPriv, _ := ed25519.GenerateKey(rand.Reader)
	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	sCh := make(chan *SessionConn, 1)
	go func() {
		res, err := PerformHandshake(sConn, true, sPriv)
		if err != nil {
			sCh <- nil
			return
		}
		sCh <- res.Session
	}()
	cRes, err := PerformHandshake(cConn, false, cPriv)
	if err != nil {
		t.Fatalf("client handshake failed: %v", err)
	}
	sSess := <-sCh
	if sSess == nil {
		t.Fatalf("server handshake failed")
	}

	cRes.Session.StartCoverTraffic(5*time.Millisecond, 15*time.Millisecond)
	defer cRes.Session.StopCoverTraffic()

	const wantCount = 20
	go func() {
		for i := 0; i < wantCount; i++ {
			_ = cRes.Session.SendFrame(MsgTypeChat, []byte(fmt.Sprintf("msg-%d", i)))
			time.Sleep(2 * time.Millisecond)
		}
	}()

	gotMsgs := make(chan string, wantCount)
	go func() {
		for {
			mt, payload, err := sSess.ReadFrame()
			if err != nil {
				return
			}
			if mt == MsgTypeDummy {
				continue
			}
			if mt == MsgTypeChat {
				gotMsgs <- string(payload)
			}
		}
	}()

	timeout := time.After(4 * time.Second)
	for i := 0; i < wantCount; i++ {
		select {
		case msg := <-gotMsgs:
			want := fmt.Sprintf("msg-%d", i)
			if msg != want {
				t.Fatalf("msg[%d] = %q, want %q", i, msg, want)
			}
		case <-timeout:
			t.Fatalf("timed out after receiving %d/%d messages", i, wantCount)
		}
	}
}

func TestVerboseModeDoesNotLeakSessionKey(t *testing.T) {
	origStderr := os.Stderr
	origVerbose := diag.IsEnabled()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}
	os.Stderr = w
	diag.Default.Wipe()
	diag.SetEnabled(true)
	t.Cleanup(func() {
		os.Stderr = origStderr
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	_, cPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, sPriv, _ := ed25519.GenerateKey(rand.Reader)
	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	done := make(chan struct{})
	go func() {
		_, _ = PerformHandshake(sConn, true, sPriv)
		close(done)
	}()
	_, err = PerformHandshake(cConn, false, cPriv)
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

func TestFramingVerboseSanitizedMetadataAndDummyCounts(t *testing.T) {
	origVerbose := diag.IsEnabled()
	diag.Default.Wipe()
	diag.SetEnabled(true)
	t.Cleanup(func() {
		diag.SetEnabled(origVerbose)
		diag.Default.Wipe()
	})

	_, cPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, sPriv, _ := ed25519.GenerateKey(rand.Reader)
	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	sCh := make(chan *SessionConn, 1)
	go func() {
		res, err := PerformHandshake(sConn, true, sPriv)
		if err != nil {
			sCh <- nil
			return
		}
		sCh <- res.Session
	}()
	cRes, err := PerformHandshake(cConn, false, cPriv)
	if err != nil {
		t.Fatalf("handshake failed: %v", err)
	}
	sSess := <-sCh
	if sSess == nil {
		t.Fatalf("server handshake failed")
	}

	// Clear handshake traces to inspect pure framing behavior.
	diag.Default.Wipe()

	const secretMsg = "TOP-SECRET-CHAT-TEXT-DO-NOT-LOG"
	errCh := make(chan error, 1)
	go func() {
		if err := cRes.Session.SendFrame(MsgTypeChat, []byte(secretMsg)); err != nil {
			errCh <- err
			return
		}
		errCh <- cRes.Session.SendFrame(MsgTypeDummy, nil)
	}()

	mt1, pt1, err := sSess.ReadFrame()
	if err != nil || mt1 != MsgTypeChat || string(pt1) != secretMsg {
		t.Fatalf("chat frame mismatch: mt=%v pt=%q err=%v", mt1, string(pt1), err)
	}
	mt2, _, err := sSess.ReadFrame()
	if err != nil || mt2 != MsgTypeDummy {
		t.Fatalf("dummy frame mismatch: mt=%v err=%v", mt2, err)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("sender error: %v", err)
	}

	entries, dTx, dRx := diag.Default.Snapshot()
	if dTx != 1 || dRx != 1 {
		t.Fatalf("expected cover counters (1, 1), got (%d, %d)", dTx, dRx)
	}
	plainLines := make([]string, len(entries))
	for i, e := range entries {
		plainLines[i] = e.Plain()
	}
	joined := strings.Join(plainLines, "\n")
	if strings.Contains(joined, secretMsg) {
		t.Fatalf("verbose log leaked chat plaintext:\n%s", joined)
	}
	if !strings.Contains(joined, "TX chat:") || !strings.Contains(joined, "RX chat:") {
		t.Fatalf("expected TX/RX chat metadata lines, got:\n%s", joined)
	}
	if len(entries) != 2 {
		t.Fatalf("expected exactly 2 log lines (dummy traffic must not spam log), got %d:\n%s", len(entries), joined)
	}
}

func TestPerformHandshakeDetectsHostBusySentinel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_ = WriteHostBusy(conn)
	}()

	_, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen failed: %v", err)
	}
	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	res, err := PerformHandshake(conn, false, clientPriv)
	if res != nil {
		t.Fatalf("expected nil HandshakeResult when host is busy, got %+v", res)
	}
	if !errors.Is(err, ErrHostBusy) {
		t.Fatalf("expected errors.Is(err, ErrHostBusy), got %v", err)
	}

	_ = conn.Close()
	select {
	case <-srvDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("WriteHostBusy server goroutine did not exit cleanly")
	}
}

func TestPerformHandshakeDetectsRoomFullSentinel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_ = WriteRoomFull(conn)
	}()

	_, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen failed: %v", err)
	}
	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	res, err := PerformHandshake(conn, false, clientPriv)
	if res != nil {
		t.Fatalf("expected nil HandshakeResult when room is full, got %+v", res)
	}
	if !errors.Is(err, ErrRoomFull) {
		t.Fatalf("expected errors.Is(err, ErrRoomFull), got %v", err)
	}

	_ = conn.Close()
	select {
	case <-srvDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("WriteRoomFull server goroutine did not exit cleanly")
	}
}

func TestAEADSessionHelloAndDecisionRoundTrip(t *testing.T) {
	_, cPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, sPriv, _ := ed25519.GenerateKey(rand.Reader)
	cConn, sConn := net.Pipe()
	defer cConn.Close()
	defer sConn.Close()

	sCh := make(chan *SessionConn, 1)
	go func() {
		res, err := PerformHandshake(sConn, true, sPriv)
		if err != nil {
			sCh <- nil
			return
		}
		sCh <- res.Session
	}()
	cRes, err := PerformHandshake(cConn, false, cPriv)
	if err != nil {
		t.Fatalf("client handshake failed: %v", err)
	}
	sSess := <-sCh
	if sSess == nil {
		t.Fatalf("server handshake failed")
	}

	wantHello := SessionHello{Version: 1, Mode: ModeRoom, KnockRequired: true, MaxPeers: 6}
	go func() {
		_ = SendSessionHello(sSess, wantHello)
		_ = SendSessionDecision(sSess, false, "room passcode incorrect")
	}()

	gotHello, err := ReadSessionHello(cRes.Session)
	if err != nil {
		t.Fatalf("ReadSessionHello failed: %v", err)
	}
	if gotHello != wantHello {
		t.Fatalf("ReadSessionHello got %+v, want %+v", gotHello, wantHello)
	}

	gotDec, err := ReadSessionDecision(cRes.Session)
	if err != nil {
		t.Fatalf("ReadSessionDecision failed: %v", err)
	}
	if gotDec.Accepted || gotDec.Reason != "room passcode incorrect" {
		t.Fatalf("ReadSessionDecision got %+v, want rejected with reason", gotDec)
	}
}
