//go:build !windows

package main

import "fmt"

// copySensitiveClipboard is currently implemented only on Windows using Win32 anti-history formats.
func copySensitiveClipboard(text string) error {
	return fmt.Errorf("safe clipboard copy is currently supported on Windows only")
}

// clearClipboardAndHistory is a no-op on non-Windows platforms.
func clearClipboardAndHistory() error {
	return nil
}
