package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-isatty"
)

const verboseMaxLines = 500

// logLevel categorizes diagnostic events for color-coded rendering and visual section spacing.
type logLevel int

const (
	logDebug logLevel = iota
	logInfo
	logCircuit
	logWarn
)

// Tag returns a fixed-width label so messages align cleanly across levels in the drawer.
func (l logLevel) Tag() string {
	switch l {
	case logInfo:
		return "[INFO]   "
	case logCircuit:
		return "[CIRCUIT]"
	case logWarn:
		return "[WARN]   "
	default:
		return "[DEBUG]  "
	}
}

// Style returns the Lipgloss color style for the entire log line of this level.
func (l logLevel) Style() lipgloss.Style {
	switch l {
	case logInfo:
		return verboseInfoStyle
	case logCircuit:
		return verboseCircuitStyle
	case logWarn:
		return verboseWarnStyle
	default:
		return verboseStyle
	}
}

// verboseEntry is a single structured, RAM-only diagnostic record.
type verboseEntry struct {
	level logLevel
	ts    string
	text  string
}

// Plain returns the unstyled timestamped line (e.g., "03:45:12 [INFO]    Tor daemon ready").
func (e verboseEntry) Plain() string {
	return fmt.Sprintf("%s %s %s", e.ts, e.level.Tag(), e.text)
}

// verboseUpdateMsg notifies the active Bubble Tea program to refresh the diagnostics drawer.
type verboseUpdateMsg struct{}

// verboseHub manages RAM-only structured diagnostic entries, circuit deduplication state,
// and cover-traffic counters safely across goroutines. When a Bubble Tea program is attached
// on an interactive stderr TTY, writes stay strictly in RAM and notify the TUI asynchronously
// so raw stderr output never clobbers the alt-screen.
type verboseHub struct {
	enabled atomic.Bool

	mu           sync.Mutex
	entries      []verboseEntry
	seenCircuits map[string]struct{}
	dummyTx      uint64
	dummyRx      uint64
	prog         *tea.Program
	notifyCh     chan struct{}
	stopCh       chan struct{}
	doneCh       chan struct{}
}

var vHub = &verboseHub{}

// isVerboseEnabled reports whether verbose diagnostic capture is currently enabled.
func isVerboseEnabled() bool {
	return vHub.enabled.Load()
}

// setVerboseEnabled toggles verbose diagnostic capture safely across goroutines.
func setVerboseEnabled(on bool) {
	vHub.enabled.Store(on)
}

// isStderrTTY reports whether os.Stderr is attached to an interactive terminal.
func isStderrTTY() bool {
	if os.Stderr == nil {
		return false
	}
	fd := os.Stderr.Fd()
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}

// attachVerboseProgram binds the active Bubble Tea program and starts a single coalescing
// dispatcher goroutine so vlog* calls and cover-traffic increments never block callers or
// spawn unbounded goroutines.
func attachVerboseProgram(p *tea.Program) {
	detachVerboseProgram()
	if p == nil {
		return
	}
	notifyCh := make(chan struct{}, 1)
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})

	vHub.mu.Lock()
	vHub.prog = p
	vHub.notifyCh = notifyCh
	vHub.stopCh = stopCh
	vHub.doneCh = doneCh
	vHub.mu.Unlock()

	go func() {
		defer close(doneCh)
		for {
			select {
			case <-stopCh:
				return
			case <-notifyCh:
				p.Send(verboseUpdateMsg{})
			}
		}
	}()
}

// detachVerboseProgram cleanly stops the UI dispatcher goroutine and detaches the Bubble Tea program.
func detachVerboseProgram() {
	vHub.mu.Lock()
	stopCh := vHub.stopCh
	doneCh := vHub.doneCh
	vHub.prog = nil
	vHub.notifyCh = nil
	vHub.stopCh = nil
	vHub.doneCh = nil
	vHub.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if doneCh != nil {
		<-doneCh
	}
}

func (h *verboseHub) signalLocked() {
	if h.notifyCh == nil {
		return
	}
	select {
	case h.notifyCh <- struct{}{}:
	default:
	}
}

// LogLevel appends a timestamped, categorized diagnostic entry to the bounded RAM ring buffer,
// signals the active TUI if attached, and mirrors to os.Stderr only when no TUI is attached
// or stderr is redirected/piped.
func (h *verboseHub) LogLevel(level logLevel, format string, args ...interface{}) {
	if !h.enabled.Load() {
		return
	}
	entry := verboseEntry{
		level: level,
		ts:    time.Now().Format("15:04:05"),
		text:  fmt.Sprintf(format, args...),
	}

	h.mu.Lock()
	if len(h.entries) >= verboseMaxLines {
		copy(h.entries, h.entries[1:])
		h.entries[len(h.entries)-1] = entry
	} else {
		h.entries = append(h.entries, entry)
	}
	hasProg := h.prog != nil
	h.signalLocked()
	h.mu.Unlock()

	// Mirror to stderr only outside the TUI (CLI/tests) or when stderr is redirected/piped (non-TTY).
	if !hasProg || !isStderrTTY() {
		fmt.Fprintln(os.Stderr, entry.level.Style().Render(entry.Plain()))
	}
}

// MarkCircuitSeen records a circuit signature and returns true if this is the first time
// it has been logged in the current session. Prevents automatic snapshots from repeating
// identical GENERAL Tor circuits across startup, onion creation, and connect.
func (h *verboseHub) MarkCircuitSeen(sig string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seenCircuits == nil {
		h.seenCircuits = make(map[string]struct{})
	}
	if _, exists := h.seenCircuits[sig]; exists {
		return false
	}
	h.seenCircuits[sig] = struct{}{}
	return true
}

// IncDummyTx increments the sent cover-traffic frame counter and nudges the drawer header.
func (h *verboseHub) IncDummyTx() {
	h.mu.Lock()
	h.dummyTx++
	if h.enabled.Load() {
		h.signalLocked()
	}
	h.mu.Unlock()
}

// IncDummyRx increments the received cover-traffic frame counter and nudges the drawer header.
func (h *verboseHub) IncDummyRx() {
	h.mu.Lock()
	h.dummyRx++
	if h.enabled.Load() {
		h.signalLocked()
	}
	h.mu.Unlock()
}

// Snapshot returns a copy of the buffered structured entries and cover-traffic counters.
func (h *verboseHub) Snapshot() (entries []verboseEntry, dummyTx, dummyRx uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.entries) > 0 {
		entries = make([]verboseEntry, len(h.entries))
		copy(entries, h.entries)
	}
	return entries, h.dummyTx, h.dummyRx
}

// Wipe clears all buffered diagnostic entries, circuit dedup state, and cover-traffic counters in RAM.
func (h *verboseHub) Wipe() {
	h.mu.Lock()
	for i := range h.entries {
		h.entries[i] = verboseEntry{}
	}
	h.entries = nil
	for k := range h.seenCircuits {
		delete(h.seenCircuits, k)
	}
	h.seenCircuits = nil
	h.dummyTx = 0
	h.dummyRx = 0
	h.signalLocked()
	h.mu.Unlock()
}

// Categorized logging helpers — never pass raw secret material (keys, shared secrets,
// passphrases, or chat plaintext).
func vlogInfo(format string, args ...interface{})    { vHub.LogLevel(logInfo, format, args...) }
func vlogCircuit(format string, args ...interface{}) { vHub.LogLevel(logCircuit, format, args...) }
func vlogDebug(format string, args ...interface{})   { vHub.LogLevel(logDebug, format, args...) }
func vlogWarn(format string, args ...interface{})    { vHub.LogLevel(logWarn, format, args...) }

// vlog emits a [DEBUG] diagnostic entry (alias for vlogDebug).
func vlog(format string, args ...interface{}) { vHub.LogLevel(logDebug, format, args...) }

// shortHex returns the first n bytes of b encoded as upper-case hex, followed by "...".
// Used to show a non-secret identifier without leaking full key material.
func shortHex(b []byte, n int) string {
	if len(b) > n {
		b = b[:n]
	}
	return strings.ToUpper(hex.EncodeToString(b)) + "..."
}
