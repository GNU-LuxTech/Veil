// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package diag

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

const MaxLines = 500

// Diagnostic log level styles.
var (
	DebugStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Faint(true)
	InfoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("255"))
	CircuitStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))
	WarnStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
	mutedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
)

// Level categorizes diagnostic events for color-coded rendering and visual section spacing.
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelCircuit
	LevelWarn
)

// Tag returns a fixed-width label so messages align cleanly across levels in the drawer.
func (l Level) Tag() string {
	switch l {
	case LevelInfo:
		return "[INFO]   "
	case LevelCircuit:
		return "[CIRCUIT]"
	case LevelWarn:
		return "[WARN]   "
	default:
		return "[DEBUG]  "
	}
}

// Style returns the Lip Gloss color style for the entire log line of this level.
func (l Level) Style() lipgloss.Style {
	switch l {
	case LevelInfo:
		return InfoStyle
	case LevelCircuit:
		return CircuitStyle
	case LevelWarn:
		return WarnStyle
	default:
		return DebugStyle
	}
}

// Entry is a single structured, RAM-only diagnostic record.
type Entry struct {
	Level Level
	TS    string
	Text  string
}

// Plain returns the unstyled timestamped line (e.g., "03:45:12 [INFO]    Tor daemon ready").
func (e Entry) Plain() string {
	return fmt.Sprintf("%s %s %s", e.TS, e.Level.Tag(), e.Text)
}

// UpdateMsg notifies the active Bubble Tea program to refresh the diagnostics drawer.
type UpdateMsg struct{}

// Hub manages RAM-only structured diagnostic entries, circuit deduplication state,
// and cover-traffic counters safely across goroutines. When a Bubble Tea program is attached
// on an interactive stderr TTY, writes stay strictly in RAM and notify the TUI asynchronously
// so raw stderr output never clobbers the alt-screen.
type Hub struct {
	enabled atomic.Bool

	mu           sync.Mutex
	entries      []Entry
	seenCircuits map[string]struct{}
	dummyTx      uint64
	dummyRx      uint64
	prog         *tea.Program
	notifyCh     chan struct{}
	stopCh       chan struct{}
	doneCh       chan struct{}
}

// Default is the process-wide RAM-only diagnostics hub.
var Default = &Hub{}

// IsEnabled reports whether verbose diagnostic capture is currently enabled.
func IsEnabled() bool {
	return Default.enabled.Load()
}

// SetEnabled toggles verbose diagnostic capture safely across goroutines.
func SetEnabled(on bool) {
	Default.enabled.Store(on)
}

// isStderrTTY reports whether os.Stderr is attached to an interactive terminal.
func isStderrTTY() bool {
	if os.Stderr == nil {
		return false
	}
	fd := os.Stderr.Fd()
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}

// AttachProgram binds the active Bubble Tea program and starts a single coalescing
// dispatcher goroutine so logging calls and cover-traffic increments never block callers
// or spawn unbounded goroutines.
func AttachProgram(p *tea.Program) {
	DetachProgram()
	if p == nil {
		return
	}
	notifyCh := make(chan struct{}, 1)
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})

	Default.mu.Lock()
	Default.prog = p
	Default.notifyCh = notifyCh
	Default.stopCh = stopCh
	Default.doneCh = doneCh
	Default.mu.Unlock()

	go func() {
		defer close(doneCh)
		for {
			select {
			case <-stopCh:
				return
			case <-notifyCh:
				p.Send(UpdateMsg{})
			}
		}
	}()
}

// DetachProgram cleanly stops the UI dispatcher goroutine and detaches the Bubble Tea program.
func DetachProgram() {
	Default.mu.Lock()
	stopCh := Default.stopCh
	doneCh := Default.doneCh
	Default.prog = nil
	Default.notifyCh = nil
	Default.stopCh = nil
	Default.doneCh = nil
	Default.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if doneCh != nil {
		<-doneCh
	}
}

func (h *Hub) signalLocked() {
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
func (h *Hub) LogLevel(level Level, format string, args ...interface{}) {
	if !h.enabled.Load() {
		return
	}
	entry := Entry{
		Level: level,
		TS:    time.Now().Format("15:04:05"),
		Text:  fmt.Sprintf(format, args...),
	}

	h.mu.Lock()
	if len(h.entries) >= MaxLines {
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
		fmt.Fprintln(os.Stderr, entry.Level.Style().Render(entry.Plain()))
	}
}

// MarkCircuitSeen records a circuit signature and returns true if this is the first time
// it has been logged in the current session. Prevents automatic snapshots from repeating
// identical GENERAL Tor circuits across startup, onion creation, and connect.
func (h *Hub) MarkCircuitSeen(sig string) bool {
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
func (h *Hub) IncDummyTx() {
	h.mu.Lock()
	h.dummyTx++
	if h.enabled.Load() {
		h.signalLocked()
	}
	h.mu.Unlock()
}

// IncDummyRx increments the received cover-traffic frame counter and nudges the drawer header.
func (h *Hub) IncDummyRx() {
	h.mu.Lock()
	h.dummyRx++
	if h.enabled.Load() {
		h.signalLocked()
	}
	h.mu.Unlock()
}

// Snapshot returns a copy of the buffered structured entries and cover-traffic counters.
func (h *Hub) Snapshot() (entries []Entry, dummyTx, dummyRx uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.entries) > 0 {
		entries = make([]Entry, len(h.entries))
		copy(entries, h.entries)
	}
	return entries, h.dummyTx, h.dummyRx
}

// ClearLogs scrubs all buffered diagnostic entries and circuit dedup state in RAM
// while keeping verbose mode state and session cover-traffic counters intact.
func (h *Hub) ClearLogs() {
	h.mu.Lock()
	for i := range h.entries {
		h.entries[i] = Entry{}
	}
	h.entries = nil
	for k := range h.seenCircuits {
		delete(h.seenCircuits, k)
	}
	h.seenCircuits = nil
	h.signalLocked()
	h.mu.Unlock()
}

// Wipe clears all buffered diagnostic entries, circuit dedup state, and cover-traffic counters in RAM.
func (h *Hub) Wipe() {
	h.mu.Lock()
	for i := range h.entries {
		h.entries[i] = Entry{}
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

// FormatEntries renders structured diagnostic entries with per-level color styling
// and inserts 1 blank separator line whenever the log category changes for readability.
func FormatEntries(entries []Entry, wrapW int) string {
	if len(entries) == 0 {
		return mutedStyle.Render("No diagnostic events yet. Waiting for Tor / session activity...")
	}
	if wrapW < 20 {
		wrapW = 76
	}
	rendered := make([]string, 0, len(entries)+8)
	for i, e := range entries {
		if i > 0 && e.Level != entries[i-1].Level {
			rendered = append(rendered, "")
		}
		rendered = append(rendered, e.Level.Style().Copy().Width(wrapW).Render(e.Plain()))
	}
	return strings.Join(rendered, "\n")
}

// Categorized logging helpers — never pass raw secret material (keys, shared secrets,
// passphrases, or chat plaintext).
func Info(format string, args ...interface{})    { Default.LogLevel(LevelInfo, format, args...) }
func Circuit(format string, args ...interface{}) { Default.LogLevel(LevelCircuit, format, args...) }
func Debug(format string, args ...interface{})   { Default.LogLevel(LevelDebug, format, args...) }
func Warn(format string, args ...interface{})    { Default.LogLevel(LevelWarn, format, args...) }

// ShortHex returns the first n bytes of b encoded as upper-case hex, followed by "...".
// Used to show a non-secret identifier without leaking full key material.
func ShortHex(b []byte, n int) string {
	if len(b) > n {
		b = b[:n]
	}
	return strings.ToUpper(hex.EncodeToString(b)) + "..."
}
