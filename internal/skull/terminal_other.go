// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build !windows

package skull

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func enableVirtualTerminal(w io.Writer) (func(), bool) {
	noop := func() {}
	f, ok := w.(*os.File)
	if !ok {
		return noop, false
	}
	fi, err := f.Stat()
	if err != nil {
		return noop, false
	}
	return noop, fi.Mode()&os.ModeCharDevice != 0
}

func terminalSize(w io.Writer) (int, int) {
	f, ok := w.(*os.File)
	if !ok {
		return 80, 24
	}
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws == nil || ws.Col == 0 || ws.Row == 0 {
		return 80, 24
	}
	return int(ws.Col), int(ws.Row)
}

func isAllowedInteractiveShell(exeName string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(exeName)))
	base = strings.TrimPrefix(base, "-")
	switch base {
	case "bash", "zsh", "sh", "fish", "dash", "ash", "nu", "pwsh", "elvish":
		return true
	default:
		return false
	}
}

// CloseParentTerminal sends SIGHUP to the direct parent process when it is a recognized
// interactive shell, prompting the host terminal tab/window to close cleanly after /nuke.
func CloseParentTerminal() bool {
	ppid := os.Getppid()
	if ppid <= 1 {
		return false
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", ppid))
	if err != nil {
		return false
	}
	if !isAllowedInteractiveShell(strings.TrimSpace(string(raw))) {
		return false
	}
	return syscall.Kill(ppid, syscall.SIGHUP) == nil
}
