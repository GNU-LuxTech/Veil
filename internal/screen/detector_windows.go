// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build windows

package screen

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// listRunningProcesses returns executable basenames currently running on Windows
// using the standard read-only CreateToolhelp32Snapshot API (zero admin rights,
// zero process memory access, zero injection).
func listRunningProcesses() ([]string, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, err
	}

	var names []string
	for {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if name != "" {
			names = append(names, name)
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return names, nil
}
