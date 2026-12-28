// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/protocol"
	"github.com/GNU-LuxTech/Veil/internal/room"
	"github.com/GNU-LuxTech/Veil/internal/screen"
	veiltor "github.com/GNU-LuxTech/Veil/internal/tor"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/cretz/bine/tor"
	"github.com/mattn/go-isatty"
)

// detectCaptureAppsFunc is swappable in unit tests to keep session tests deterministic.
var detectCaptureAppsFunc = screen.DetectCaptureApps

// nowFunc and ringBellFunc are swappable in unit tests for deterministic auto-lock and bell tests.
var (
	nowFunc      = time.Now
	ringBellFunc = defaultRingBell
)

const autoLockTickInterval = 5 * time.Second

func defaultRingBell() {
	fd := os.Stdout.Fd()
	if isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd) {
		_, _ = fmt.Fprint(os.Stdout, "\a")
	}
}

func autoLockTickCmd() tea.Cmd {
	return tea.Tick(autoLockTickInterval, func(time.Time) tea.Msg {
		return autoLockTickMsg{}
	})
}

// checkCaptureSoftwareCmd runs a one-shot non-blocking read-only process check when entering
// an active session to warn if screen-capture, overlay, or remote-desktop software is running.
func checkCaptureSoftwareCmd() tea.Cmd {
	return func() tea.Msg {
		return captureCheckMsg{detected: detectCaptureAppsFunc()}
	}
}

// fetchTorCircuitCmd runs veiltor.LogCircuitInfo asynchronously when verbose is active.
func fetchTorCircuitCmd(t *tor.Tor, forceAll bool) tea.Cmd {
	return func() tea.Msg {
		veiltor.LogCircuitInfo(t, forceAll)
		return diag.UpdateMsg{}
	}
}

// fetchCircuitReportCmd runs a read-only Tor circuit query for /circuit [all] without changing verbose state.
func fetchCircuitReportCmd(t *tor.Tor, showAll bool) tea.Cmd {
	return func() tea.Msg {
		lines, errLine := veiltor.QueryCircuitLines(t, false, showAll)
		if errLine != "" {
			lines = append(lines, errLine)
			if diag.IsEnabled() {
				diag.Warn("%s", errLine)
			}
		}
		// Only mirror compact /circuit snapshots into the drawer so /circuit all never floods it.
		if diag.IsEnabled() && !showAll {
			for _, l := range lines {
				if l == errLine {
					continue
				}
				diag.Circuit("%s", l)
			}
		}
		return circuitSnapshotMsg{lines: lines}
	}
}

func startTorCmd(isServer bool) tea.Cmd {
	return func() tea.Msg {
		diag.Debug("starting embedded Tor daemon (isServer=%v)", isServer)
		extractedExe, err := veiltor.Extract(isServer)
		if err != nil {
			return fatalErrorMsg{err: err, context: "Embedded Tor integrity check failed"}
		}
		diag.Debug("extracted tor.exe SHA-256 verified against embedded binary")
		dataDir := veiltor.DataDir(isServer)
		torConf := &tor.StartConf{
			DataDir: dataDir,
			ExePath: extractedExe,
			ExtraArgs: []string{
				"--quiet",
				"--Log", "notice file " + filepath.Join(dataDir, "tor.log"),
			},
		}
		ctx := context.Background()
		t, err := tor.Start(ctx, torConf)
		if err != nil {
			return fatalErrorMsg{err: err, context: "Failed to start Tor daemon"}
		}
		diag.Info("Tor daemon ready")
		veiltor.LogCircuitInfo(t, false)

		return torStartedMsg{tor: t}
	}
}

func createOnionCmd(t *tor.Tor, privateKey ed25519.PrivateKey) tea.Cmd {
	return func() tea.Msg {
		diag.Debug("requesting Tor v3 Onion Service creation (Ed25519 key)")
		listenCtx, listenCancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer listenCancel()
		onion, err := t.Listen(listenCtx, &tor.ListenConf{
			RemotePorts: []int{7777},
			Key:         privateKey,
			Version3:    true,
		})
		if err != nil {
			return fatalErrorMsg{err: err, context: "Failed to create Onion Service"}
		}
		diag.Info("onion service live: %s.onion", onion.ID)
		diag.Info("waiting for incoming connection on port 7777")
		return onionCreatedMsg{onion: onion}
	}
}

// onionGate owns the single Accept() loop for a hosted 1:1 onion service.
// When busy is true (prompt, mismatch warning, or active chat), any extra caller
// immediately receives protocol.BusySentinel ("VEIL-BUSY-v1") instead of hanging.
type onionGate struct {
	busy atomic.Bool
	ch   chan net.Conn
}

func newOnionGate(ln net.Listener) *onionGate {
	g := &onionGate{ch: make(chan net.Conn, 1)}
	go func() {
		defer close(g.ch)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			if !g.busy.CompareAndSwap(false, true) {
				diag.Info("declined incoming connection — host is already busy in a 1:1 session")
				go func(c net.Conn) { _ = protocol.WriteHostBusy(c) }(conn)
				continue
			}
			select {
			case g.ch <- conn:
			default:
				g.busy.Store(false)
				go func(c net.Conn) { _ = protocol.WriteHostBusy(c) }(conn)
			}
		}
	}()
	return g
}

func (g *onionGate) release() {
	if g != nil {
		g.busy.Store(false)
	}
}

func acceptFromGateCmd(gate *onionGate, privateKey ed25519.PrivateKey) tea.Cmd {
	return func() tea.Msg {
		if gate == nil {
			return fatalErrorMsg{err: errors.New("onion listener gate closed"), context: "Failed to accept connection"}
		}
		for conn := range gate.ch {
			hs, err := protocol.PerformHandshake(conn, true, privateKey)
			if err != nil {
				_ = conn.Close()
				diag.Warn("incoming handshake failed (returning to listen): %v", err)
				gate.release()
				continue
			}
			if err := protocol.SendSessionHello(hs.Session, protocol.SessionHello{
				Version: 1,
				Mode:    protocol.Mode1to1,
			}); err != nil {
				_ = conn.Close()
				diag.Warn("failed sending 1:1 session hello (returning to listen): %v", err)
				gate.release()
				continue
			}
			return incomingConnectionMsg{
				conn:           conn,
				sess:           hs.Session,
				peerAddress:    hs.PeerAddress,
				sasCode:        hs.SASCode,
				hexFingerprint: hs.HexFingerprint,
				peerPubB64:     hs.PeerPubB64,
			}
		}
		return fatalErrorMsg{err: errors.New("onion listener closed"), context: "Failed to accept connection"}
	}
}

func dialPeerCmd(t *tor.Tor, targetAddress string, privateKey ed25519.PrivateKey) tea.Cmd {
	return func() tea.Msg {
		diag.Debug("dialing %s.onion through Tor SOCKS proxy", targetAddress)
		dialCtx, dialCancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer dialCancel()
		dialer, err := t.Dialer(dialCtx, nil)
		if err != nil {
			return fatalErrorMsg{err: err, context: "Failed to get tor dialer"}
		}
		conn, err := dialer.DialContext(dialCtx, "tcp", targetAddress+".onion:7777")
		if err != nil {
			return fatalErrorMsg{err: err, context: "Connection failed"}
		}
		diag.Debug("TCP stream established through Tor circuit → beginning handshake")
		hs, err := protocol.PerformHandshake(conn, false, privateKey)
		if err != nil {
			conn.Close()
			if errors.Is(err, protocol.ErrHostBusy) {
				diag.Info("peer declined connection — host is busy in another 1:1 session")
				return fatalErrorMsg{
					err:     errors.New("the peer is currently busy in another active 1:1 session — try again later"),
					context: "Host is busy",
				}
			}
			if errors.Is(err, protocol.ErrRoomFull) {
				diag.Info("room declined connection — room is full, locked, or lobby queue saturated")
				return fatalErrorMsg{
					err:     errors.New("the room is full, locked, or its lobby queue is saturated — try again later"),
					context: "Room unavailable",
				}
			}
			return fatalErrorMsg{err: err, context: "Handshake failed"}
		}
		if hs.PeerAddress != targetAddress {
			conn.Close()
			return fatalErrorMsg{
				err:     fmt.Errorf("expected %s, got %s", targetAddress, hs.PeerAddress),
				context: "MITM DETECTED!",
			}
		}
		hello, err := protocol.ReadSessionHello(hs.Session)
		if err != nil {
			conn.Close()
			return fatalErrorMsg{err: err, context: "Session negotiation failed"}
		}
		if hello.Mode == protocol.ModeRoom {
			diag.Info("detected Ephemeral Group Room on %s.onion (knock=%v, max=%d)", hs.PeerAddress, hello.KnockRequired, hello.MaxPeers)
			return roomDialedMsg{
				conn:           conn,
				sess:           hs.Session,
				peerAddress:    hs.PeerAddress,
				hostPub:        hs.PeerEdPub,
				sasCode:        hs.SASCode,
				hexFingerprint: hs.HexFingerprint,
				peerPubB64:     hs.PeerPubB64,
				knockRequired:  hello.KnockRequired,
				maxPeers:       hello.MaxPeers,
			}
		}

		diag.Debug("waiting for peer acceptance signal (AEAD)...")
		dec, err := protocol.ReadSessionDecision(hs.Session)
		if err != nil {
			conn.Close()
			return fatalErrorMsg{err: err, context: "Dropped while waiting for peer acceptance"}
		}
		if !dec.Accepted {
			conn.Close()
			reason := dec.Reason
			if reason == "" {
				reason = "connection rejected by peer"
			}
			return fatalErrorMsg{err: errors.New(reason), context: "Peer rejected connection"}
		}
		diag.Info("peer accepted → session active")
		return connectedMsg{
			conn:           conn,
			sess:           hs.Session,
			peerAddress:    hs.PeerAddress,
			sasCode:        hs.SASCode,
			hexFingerprint: hs.HexFingerprint,
			peerPubB64:     hs.PeerPubB64,
		}
	}
}

func joinRoomCmd(sess *protocol.SessionConn, myPriv ed25519.PrivateKey, hostPub ed25519.PublicKey, knockRequired bool, passcode []byte) tea.Cmd {
	return func() tea.Msg {
		client, err := room.Join(sess, myPriv, hostPub, knockRequired, passcode, 3*time.Second, 12*time.Second)
		if err != nil {
			if sess != nil {
				_ = sess.Close()
			}
			return fatalErrorMsg{err: err, context: "Could not join room"}
		}
		return roomJoinedMsg{
			client: client,
			roster: client.Roster(),
		}
	}
}

func waitForHubEvent(h *room.Hub) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-h.Events()
		return roomHubEventMsg{ev: ev, ok: ok}
	}
}

func waitForClientEvent(c *room.Client) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-c.Events()
		return roomClientEventMsg{ev: ev, ok: ok}
	}
}

func formatSize(bytes int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)
	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.1f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func renderProgressBar(fileName string, transferred, total int64, startTime time.Time, isSending bool, maxOuterW int) string {
	return renderProgressCard(fileName, transferred, total, startTime, isSending, maxOuterW)
}

func sendFileChunksCmd(sess *protocol.SessionConn, filePath string, ch chan fileProgressMsg) tea.Cmd {
	go func() {
		f, err := os.Open(filePath)
		if err != nil {
			ch <- fileProgressMsg{err: err}
			return
		}
		defer f.Close()

		info, err := f.Stat()
		if err != nil {
			ch <- fileProgressMsg{err: err}
			return
		}

		total := info.Size()
		buf := make([]byte, protocol.FileChunkSize)
		var sent int64

		for {
			n, readErr := f.Read(buf)
			if n > 0 {
				if err := sess.SendFrame(protocol.MsgTypeFileChunk, buf[:n]); err != nil {
					ch <- fileProgressMsg{err: err}
					return
				}
				sent += int64(n)
				ch <- fileProgressMsg{transferred: sent, total: total, isSending: true, done: sent >= total}
			}
			if readErr != nil {
				if readErr == io.EOF {
					if sent < total {
						ch <- fileProgressMsg{transferred: total, total: total, isSending: true, done: true}
					}
				} else {
					ch <- fileProgressMsg{err: readErr}
				}
				break
			}
		}
	}()
	return waitForProgressMsg(ch)
}

func waitForProgressMsg(ch chan fileProgressMsg) tea.Cmd {
	return func() tea.Msg {
		return <-ch
	}
}

func startReader(sess *protocol.SessionConn) chatStream {
	ch := make(chan chatMsg)
	if sess == nil {
		return chatStream{ch: ch}
	}
	go func() {
		for {
			msgType, payload, err := sess.ReadFrame()
			if err != nil {
				if errors.Is(err, protocol.ErrFrameTampered) {
					ch <- chatMsg{content: "[Decryption failed — tampering detected?]", system: true}
					continue
				}
				sess.StopCoverTraffic()
				ch <- chatMsg{content: "[Connection dropped by peer]", system: true, dropped: true}
				return
			}

			switch msgType {
			case protocol.MsgTypeDummy:
				// Cover traffic — silently discard.
				continue

			case protocol.MsgTypeChat:
				ch <- chatMsg{content: string(payload), system: false}

			case protocol.MsgTypeFileOffer:
				var offer protocol.FileOfferPayload
				if err := json.Unmarshal(payload, &offer); err == nil {
					ch <- chatMsg{fileOffer: &offer}
				}

			case protocol.MsgTypeFileResponse:
				if len(payload) > 0 {
					accepted := payload[0] == 0x01
					ch <- chatMsg{fileResponse: &accepted}
				}

			case protocol.MsgTypeFileChunk:
				ch <- chatMsg{fileChunk: payload}
			}
		}
	}()
	return chatStream{ch: ch}
}

func waitForChatMsg(sub chatStream) tea.Cmd {
	return func() tea.Msg {
		return <-sub.ch
	}
}
