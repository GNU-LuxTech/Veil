// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package skull

import (
	"io"
	"os"
	"time"
)

// Options configures the /nuke binary-matrix pirate skull playback.
type Options struct {
	// Writer is the output destination (defaults to os.Stdout).
	Writer io.Writer
	// GlitchDuration is the minimum duration of the glitch/flash phase.
	GlitchDuration time.Duration
	// LaughDuration is how long the open-mouth laugh phase runs after shredding finishes.
	LaughDuration time.Duration
	// RevealInterval paces the display reveal of already-completed real destruction steps.
	RevealInterval time.Duration
	// FPS controls frame rate, clamped to [1, 60].
	FPS int
	// LaughText is the laugh burst emitted from the skull's open mouth.
	LaughText string
	// Banner is displayed beneath the skull during the laugh phase once nuke completes.
	Banner string
	// InitialStatus lists real destruction steps already completed before playback starts.
	InitialStatus []string
	// StatusEvents streams real destruction steps as the background shredder finishes them.
	StatusEvents <-chan string
	// WaitDone, when non-nil, prevents transitioning to the laugh phase (or exiting early on cancel)
	// until the background shredder closes it.
	WaitDone <-chan struct{}
	// Color enables/disables ANSI color codes (nil auto-detects NO_COLOR).
	Color *bool
	// ClearOnExit wipes the screen & scrollback buffer cleanly before returning.
	ClearOnExit bool
	// Center horizontally and vertically centers the skull and status feed in the terminal.
	Center bool
	// Force animates even when Writer is not a TTY (useful for tests).
	Force bool
	// Seed makes the glitch PRNG deterministic when non-zero.
	Seed int64
	// Width and Height optionally override detected terminal dimensions (0 = auto-detect).
	Width  int
	Height int
}

// BoolPtr returns a pointer to v for use with Options.Color.
func BoolPtr(v bool) *bool {
	return &v
}

// NukeOptions returns Veil's canonical /nuke animation preset.
func NukeOptions(initialStatus []string, events <-chan string, waitDone <-chan struct{}) Options {
	return Options{
		Writer:         os.Stdout,
		GlitchDuration: 1800 * time.Millisecond,
		LaughDuration:  1400 * time.Millisecond,
		RevealInterval: 180 * time.Millisecond,
		FPS:            18,
		LaughText:      "AHAHA!",
		Banner:         "NUKE COMPLETE — ALL TRACES ERASED",
		InitialStatus:  initialStatus,
		StatusEvents:   events,
		WaitDone:       waitDone,
		ClearOnExit:    true,
		Center:         true,
	}
}

func normalizeOptions(opts Options) Options {
	if opts.Writer == nil {
		opts.Writer = os.Stdout
	}
	if opts.GlitchDuration < 0 {
		opts.GlitchDuration = 0
	}
	if opts.LaughDuration < 0 {
		opts.LaughDuration = 0
	}
	if opts.RevealInterval <= 0 {
		opts.RevealInterval = 180 * time.Millisecond
	}
	if opts.FPS == 0 {
		opts.FPS = 18
	} else if opts.FPS < 1 {
		opts.FPS = 1
	} else if opts.FPS > 60 {
		opts.FPS = 60
	}
	if opts.LaughText == "" {
		opts.LaughText = "AHAHA!"
	}
	return opts
}

func (o Options) useColor() bool {
	if o.Color != nil {
		return *o.Color
	}
	_, noColor := os.LookupEnv("NO_COLOR")
	return !noColor
}
