// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package skull

import (
	"fmt"
	"strings"
)

const (
	artHeight   = 21
	skullWidth  = 52
	canvasWidth = skullWidth
)

// Mask legend (all frames are exact 21x52 grids mirrored around col 25.5):
//
//	' ' = empty background (and hollow eyes, nose, open mouth cavity)
//	's' = skull dim outer edge
//	'S' = skull main body (crimson red; blends blue->violet at crown)
//	'H' = skull bright highlight streaks (forehead, cheekbones, chin)
//	't' = subtle teeth ticks framing the mouth
//	'b' = crossbone dim outer edge
//	'B' = crossbone bright body (cyan/cobalt blue -> violet near skull)
var maskClosedLines = []string{
	`                   sSSHHHHHHHHSSs                   `,
	`               sSSSHHHHSSSSSSHHHHSSSs               `,
	`    bBBb      sSSSSSSSSSSSSSSSSSSSSSSs      bBBb    `,
	`   bBBBBb    sSSHHSSSSSSSSSSSSSSSSHHSSs    bBBBBb   `,
	` bBBBBBBb   sSSSSSSSSSSSSSSSSSSSSSSSSSSs   bBBBBBBb `,
	`bBBBBBBBBb  sSSSHHHHSSSSSSSSSSSSHHHHSSSs  bBBBBBBBBb`,
	`  bBBBBBBb  sSSSSSSSSSSSSSSSSSSSSSSSSSSs  bBBBBBBb  `,
	`    bBBBBBBbsSSSs     sSSSSSSs     sSSsbBBBBBBb     `,
	`      bBBBBbsSSS       SSSSSS       SSsbBBBBb       `,
	`        bBBbsSSS       SSSSSS       SSsbBBb         `,
	`            sHHHs     sSS  SSs     sHHHs            `,
	`             sSSHHHSSSSS    SSSSSHHHSSs             `,
	`              sSSHHHHSSs    sSSHHHHSSs              `,
	`               sSSSSSSSHHSSHHSSSSSSSs               `,
	`          bBb   sSSSt t t  t t tSSSs   bBb          `,
	`        bBBBBb   sSs            sSs   bBBBBb        `,
	`    bBBBBBBBBb    sSSSSSSSSSSSSSSs    bBBBBBBBBb    `,
	`   bBBBBBBBBb      sSSHHHHHHHHSSs      bBBBBBBBBb   `,
	`    bBBbBBBBb       sSSHHHHHHSSs       bBBBBbBBb    `,
	`      bBBBBb          sSSSSSSs          bBBBBb      `,
	`       bBBb                              bBBb       `,
}

var maskOpenMidLines = []string{
	`                   sSSHHHHHHHHSSs                   `,
	`               sSSSHHHHSSSSSSHHHHSSSs               `,
	`    bBBb      sSSSSSSSSSSSSSSSSSSSSSSs      bBBb    `,
	`   bBBBBb    sSSHHSSSSSSSSSSSSSSSSHHSSs    bBBBBb   `,
	` bBBBBBBb   sSSSSSSSSSSSSSSSSSSSSSSSSSSs   bBBBBBBb `,
	`bBBBBBBBBb  sSSSHHHHSSSSSSSSSSSSHHHHSSSs  bBBBBBBBBb`,
	`  bBBBBBBb  sSSSSSSSSSSSSSSSSSSSSSSSSSSs  bBBBBBBb  `,
	`    bBBBBBBbsSSSs     sSSSSSSs     sSSsbBBBBBBb     `,
	`      bBBBBbsSSS       SSSSSS       SSsbBBBBb       `,
	`        bBBbsSSS       SSSSSS       SSsbBBb         `,
	`            sHHHs     sSS  SSs     sHHHs            `,
	`             sSSHHHSSSSS    SSSSSHHHSSs             `,
	`              sSSHHHHSSs    sSSHHHHSSs              `,
	`               sSSSSSSSHHSSHHSSSSSSSs               `,
	`          bBb   sSSSt t t  t t tSSSs   bBb          `,
	`        bBBBBb   sSs            sSs   bBBBBb        `,
	`    bBBBBBBBBb   sSs            sSs   bBBBBBBBBb    `,
	`   bBBBBBBBBb     sSt t t  t t tSs     bBBBBBBBBb   `,
	`    bBBbBBBBb      sSSHHHHHHHHSSs      bBBBBbBBb    `,
	`      bBBBBb        sSSHHHHHHSSs        bBBBBb      `,
	`       bBBb           sSSSSSSs           bBBb       `,
}

var maskOpenWideLines = []string{
	`                   sSSHHHHHHHHSSs                   `,
	`               sSSSHHHHSSSSSSHHHHSSSs               `,
	`    bBBb      sSSSSSSSSSSSSSSSSSSSSSSs      bBBb    `,
	`   bBBBBb    sSSHHSSSSSSSSSSSSSSSSHHSSs    bBBBBb   `,
	` bBBBBBBb   sSSSSSSSSSSSSSSSSSSSSSSSSSSs   bBBBBBBb `,
	`bBBBBBBBBb  sSSSHHHHSSSSSSSSSSSSHHHHSSSs  bBBBBBBBBb`,
	`  bBBBBBBb  sSSSSSSSSSSSSSSSSSSSSSSSSSSs  bBBBBBBb  `,
	`    bBBBBBBbsSSSs     sSSSSSSs     sSSsbBBBBBBb     `,
	`      bBBBBbsSSS       SSSSSS       SSsbBBBBb       `,
	`        bBBbsSSS       SSSSSS       SSsbBBb         `,
	`            sHHHs     sSS  SSs     sHHHs            `,
	`             sSSHHHSSSSS    SSSSSHHHSSs             `,
	`              sSSHHHHSSs    sSSHHHHSSs              `,
	`               sSSSSSSSHHSSHHSSSSSSSs               `,
	`          bBb   sSSSt t t  t t tSSSs   bBb          `,
	`        bBBBBb   sSs            sSs   bBBBBb        `,
	`    bBBBBBBBBb   sS              Ss   bBBBBBBBBb    `,
	`   bBBBBBBBBb    sSs            sSs    bBBBBBBBBb   `,
	`    bBBbBBBBb     sSt t t  t t tSs     bBBBBbBBb    `,
	`      bBBBBb       sSSHHHHHHHHSSs       bBBBBb      `,
	`       bBBb         sSSHHHHHHSSs         bBBb       `,
}

func newGrid(height, width int) [][]rune {
	grid := make([][]rune, height)
	for r := 0; r < height; r++ {
		row := make([]rune, width)
		for c := 0; c < width; c++ {
			row[c] = ' '
		}
		grid[r] = row
	}
	return grid
}

// maskToGrid copies mask lines into a rectangular rune grid of exact dimensions
// (artHeight x width), padding short rows with spaces and truncating long ones.
func maskToGrid(lines []string, width int) [][]rune {
	grid := newGrid(artHeight, width)
	for r := 0; r < artHeight && r < len(lines); r++ {
		runes := []rune(lines[r])
		for c := 0; c < width && c < len(runes); c++ {
			grid[r][c] = runes[c]
		}
	}
	return grid
}

const (
	ansiReset   = "\x1b[0m"
	ansiDimGray = "\x1b[90m"
	ansiInverse = "\x1b[7m"
)

func rgb(r, g, b int, bold bool) string {
	if bold {
		return fmt.Sprintf("\x1b[1;38;2;%d;%d;%dm", r, g, b)
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
}

func lerp(a, b int, t float64) int {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return a + int(float64(b-a)*t+0.5)
}

func clamp255(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// cellColor returns the TrueColor ANSI prefix for a cell at (row, col) using its
// region mask rune. Styling is applied strictly after rune-grid composition and
// glitching so ANSI sequences can never be corrupted.
func cellColor(row, col int, mask rune, laughPhase int, boost bool) string {
	if mask == ' ' {
		return ""
	}
	if mask == 'L' {
		switch (laughPhase + row) % 3 {
		case 0:
			return rgb(255, 255, 255, true)
		case 1:
			return rgb(70, 225, 255, true)
		default:
			return rgb(255, 85, 100, true)
		}
	}

	switch mask {
	case 'b', 'B':
		dist := float64(col) - 25.5
		if dist < 0 {
			dist = -dist
		}
		t := (dist - 10.0) / 15.0
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		r := lerp(130, 45, t)
		g := lerp(65, 175, t)
		b := lerp(210, 245, t)
		if mask == 'b' {
			return rgb(r/2, g/2, b*3/5, false)
		}
		if boost {
			return rgb(clamp255(r+25), clamp255(g+30), 255, true)
		}
		return rgb(r, g, b, t > 0.65)

	case 's', 'S', 'H', 't':
		var r, g, b int
		switch {
		case row <= 2:
			t := float64(row) / 2.0
			r = lerp(90, 175, t)
			g = lerp(125, 55, t)
			b = lerp(240, 165, t)
		case row <= 4:
			t := float64(row-2) / 2.0
			r = lerp(175, 220, t)
			g = lerp(55, 38, t)
			b = lerp(165, 55, t)
		default:
			r, g, b = 215, 36, 52
		}

		dx := float64(col) - 25.5
		if dx < 0 {
			dx = -dx
		}
		if dx > 10 && row > 4 {
			r = clamp255(r - int((dx-10)*5))
			g = clamp255(g - 4)
			b = clamp255(b - 4)
		}

		switch mask {
		case 's':
			if row <= 2 {
				return rgb(r*3/5, g*3/5, b*3/5, false)
			}
			return rgb(120, 22, 34, false)
		case 't':
			return rgb(155, 35, 48, false)
		case 'H':
			if row <= 2 {
				return rgb(clamp255(r+45), clamp255(g+45), 255, true)
			}
			return rgb(255, 95, 110, true)
		default:
			if boost {
				return rgb(clamp255(r+35), clamp255(g+20), clamp255(b+20), true)
			}
			return rgb(r, g, b, false)
		}
	}

	return rgb(215, 36, 52, false)
}

func centerText(s string, width int) string {
	runes := []rune(s)
	if len(runes) >= width {
		return string(runes[:width])
	}
	pad := (width - len(runes)) / 2
	return strings.Repeat(" ", pad) + s
}
