// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build !windows

package clipboard

import "fmt"

// CopySensitive is currently implemented only on Windows using Win32 anti-history formats.
func CopySensitive(text string) error {
	return fmt.Errorf("safe clipboard copy is currently supported on Windows only")
}

// ClearAndHistory is a no-op on non-Windows platforms.
func ClearAndHistory() error {
	return nil
}
