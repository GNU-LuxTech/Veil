// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package skull

import (
	"context"
	"io"
	"math/rand/v2"
	"strings"
	"time"
)

const ansiClearScreenAndScrollback = "\x1b[2J\x1b[3J\x1b[H"

var glitchChars = []rune{'#', '@', '%', '&', '$', '!', '?', 'X', '*'}

// Play runs the two-phase TrueColor binary-matrix pirate skull animation while streaming
// real completed destruction status lines beneath the skull:
//  1. Glitch/flash phase — runs at least opts.GlitchDuration AND waits until opts.WaitDone
//     is closed (and every real status line has been revealed).
//  2. Open-mouth laugh phase — emits opts.LaughText with opts.Banner for opts.LaughDuration.
//
// Safety invariant: even if ctx is canceled mid-playback, Play always waits for opts.WaitDone
// before returning so background disk shredding is never cut short.
func Play(ctx context.Context, opts Options) error {
	opts = normalizeOptions(opts)
	restore, isTTY := enableVirtualTerminal(opts.Writer)

	waitForBarrier := func() {
		if opts.WaitDone != nil {
			<-opts.WaitDone
		}
	}

	if !isTTY && !opts.Force {
		waitForBarrier()
		if opts.ClearOnExit {
			_, _ = io.WriteString(opts.Writer, ansiClearScreenAndScrollback)
		}
		restore()
		return nil
	}

	termW, termH := opts.Width, opts.Height
	if termW <= 0 || termH <= 0 {
		dw, dh := terminalSize(opts.Writer)
		if termW <= 0 {
			termW = dw
		}
		if termH <= 0 {
			termH = dh
		}
	}

	colorEnabled := opts.useColor()

	// Always restore cursor, attributes, and terminal mode; clear screen & scrollback if requested.
	defer func() {
		waitForBarrier()
		var cleanup strings.Builder
		if opts.ClearOnExit {
			cleanup.WriteString(ansiClearScreenAndScrollback)
		}
		cleanup.WriteString("\x1b[0m\x1b[?25h")
		_, _ = io.WriteString(opts.Writer, cleanup.String())
		restore()
	}()

	if _, err := io.WriteString(opts.Writer, ansiClearScreenAndScrollback+"\x1b[?25l"); err != nil {
		return err
	}

	var rng *rand.Rand
	if opts.Seed != 0 {
		rng = rand.New(rand.NewPCG(uint64(opts.Seed), uint64(opts.Seed)^0x9e3779b97f4a7c15))
	} else {
		now := uint64(time.Now().UnixNano())
		rng = rand.New(rand.NewPCG(now, now^0x517cc1b727220a95))
	}

	bits := newBinaryMatrix(artHeight, skullWidth, rng)

	// Queue of real completed steps waiting to be revealed sequentially beneath the skull.
	completedQueue := append([]string(nil), opts.InitialStatus...)
	var revealed []string
	lastReveal := time.Time{}

	eventsCh := opts.StatusEvents
	drainEvents := func() {
		if eventsCh == nil {
			return
		}
		for {
			select {
			case ev, ok := <-eventsCh:
				if !ok {
					eventsCh = nil
					return
				}
				if ev != "" {
					completedQueue = append(completedQueue, ev)
				}
			default:
				return
			}
		}
	}

	advanceReveal := func(now time.Time) {
		drainEvents()
		if len(revealed) < len(completedQueue) {
			if lastReveal.IsZero() || now.Sub(lastReveal) >= opts.RevealInterval {
				revealed = append(revealed, completedQueue[len(revealed)])
				lastReveal = now
			}
		}
	}

	waitDoneClosed := func() bool {
		if opts.WaitDone == nil {
			return true
		}
		select {
		case <-opts.WaitDone:
			return true
		default:
			return false
		}
	}

	// Compute adaptive vertical layout that never overflows or scrolls termH.
	statusSlots := 0
	if len(opts.InitialStatus) > 0 || opts.StatusEvents != nil || opts.Banner != "" {
		avail := termH - artHeight - 1
		if avail < 1 {
			avail = 1
		}
		if avail > 9 {
			avail = 9
		}
		statusSlots = avail
	}
	totalBlockH := artHeight
	if statusSlots > 0 {
		totalBlockH += 1 + statusSlots
	}

	padLeft := 0
	padTop := 0
	if opts.Center {
		if termW > canvasWidth {
			padLeft = (termW - canvasWidth) / 2
		}
		if termH > totalBlockH {
			padTop = (termH - totalBlockH) / 2
		}
	}

	writeFrame := func(artLines []string, banner string, showBanner bool) error {
		var out strings.Builder
		out.Grow((artHeight + statusSlots + padTop + 4) * (canvasWidth + padLeft + 24))
		out.WriteString("\x1b[H")

		for i := 0; i < padTop; i++ {
			out.WriteString("\x1b[2K\n")
		}

		leftSpaces := strings.Repeat(" ", padLeft)
		for i, line := range artLines {
			out.WriteString("\x1b[2K")
			out.WriteString(leftSpaces)
			out.WriteString(line)
			if i < len(artLines)-1 || statusSlots > 0 {
				out.WriteByte('\n')
			}
		}

		if statusSlots > 0 {
			// Blank spacer row between skull and live destruction feed.
			out.WriteString("\x1b[2K\n")

			// Assemble visible status lines (rolling tail when more lines than slots).
			lines := make([]string, 0, statusSlots)
			if showBanner && banner != "" {
				// Reserve bottom slot for the completion banner.
				maxLogSlots := statusSlots - 1
				if maxLogSlots > 0 && len(revealed) > 0 {
					start := 0
					if len(revealed) > maxLogSlots {
						start = len(revealed) - maxLogSlots
					}
					for _, s := range revealed[start:] {
						lines = append(lines, formatStatusLine(s, colorEnabled))
					}
				}
				lines = append(lines, formatBannerLine(banner, colorEnabled))
			} else if len(revealed) > 0 {
				start := 0
				if len(revealed) > statusSlots {
					start = len(revealed) - statusSlots
				}
				for _, s := range revealed[start:] {
					lines = append(lines, formatStatusLine(s, colorEnabled))
				}
			}

			for slot := 0; slot < statusSlots; slot++ {
				out.WriteString("\x1b[2K")
				if slot < len(lines) {
					out.WriteString(leftSpaces)
					out.WriteString(lines[slot])
				}
				if slot < statusSlots-1 {
					out.WriteByte('\n')
				}
			}
		}

		// Clear any remaining rows below the centered block cleanly.
		out.WriteString("\x1b[J")
		_, err := io.WriteString(opts.Writer, out.String())
		return err
	}

	frameInterval := time.Second / time.Duration(opts.FPS)
	ticker := time.NewTicker(frameInterval)
	defer ticker.Stop()

	// Phase 1: Binary shimmer + Glitch/Flash while real background shredding finishes.
	phaseStart := time.Now()
	for {
		now := time.Now()
		advanceReveal(now)
		elapsed := now.Sub(phaseStart)

		doneShred := waitDoneClosed()
		if doneShred {
			drainEvents()
		}
		allRevealed := len(revealed) >= len(completedQueue)
		if doneShred && allRevealed && elapsed >= opts.GlitchDuration {
			break
		}

		shimmerBits(bits, rng, 0.25)
		progress := 0.5
		if opts.GlitchDuration > 0 {
			progress = float64(elapsed) / float64(opts.GlitchDuration)
			if progress > 1 {
				progress = 1
			}
		}
		maskGrid := maskToGrid(maskClosedLines, canvasWidth)
		charGrid := composeBinaryGrid(maskGrid, bits, rng)
		artLines := renderGlitchLines(charGrid, maskGrid, rng, progress, colorEnabled)
		if err := writeFrame(artLines, opts.Banner, false); err != nil {
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}

	// Ensure every completed real step is visible entering the laugh phase.
	drainEvents()
	for len(revealed) < len(completedQueue) {
		revealed = append(revealed, completedQueue[len(revealed)])
	}

	// Phase 2: Open mouth & Laugh ("AHAHA!") with completion banner.
	if opts.LaughDuration > 0 {
		laughStart := time.Now()
		frameIdx := 0
		for {
			elapsed := time.Since(laughStart)
			if elapsed >= opts.LaughDuration {
				break
			}
			shimmerBits(bits, rng, 0.12)
			maskLines, isWide := selectLaughMask(elapsed)
			maskGrid := maskToGrid(maskLines, canvasWidth)
			charGrid := composeBinaryGrid(maskGrid, bits, rng)
			overlayLaugh(charGrid, maskGrid, opts.LaughText, elapsed, frameIdx, isWide)
			artLines := renderGridLines(charGrid, maskGrid, "", colorEnabled, frameIdx, isWide)
			if err := writeFrame(artLines, opts.Banner, true); err != nil {
				return err
			}
			frameIdx++
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
	}

	return nil
}

func formatStatusLine(step string, colorEnabled bool) string {
	isWarn := strings.Contains(step, "LOCKED")
	prefix := "[✓] "
	if isWarn {
		prefix = "[!] "
	}
	text := prefix + step
	runes := []rune(text)
	if len(runes) > canvasWidth {
		text = string(runes[:canvasWidth])
	}
	if !colorEnabled {
		return text
	}
	body := strings.TrimPrefix(text, prefix)
	if isWarn {
		return rgb(255, 195, 65, true) + prefix + rgb(255, 110, 120, false) + body + ansiReset
	}
	return rgb(80, 240, 160, true) + prefix + rgb(235, 225, 255, false) + body + ansiReset
}

func formatBannerLine(banner string, colorEnabled bool) string {
	centered := centerText(banner, canvasWidth)
	if !colorEnabled {
		return centered
	}
	return rgb(255, 70, 95, true) + centered + ansiReset
}

func newBinaryMatrix(height, width int, rng *rand.Rand) [][]rune {
	bits := make([][]rune, height)
	for r := 0; r < height; r++ {
		row := make([]rune, width)
		for c := 0; c < width; c++ {
			if rng.IntN(2) == 0 {
				row[c] = '0'
			} else {
				row[c] = '1'
			}
		}
		bits[r] = row
	}
	return bits
}

func shimmerBits(bits [][]rune, rng *rand.Rand, rate float64) {
	for r := range bits {
		for c := range bits[r] {
			if rng.Float64() < rate {
				if bits[r][c] == '0' {
					bits[r][c] = '1'
				} else {
					bits[r][c] = '0'
				}
			}
		}
	}
}

func composeBinaryGrid(maskGrid [][]rune, bits [][]rune, rng *rand.Rand) [][]rune {
	grid := newGrid(artHeight, canvasWidth)
	for r := 0; r < artHeight; r++ {
		for c := 0; c < skullWidth; c++ {
			m := maskGrid[r][c]
			if m == ' ' {
				continue
			}
			if (m == 's' || m == 'b') && rng.Float64() < 0.15 {
				if rng.IntN(2) == 0 {
					grid[r][c] = '.'
				} else {
					grid[r][c] = ':'
				}
				continue
			}
			grid[r][c] = bits[r][c]
		}
	}
	return grid
}

func selectLaughMask(elapsed time.Duration) ([]string, bool) {
	switch {
	case elapsed < 60*time.Millisecond:
		return maskClosedLines, false
	case elapsed < 120*time.Millisecond:
		return maskOpenMidLines, false
	default:
		step := int((elapsed - 120*time.Millisecond) / (130 * time.Millisecond))
		if step%2 == 0 {
			return maskOpenWideLines, true
		}
		return maskOpenMidLines, false
	}
}

func overlayLaugh(charGrid, maskGrid [][]rune, laughText string, elapsed time.Duration, frameIdx int, isWide bool) {
	if elapsed < 120*time.Millisecond {
		return
	}
	laughElapsed := elapsed - 120*time.Millisecond
	laughRunes := []rune(laughText)
	if len(laughRunes) == 0 {
		return
	}

	const (
		mouthMinCol = 19
		mouthMaxCol = 32
		mouthWidth  = 12
		mouthCenter = 26
	)

	visible := int(laughElapsed/(70*time.Millisecond)) + 1
	if visible > len(laughRunes) {
		visible = len(laughRunes)
	}
	display := laughRunes[:visible]

	if len(laughRunes) > mouthWidth {
		if visible < mouthWidth {
			display = laughRunes[:visible]
		} else {
			steps := len(laughRunes) - mouthWidth + 1
			offset := int(laughElapsed/(140*time.Millisecond)) % steps
			if frameIdx == 0 {
				offset = 0
			}
			display = laughRunes[offset : offset+mouthWidth]
		}
	}

	writeInMouth := func(row, col int, runes []rune) {
		if row < 15 || row > 17 || row >= len(charGrid) {
			return
		}
		for i, r := range runes {
			c := col + i
			if c < mouthMinCol || c > mouthMaxCol || c >= len(charGrid[row]) {
				continue
			}
			if maskGrid[row][c] != ' ' {
				continue
			}
			charGrid[row][c] = r
			maskGrid[row][c] = 'L'
		}
	}

	startCol := mouthCenter - len(display)/2

	if isWide {
		mainRow := 16
		if frameIdx > 0 && frameIdx%4 == 2 {
			mainRow = 15
		}
		writeInMouth(mainRow, startCol, display)

		if frameIdx > 0 && laughElapsed > 350*time.Millisecond {
			if frameIdx%2 == 0 {
				writeInMouth(15, 21, []rune("ha"))
			} else {
				writeInMouth(17, 29, []rune("HA"))
			}
		}
	} else {
		mainRow := 15
		if frameIdx%2 == 1 {
			mainRow = 16
		}
		writeInMouth(mainRow, startCol, display)
	}
}

func renderGlitchLines(charGrid, maskGrid [][]rune, rng *rand.Rand, progress float64, colorEnabled bool) []string {
	roll := rng.IntN(100)
	tint := ""

	corruptRate := 0.05 + rng.Float64()*0.09
	if progress > 0.85 {
		corruptRate += 0.06
	}

	switch {
	case roll < 30:
	case roll < 65:
		corruptGrid(charGrid, rng, corruptRate)
		shifts := 1 + rng.IntN(4)
		for i := 0; i < shifts; i++ {
			row := rng.IntN(artHeight)
			delta := rng.IntN(9) - 4
			if delta == 0 {
				delta = 2
			}
			shiftRow(charGrid[row], delta)
			shiftRow(maskGrid[row], delta)
		}
	case roll < 90:
		flashPalette := []string{
			rgb(255, 30, 50, true),
			rgb(45, 215, 255, true),
			rgb(230, 55, 255, true),
			rgb(255, 255, 255, true),
			ansiInverse,
		}
		tint = flashPalette[rng.IntN(len(flashPalette))]
		if rng.IntN(2) == 0 {
			corruptGrid(charGrid, rng, corruptRate*0.6)
		}
	default:
		tint = ansiDimGray
		dropouts := 1 + rng.IntN(3)
		for i := 0; i < dropouts; i++ {
			row := rng.IntN(artHeight)
			for c := 0; c < len(charGrid[row]); c++ {
				if rng.IntN(2) == 0 {
					charGrid[row][c] = ' '
					maskGrid[row][c] = ' '
				}
			}
		}
	}

	return renderGridLines(charGrid, maskGrid, tint, colorEnabled, 0, false)
}

func corruptGrid(grid [][]rune, rng *rand.Rand, rate float64) {
	for r := 0; r < len(grid); r++ {
		for c := 0; c < skullWidth && c < len(grid[r]); c++ {
			if grid[r][c] != ' ' && rng.Float64() < rate {
				grid[r][c] = glitchChars[rng.IntN(len(glitchChars))]
			}
		}
	}
}

func shiftRow(row []rune, delta int) {
	n := len(row)
	shifted := make([]rune, n)
	for i := range shifted {
		shifted[i] = ' '
	}
	for c := 0; c < n; c++ {
		dst := c + delta
		if dst >= 0 && dst < n {
			shifted[dst] = row[c]
		}
	}
	copy(row, shifted)
}

func renderGridLines(charGrid, maskGrid [][]rune, overrideColor string, colorEnabled bool, laughPhase int, boost bool) []string {
	lines := make([]string, len(charGrid))
	for r := 0; r < len(charGrid); r++ {
		if !colorEnabled {
			lines[r] = string(charGrid[r])
			continue
		}
		if overrideColor != "" {
			lines[r] = overrideColor + string(charGrid[r]) + ansiReset
			continue
		}

		var b strings.Builder
		b.Grow(canvasWidth + 24)
		active := ""
		for c, ch := range charGrid[r] {
			col := ""
			if ch != ' ' {
				col = cellColor(r, c, maskGrid[r][c], laughPhase, boost)
			}
			if col != active {
				if active != "" {
					b.WriteString(ansiReset)
				}
				if col != "" {
					b.WriteString(col)
				}
				active = col
			}
			b.WriteRune(ch)
		}
		if active != "" {
			b.WriteString(ansiReset)
		}
		lines[r] = b.String()
	}
	return lines
}
