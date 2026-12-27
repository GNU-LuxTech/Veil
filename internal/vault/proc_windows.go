// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build windows

package vault

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	th32csSnapProcess              = 0x00000002
	processQueryLimitedInformation = 0x1000
	processTerminate               = 0x0001
	processSynchronize             = 0x00100000
	maxPath                        = 260
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procCreateToolhelp32Snapshot   = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW            = kernel32.NewProc("Process32FirstW")
	procProcess32NextW             = kernel32.NewProc("Process32NextW")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procTerminateProcess           = kernel32.NewProc("TerminateProcess")
	procWaitForSingleObject        = kernel32.NewProc("WaitForSingleObject")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
)

type processEntry32W struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [maxPath]uint16
}

// isVeilManagedTorPath reports whether exePath is a Veil-extracted Tor binary strictly
// inside veilDir (never matching Tor Browser or external Tor installations).
func isVeilManagedTorPath(exePath, veilDir string) bool {
	if exePath == "" || veilDir == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(filepath.Clean(exePath)))
	if base != "tor.exe" && base != "tor" {
		return false
	}
	return pathWithinDir(exePath, veilDir)
}

// terminateVeilTorProcesses kills any running tor.exe whose executable path resides strictly
// inside veilDir and waits up to 2s per process so Windows releases locks on tor.exe, lock,
// state, and tor.log before ShredVeilDir removes ~/.veil/.
func terminateVeilTorProcesses(veilDir string) int {
	if veilDir == "" {
		return 0
	}
	snap, _, _ := procCreateToolhelp32Snapshot.Call(uintptr(th32csSnapProcess), 0)
	if snap == 0 || snap == ^uintptr(0) {
		return 0
	}
	defer procCloseHandle.Call(snap)

	var entry processEntry32W
	entry.Size = uint32(unsafe.Sizeof(entry))
	r1, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	if r1 == 0 {
		return 0
	}

	killed := 0
	for {
		name := syscall.UTF16ToString(entry.ExeFile[:])
		if strings.EqualFold(name, "tor.exe") && entry.ProcessID > 4 {
			if terminateIfInsideVeilDir(entry.ProcessID, veilDir) {
				killed++
			}
		}
		entry.Size = uint32(unsafe.Sizeof(entry))
		next, _, _ := procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&entry)))
		if next == 0 {
			break
		}
	}
	return killed
}

func terminateIfInsideVeilDir(pid uint32, veilDir string) bool {
	handle, _, _ := procOpenProcess.Call(
		uintptr(processQueryLimitedInformation|processTerminate|processSynchronize),
		0,
		uintptr(pid),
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
	fullPath := syscall.UTF16ToString(buf[:size])
	if !isVeilManagedTorPath(fullPath, veilDir) {
		return false
	}
	r2, _, _ := procTerminateProcess.Call(handle, 1)
	if r2 == 0 {
		return false
	}
	_, _, _ = procWaitForSingleObject.Call(handle, 2000)
	return true
}
