// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/charmbracelet/lipgloss"
)

// Exported CLI/TUI styles shared with cmd/veil for consistent banners and warnings.
var (
	TitleStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFDF5")).Background(lipgloss.Color("#6124DF")).Padding(0, 1).Bold(true)
	PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Bold(true)
	InfoStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
	ErrorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
)

var (
	peerMsgStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
	myMsgStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Bold(true)
	cmdStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("75")).Italic(true)
	focusedStyle        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("205"))
	dimStyle            = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("241"))
	focusedBoxStyle     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#6124DF"))
	chatBoxStyle        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#4A3A7A"))
	alertBoxStyle       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("196"))
	dividerStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	verboseInfoStyle        = diag.InfoStyle
	verboseCircuitStyle     = diag.CircuitStyle
	drawerTitleStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
	splashLogoStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#6124DF")).Bold(true)
	splashSubtitleStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
	splashBurnerBadgeStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Background(lipgloss.Color("236")).Bold(true).Padding(0, 1)
	splashPromptBrightStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Bold(true)
	splashPromptDimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Faint(true)
	optSelectedStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFDF5")).Background(lipgloss.Color("#6124DF")).Padding(0, 1).Bold(true)
	optCheckedStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Padding(0, 1).Bold(true)
	optUncheckedStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Padding(0, 1)
	optLockedStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Padding(0, 1).Bold(true)
)
