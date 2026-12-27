// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build windows

package skull

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	enableVirtualTerminalProcessing = 0x0004
	processQueryLimitedInformation  = 0x1000
	processTerminate                = 0x0001
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode             = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode             = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procTerminateProcess           = kernel32.NewProc("TerminateProcess")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
)

type coord struct {
	X, Y int16
}

type smallRect struct {
	Left, Top, Right, Bottom int16
}

type consoleScreenBufferInfo struct {
	Size              coord
	CursorPosition    coord
	Attributes        uint16
	Window            smallRect
	MaximumWindowSize coord
}

func enableVirtualTerminal(w io.Writer) (func(), bool) {
	noop := func() {}
	f, ok := w.(*os.File)
	if !ok {
		return noop, false
	}

	var mode uint32
	r1, _, _ := procGetConsoleMode.Call(f.Fd(), uintptr(unsafe.Pointer(&mode)))
	if r1 == 0 {
		return noop, false
	}

	if mode&enableVirtualTerminalProcessing != 0 {
		return noop, true
	}

	newMode := mode | enableVirtualTerminalProcessing
	r2, _, _ := procSetConsoleMode.Call(f.Fd(), uintptr(newMode))
	if r2 == 0 {
		return noop, true
	}

	restore := func() {
		_, _, _ = procSetConsoleMode.Call(f.Fd(), uintptr(mode))
	}
	return restore, true
}

func terminalSize(w io.Writer) (int, int) {
	f, ok := w.(*os.File)
	if !ok {
		return 80, 24
	}
	var info consoleScreenBufferInfo
	r1, _, _ := procGetConsoleScreenBufferInfo.Call(f.Fd(), uintptr(unsafe.Pointer(&info)))
	if r1 == 0 {
		return 80, 24
	}
	width := int(info.Window.Right-info.Window.Left) + 1
	height := int(info.Window.Bottom-info.Window.Top) + 1
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	return width, height
}

// isAllowedInteractiveShell reports whether exeName is a known interactive shell process
// that may be cleanly closed with exit code 0 at the end of /nuke.
// Non-shell parents (explorer.exe, IDEs, test runners) are strictly rejected.
func isAllowedInteractiveShell(exeName string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(exeName)))
	switch base {
	case "cmd.exe", "powershell.exe", "pwsh.exe", "bash.exe", "sh.exe", "zsh.exe", "fish.exe", "nu.exe", "elvish.exe":
		return true
	default:
		return false
	}
}

// CloseParentTerminal performs a best-effort graceful close of the direct parent shell
// when Veil was launched from an interactive shell (e.g. PowerShell/CMD/Windows Terminal tab).
// Exiting the parent shell with code 0 lets Windows Terminal close the tab cleanly under its
// default closeOnExit=graceful policy. When double-clicked (parent is explorer.exe), it does
// nothing and the subsequent os.Exit(0) naturally closes the dedicated console window.
func CloseParentTerminal() bool {
	ppid := os.Getppid()
	if ppid <= 4 {
		return false
	}
	handle, _, _ := procOpenProcess.Call(
		uintptr(processQueryLimitedInformation|processTerminate),
		0,
		uintptr(uint32(ppid)),
	)
	if handle == 0 {
		return false
	}
	defer procCloseHandle.Call(handle)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r1, _, _ := procQueryFullProcessImageNameW.Call(
		handle,
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r1 == 0 || size == 0 {
		return false
	}
	parentExe := syscall.UTF16ToString(buf[:size])
	if !isAllowedInteractiveShell(parentExe) {
		return false
	}
	r2, _, _ := procTerminateProcess.Call(handle, 0)
	return r2 != 0
}
