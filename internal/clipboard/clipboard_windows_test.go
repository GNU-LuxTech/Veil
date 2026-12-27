// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build windows

package clipboard

import (
	"runtime"
	"testing"
)

func TestWindowsPrivacyClipboardFormatsRegister(t *testing.T) {
	for _, name := range windowsPrivacyClipboardFormats {
		id, err := registerClipboardFormat(name)
		if err != nil {
			t.Fatalf("registerClipboardFormat(%q) failed: %v", name, err)
		}
		if id == 0 {
			t.Fatalf("registerClipboardFormat(%q) returned 0", name)
		}
	}
}

func TestWinRTClipboardStatics2Activation(t *testing.T) {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		factory, release, clearSlot, cleanup, err := activateClipboardStatics2()
		if err != nil {
			done <- err
			return
		}
		defer cleanup()
		defer release()

		if factory == 0 {
			t.Errorf("expected non-zero IClipboardStatics2 factory pointer")
		}
		if clearSlot == 0 {
			t.Errorf("expected non-zero ClearHistory vtable slot pointer")
		}
		done <- nil
	}()

	if err := <-done; err != nil {
		t.Fatalf("activateClipboardStatics2 failed: %v", err)
	}
}
