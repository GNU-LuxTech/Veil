// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build !windows

package screen

// listRunningProcesses is currently a no-op stub on non-Windows targets.
func listRunningProcesses() ([]string, error) {
	return nil, nil
}
