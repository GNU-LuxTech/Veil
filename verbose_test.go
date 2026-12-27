package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestVerboseHubRingBufferCapAndWipe(t *testing.T) {
	origVerbose := isVerboseEnabled()
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}
	os.Stderr = w
	vHub.Wipe()
	setVerboseEnabled(true)
	t.Cleanup(func() {
		_ = w.Close()
		_ = r.Close()
		os.Stderr = origStderr
		setVerboseEnabled(origVerbose)
		vHub.Wipe()
	})

	// Drain stderr pipe so writes never block when buffer exceeds OS pipe capacity.
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := r.Read(buf); err != nil {
				return
			}
		}
	}()

	const total = verboseMaxLines + 150
	for i := 0; i < total; i++ {
		vlog("event #%d", i)
	}
	vHub.IncDummyTx()
	vHub.IncDummyTx()
	vHub.IncDummyRx()

	entries, dTx, dRx := vHub.Snapshot()
	if len(entries) != verboseMaxLines {
		t.Fatalf("len(entries) = %d, want %d", len(entries), verboseMaxLines)
	}
	if dTx != 2 || dRx != 1 {
		t.Fatalf("cover counters = (%d, %d), want (2, 1)", dTx, dRx)
	}

	tsPattern := regexp.MustCompile(`^\d{2}:\d{2}:\d{2} \[DEBUG\]   event #\d+$`)
	firstLine := entries[0].Plain()
	lastLine := entries[len(entries)-1].Plain()
	if !tsPattern.MatchString(firstLine) {
		t.Fatalf("first buffered line has unexpected format: %q", firstLine)
	}
	if !strings.HasSuffix(firstLine, fmt.Sprintf("event #%d", total-verboseMaxLines)) {
		t.Fatalf("oldest retained line = %q, want suffix event #%d", firstLine, total-verboseMaxLines)
	}
	if !strings.HasSuffix(lastLine, fmt.Sprintf("event #%d", total-1)) {
		t.Fatalf("newest retained line = %q, want suffix event #%d", lastLine, total-1)
	}

	vHub.Wipe()
	entries, dTx, dRx = vHub.Snapshot()
	if len(entries) != 0 || dTx != 0 || dRx != 0 {
		t.Fatalf("expected empty hub after Wipe, got entries=%d tx=%d rx=%d", len(entries), dTx, dRx)
	}
}

func TestVerboseDrawerToggleAndLayout(t *testing.T) {
	origVerbose := isVerboseEnabled()
	vHub.Wipe()
	setVerboseEnabled(false)
	t.Cleanup(func() {
		setVerboseEnabled(origVerbose)
		vHub.Wipe()
	})

	m := initialModel(map[string]Contact{}, false)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(uiModel)

	// Verify screen gating: only session screens support the drawer.
	sessionStates := []appState{StateLoading, StatePrompt, StateKeyMismatchWarning, StateChat, StateFatalError}
	for _, st := range sessionStates {
		m.state = st
		if !m.supportsVerboseDrawer() {
			t.Fatalf("expected supportsVerboseDrawer() == true for state %v", st)
		}
	}
	preSessionStates := []appState{StateSplash, StateCreatePassphrase, StateEnterPassphrase, StateChangePassphrase, StateMainMenu, StateInputAddress}
	for _, st := range preSessionStates {
		m.state = st
		if m.supportsVerboseDrawer() {
			t.Fatalf("expected supportsVerboseDrawer() == false for state %v", st)
		}
	}

	// In StateChat, Ctrl+L is a no-op when verbose mode is OFF (must not activate verbose on the fly).
	m.state = StateChat
	m.recalcLayout()
	fullChatH := m.viewport.Height
	if m.showVerboseDrawer || isVerboseEnabled() {
		t.Fatalf("expected drawer and verbose disabled initially")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	if m.showVerboseDrawer || isVerboseEnabled() {
		t.Fatalf("expected Ctrl+L to be a no-op when verbose mode is off")
	}
	if m.viewport.Height != fullChatH {
		t.Fatalf("expected chat viewport height unchanged (%d), got %d", fullChatH, m.viewport.Height)
	}

	// Bare /verbose prints usage locally and never changes state.
	m.textarea.SetValue("/verbose")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.showVerboseDrawer || isVerboseEnabled() {
		t.Fatalf("expected bare /verbose not to change verbose or drawer state")
	}
	if !strings.Contains(strings.Join(m.messages, "\n"), "Usage: /verbose on | off") {
		t.Fatalf("expected usage hint for bare /verbose")
	}

	// /verbose on turns on-the-fly verbose ON and opens the drawer.
	m.textarea.SetValue("/verbose on")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if !m.showVerboseDrawer || !isVerboseEnabled() {
		t.Fatalf("expected /verbose on to enable verbose mode and open drawer")
	}
	if m.viewport.Height >= fullChatH {
		t.Fatalf("expected chat viewport height (%d) to shrink below full height (%d)", m.viewport.Height, fullChatH)
	}
	if !strings.Contains(m.View(), "DIAGNOSTICS (-v)") {
		t.Fatalf("expected diagnostics drawer header in StateChat View()")
	}

	// Calling /verbose on again while already active must NEVER close the drawer.
	m.textarea.SetValue("/verbose on")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if !m.showVerboseDrawer || !isVerboseEnabled() {
		t.Fatalf("expected repeated /verbose on to keep drawer open and verbose enabled")
	}

	// Ctrl+L hides ONLY the drawer container while keeping verbose capture active.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	if m.showVerboseDrawer {
		t.Fatalf("expected Ctrl+L to hide drawer container")
	}
	if !isVerboseEnabled() {
		t.Fatalf("expected verbose capture to stay enabled while drawer is hidden by Ctrl+L")
	}
	if m.viewport.Height != fullChatH {
		t.Fatalf("expected chat viewport height restored to %d while drawer is hidden, got %d", fullChatH, m.viewport.Height)
	}

	// Events logged while hidden are captured and visible when Ctrl+L re-opens the drawer.
	vlog("captured while hidden")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	if !m.showVerboseDrawer || !isVerboseEnabled() {
		t.Fatalf("expected second Ctrl+L to re-open drawer container")
	}
	if !strings.Contains(m.View(), "captured while hidden") {
		t.Fatalf("expected line logged while hidden to appear upon re-opening drawer")
	}

	// Hide with Ctrl+L, then /verbose on must re-open the drawer (never disable verbose).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(uiModel)
	m.textarea.SetValue("/verbose on")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if !m.showVerboseDrawer || !isVerboseEnabled() {
		t.Fatalf("expected /verbose on after Ctrl+L hide to re-open drawer without disabling verbose")
	}

	// /verbose off disables verbose mode AND closes the drawer.
	m.textarea.SetValue("/verbose off")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if m.showVerboseDrawer || isVerboseEnabled() {
		t.Fatalf("expected /verbose off to disable verbose mode and close drawer")
	}
	if m.viewport.Height != fullChatH {
		t.Fatalf("expected chat viewport height restored to %d, got %d", fullChatH, m.viewport.Height)
	}
}

func TestVerboseDrawerTabFocusAndScroll(t *testing.T) {
	origVerbose := isVerboseEnabled()
	vHub.Wipe()
	setVerboseEnabled(true)
	t.Cleanup(func() {
		setVerboseEnabled(origVerbose)
		vHub.Wipe()
	})

	for i := 0; i < 40; i++ {
		vlog("trace line %d", i)
	}

	m := initialModel(map[string]Contact{}, false)
	m.state = StateChat
	m.showVerboseDrawer = true
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(uiModel)
	m.syncVerboseViewport()

	if m.chatFocus != FocusInput || !m.verboseAutoTail {
		t.Fatalf("expected initial chatFocus=FocusInput, autoTail=true")
	}

	// First Tab moves Input -> Chat; second Tab moves Chat -> Diagnostics and blurs textarea.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	if m.chatFocus != FocusChat {
		t.Fatalf("expected first Tab to focus Chat Box, got %v", m.chatFocus)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(uiModel)
	if m.chatFocus != FocusDiagnostics {
		t.Fatalf("expected second Tab to focus Diagnostics drawer, got %v", m.chatFocus)
	}
	if m.textarea.Focused() {
		t.Fatalf("expected chat textarea blurred while diagnostics drawer is focused")
	}

	// PageUp scrolls up and pauses auto-tail.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = updated.(uiModel)
	if m.verboseAutoTail {
		t.Fatalf("expected verboseAutoTail=false after PgUp")
	}
	if !strings.Contains(m.View(), "PAUSED") {
		t.Fatalf("expected PAUSED badge in drawer header while scrolled up")
	}

	// End jumps to bottom and resumes auto-tail.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	m = updated.(uiModel)
	if !m.verboseAutoTail {
		t.Fatalf("expected verboseAutoTail=true after End")
	}

	// Esc returns focus directly to chat Input Box.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(uiModel)
	if m.chatFocus != FocusInput {
		t.Fatalf("expected Esc to return focus from drawer to FocusInput, got %v", m.chatFocus)
	}
	if !m.textarea.Focused() {
		t.Fatalf("expected chat textarea refocused after Esc")
	}
}

func TestFramingVerboseSanitizedMetadataAndDummyCounts(t *testing.T) {
	origVerbose := isVerboseEnabled()
	vHub.Wipe()
	setVerboseEnabled(true)
	t.Cleanup(func() {
		setVerboseEnabled(origVerbose)
		vHub.Wipe()
	})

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
		t.Fatalf("handshake failed: %v", err)
	}
	sSess := <-sCh
	if sSess == nil {
		t.Fatalf("server handshake failed")
	}

	// Clear handshake traces to inspect pure framing behavior.
	vHub.Wipe()

	const secretMsg = "TOP-SECRET-CHAT-TEXT-DO-NOT-LOG"
	errCh := make(chan error, 1)
	go func() {
		if err := cSess.SendFrame(MsgTypeChat, []byte(secretMsg)); err != nil {
			errCh <- err
			return
		}
		errCh <- cSess.SendFrame(MsgTypeDummy, nil)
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

	entries, dTx, dRx := vHub.Snapshot()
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

func TestPanicWipesVerboseHub(t *testing.T) {
	origVerbose := isVerboseEnabled()
	prevExit := panicExitFunc
	prevOut := panicOut
	prevClip := panicClearClipboardFunc
	var out bytes.Buffer
	panicExitFunc = func(int) {}
	panicOut = &out
	panicClearClipboardFunc = func() error { return nil }
	vHub.Wipe()
	setVerboseEnabled(true)
	t.Cleanup(func() {
		panicExitFunc = prevExit
		panicOut = prevOut
		panicClearClipboardFunc = prevClip
		setVerboseEnabled(origVerbose)
		vHub.Wipe()
	})

	vlog("sensitive session trace entry")
	vHub.IncDummyTx()
	vHub.IncDummyRx()

	m := initialModel(map[string]Contact{}, false)
	m.showVerboseDrawer = true
	m.syncVerboseViewport()

	executePanic(&m, false)

	entries, dTx, dRx := vHub.Snapshot()
	if len(entries) != 0 || dTx != 0 || dRx != 0 {
		t.Fatalf("expected executePanic to wipe vHub, got entries=%d tx=%d rx=%d", len(entries), dTx, dRx)
	}
	if m.verboseDummyTx != 0 || m.verboseDummyRx != 0 || m.chatFocus != FocusInput {
		t.Fatalf("expected model verbose state cleared on panic")
	}
}

func TestCircuitParserAndReadOnlyCommand(t *testing.T) {
	origVerbose := isVerboseEnabled()
	vHub.Wipe()
	setVerboseEnabled(false)
	t.Cleanup(func() {
		setVerboseEnabled(origVerbose)
		vHub.Wipe()
	})

	raw := "12 LAUNCHED $AAAA111122223333~init BUILD_FLAGS=NEED_CAPACITY PURPOSE=GENERAL\n" +
		"13 BUILT $1111222233334444~MyGuard,$4444555566667777~BgMid,$88889999AAAABBBB~BgExit PURPOSE=GENERAL\n" +
		"14 BUILT $1111222233334444~MyGuard,$CCCCDDDDEEEEFFFF~HsMid,$9999888877776666~HsDir PURPOSE=HS_SERVICE_HSDIR\n" +
		"15 BUILT $1111222233334444~MyGuard,$2222333344445555~MidRelay,$3333444455556666~RendPoint BUILD_FLAGS=IS_INTERNAL PURPOSE=HS_SERVICE_REND\n"

	// Default filtered view shows only the active HS_SERVICE_REND in compact 1-line format + 1-line background summary.
	parsed := parseTorCircuitStatus(raw, false, false)
	joined := strings.Join(parsed, "\n")
	if !strings.Contains(joined, "#15 [HS_SERVICE_REND]  MyGuard (11112222) → MidRelay (22223333) → RendPoint (33334444)") {
		t.Fatalf("expected compact 1-line rendezvous circuit, got:\n%s", joined)
	}
	if !strings.Contains(joined, "+ 2 background Tor circuits (GENERAL: 1, HS_SERVICE_HSDIR: 1)") {
		t.Fatalf("expected background circuit summary line, got:\n%s", joined)
	}
	if strings.Contains(joined, "#13 [GENERAL]") || strings.Contains(joined, "#14 [HS_SERVICE_HSDIR]") {
		t.Fatalf("expected background circuits filtered out of default view:\n%s", joined)
	}
	if !strings.Contains(joined, "peer's circuit is not visible") {
		t.Fatalf("expected privacy note in parsed circuit status")
	}

	// showAll = true (/circuit all) lists every built circuit in compact 1-line format.
	allParsed := parseTorCircuitStatus(raw, false, true)
	allJoined := strings.Join(allParsed, "\n")
	for _, want := range []string{"#13 [GENERAL]", "#14 [HS_SERVICE_HSDIR]", "#15 [HS_SERVICE_REND]"} {
		if !strings.Contains(allJoined, want) {
			t.Fatalf("expected %s in /circuit all output:\n%s", want, allJoined)
		}
	}

	// Early bootstrap fallback (only GENERAL circuits) shows 1 GENERAL circuit + background count.
	bootRaw := "10 BUILT $1111222233334444~MyGuard,$2222333344445555~MidA,$3333444455556666~ExitA PURPOSE=GENERAL\n" +
		"11 BUILT $1111222233334444~MyGuard,$4444555566667777~MidB,$5555666677778888~ExitB PURPOSE=GENERAL\n"
	bootParsed := parseTorCircuitStatus(bootRaw, false, false)
	bootJoined := strings.Join(bootParsed, "\n")
	if !strings.Contains(bootJoined, "#10 [GENERAL]") || strings.Contains(bootJoined, "#11 [GENERAL]") {
		t.Fatalf("expected single GENERAL fallback circuit during early boot:\n%s", bootJoined)
	}

	// Dedup mode logs circuit #15 once, then suppresses identical repeats until wiped or forceAll.
	firstDedup := parseTorCircuitStatus(raw, true, false)
	if len(firstDedup) == 0 {
		t.Fatalf("expected first dedup parse to return circuit #15")
	}
	secondDedup := parseTorCircuitStatus(raw, true, false)
	if len(secondDedup) != 0 {
		t.Fatalf("expected second dedup parse to skip already-seen circuit #15, got %v", secondDedup)
	}
	vHub.Wipe()
	afterWipe := parseTorCircuitStatus(raw, true, false)
	if len(afterWipe) == 0 {
		t.Fatalf("expected circuit #15 logged again after vHub.Wipe()")
	}

	empty := parseTorCircuitStatus("9 EXTENDED $AAAA~guard PURPOSE=GENERAL\n", false, false)
	if len(empty) != 1 || !strings.Contains(empty[0], "no BUILT Tor circuits yet") {
		t.Fatalf("expected explicit empty-circuit status, got %v", empty)
	}

	// Receiving circuitSnapshotMsg prints into chat without changing verbose or drawer state.
	m := initialModel(map[string]Contact{}, false)
	m.state = StateChat
	updated, _ := m.Update(circuitSnapshotMsg{lines: parsed})
	m = updated.(uiModel)
	if m.showVerboseDrawer || isVerboseEnabled() {
		t.Fatalf("expected /circuit snapshot not to open drawer or enable verbose mode")
	}
	chatLog := strings.Join(m.messages, "\n")
	if !strings.Contains(chatLog, "Tor Circuit Snapshot:") || !strings.Contains(chatLog, "MyGuard (11112222)") {
		t.Fatalf("expected circuit snapshot in chat messages, got:\n%s", chatLog)
	}

	// Invalid /circuit argument prints local usage hint without touching Tor or state.
	m.textarea.SetValue("/circuit bogus")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(uiModel)
	if !strings.Contains(strings.Join(m.messages, "\n"), "Usage: /circuit [all]") {
		t.Fatalf("expected usage hint for invalid /circuit arg")
	}
}

func TestVerboseLevelsPaddingAndTags(t *testing.T) {
	origVerbose := isVerboseEnabled()
	vHub.Wipe()
	setVerboseEnabled(true)
	t.Cleanup(func() {
		setVerboseEnabled(origVerbose)
		vHub.Wipe()
	})

	vlogInfo("verbose mode enabled")
	vlogCircuit("#15 [HS_SERVICE_REND]  MyGuard (11112222) → MidRelay (22223333) → RendPoint (33334444)")
	vlogCircuit("+ 2 background Tor circuits (GENERAL: 2) — /circuit all for full list")
	vlogDebug("performing X25519 ECDH key exchange")
	vlogWarn("RX frame rejected: Poly1305 MAC verification failed")

	entries, _, _ := vHub.Snapshot()
	out := formatVerboseEntries(entries, 120)
	for _, want := range []string{"[INFO]", "[CIRCUIT]", "[DEBUG]", "[WARN]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %s tag in formatted drawer output:\n%s", want, out)
		}
	}
	// Expect 3 blank separator lines across INFO->CIRCUIT, CIRCUIT->DEBUG, and DEBUG->WARN.
	blankCount := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			blankCount++
		}
	}
	if blankCount < 3 {
		t.Fatalf("expected at least 3 blank separator lines between category transitions, got %d:\n%s", blankCount, out)
	}
}
