// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

//go:build windows

package clipboard

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	roInitSingleThreaded = 0
	rpcEChangedMode      = 0x80010106

	winrtClipboardClassName = "Windows.ApplicationModel.DataTransfer.Clipboard"
)

// Official Windows clipboard privacy format names (Win32 Clipboard Formats spec).
var windowsPrivacyClipboardFormats = []string{
	"CanIncludeInClipboardHistory",
	"CanUploadToCloudClipboard",
	"ExcludeClipboardContentFromMonitorProcessing",
}

// IClipboardStatics2 IID: {D2AC1B6A-D29F-554B-B303-F0452345FE02}
var iidIClipboardStatics2 = windows.GUID{
	Data1: 0xd2ac1b6a,
	Data2: 0xd29f,
	Data3: 0x554b,
	Data4: [8]byte{0xb3, 0x03, 0xf0, 0x45, 0x23, 0x45, 0xfe, 0x02},
}

var (
	user32DLL   = windows.NewLazySystemDLL("user32.dll")
	kernel32DLL = windows.NewLazySystemDLL("kernel32.dll")
	combaseDLL  = windows.NewLazySystemDLL("combase.dll")

	procOpenClipboard           = user32DLL.NewProc("OpenClipboard")
	procCloseClipboard          = user32DLL.NewProc("CloseClipboard")
	procEmptyClipboard          = user32DLL.NewProc("EmptyClipboard")
	procSetClipboardData        = user32DLL.NewProc("SetClipboardData")
	procRegisterClipboardFormat = user32DLL.NewProc("RegisterClipboardFormatW")

	procGlobalAlloc   = kernel32DLL.NewProc("GlobalAlloc")
	procGlobalLock    = kernel32DLL.NewProc("GlobalLock")
	procGlobalUnlock  = kernel32DLL.NewProc("GlobalUnlock")
	procGlobalFree    = kernel32DLL.NewProc("GlobalFree")
	procRtlMoveMemory = kernel32DLL.NewProc("RtlMoveMemory")

	procRoInitialize           = combaseDLL.NewProc("RoInitialize")
	procRoUninitialize         = combaseDLL.NewProc("RoUninitialize")
	procRoGetActivationFactory = combaseDLL.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = combaseDLL.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combaseDLL.NewProc("WindowsDeleteString")
)

func allocGlobalBytes(data []byte) (uintptr, error) {
	if len(data) == 0 {
		return 0, fmt.Errorf("cannot allocate empty clipboard buffer")
	}
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if hMem == 0 {
		return 0, fmt.Errorf("GlobalAlloc failed: %w", err)
	}
	ptr, _, lockErr := procGlobalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return 0, fmt.Errorf("GlobalLock failed: %w", lockErr)
	}
	_, _, _ = procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	_, _, _ = procGlobalUnlock.Call(hMem)
	return hMem, nil
}

func openClipboardWithRetry() error {
	var lastErr error
	for i := 0; i < 8; i++ {
		ret, _, err := procOpenClipboard.Call(0)
		if ret != 0 {
			return nil
		}
		lastErr = err
		time.Sleep(15 * time.Millisecond)
	}
	return fmt.Errorf("OpenClipboard failed: %w", lastErr)
}

func registerClipboardFormat(name string) (uintptr, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	id, _, callErr := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(p)))
	if id == 0 {
		return 0, fmt.Errorf("RegisterClipboardFormatW(%q) failed: %w", name, callErr)
	}
	return id, nil
}

func setClipboardBytes(format uintptr, data []byte) error {
	hMem, err := allocGlobalBytes(data)
	if err != nil {
		return err
	}
	ret, _, callErr := procSetClipboardData.Call(format, hMem)
	if ret == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData(format=%d) failed: %w", format, callErr)
	}
	return nil
}

// CopySensitive writes text to the Windows clipboard along with OS privacy formats
// that exclude it from Win+V Clipboard History, Microsoft Cloud Clipboard, and clipboard monitors.
func CopySensitive(text string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWithRetry(); err != nil {
		return err
	}
	defer func() { _, _, _ = procCloseClipboard.Call() }()

	if ret, _, err := procEmptyClipboard.Call(); ret == 0 {
		return fmt.Errorf("EmptyClipboard failed: %w", err)
	}

	u16 := utf16.Encode([]rune(text + "\x00"))
	textBytes := make([]byte, len(u16)*2)
	for i, code := range u16 {
		binary.LittleEndian.PutUint16(textBytes[i*2:], code)
	}
	if err := setClipboardBytes(cfUnicodeText, textBytes); err != nil {
		return err
	}

	dwordZero := []byte{0, 0, 0, 0}
	for _, name := range windowsPrivacyClipboardFormats {
		fmtID, err := registerClipboardFormat(name)
		if err != nil {
			return err
		}
		if err := setClipboardBytes(fmtID, dwordZero); err != nil {
			return err
		}
	}
	return nil
}

// activateClipboardStatics2 activates Windows.ApplicationModel.DataTransfer.Clipboard's
// IClipboardStatics2 factory on the calling OS-locked thread and returns the factory pointer,
// a Release callback (vtable slot 2), the ClearHistory method pointer (vtable slot 7),
// and an apartment cleanup callback.
func activateClipboardStatics2() (factory uintptr, release func(), clearSlot uintptr, cleanup func(), err error) {
	cleanup = func() {}
	hr, _, _ := procRoInitialize.Call(roInitSingleThreaded)
	switch uint32(hr) {
	case 0, 1: // S_OK, S_FALSE
		cleanup = func() {
			_, _, _ = procRoUninitialize.Call()
		}
	case rpcEChangedMode:
		// Thread already initialized with a different COM apartment model; proceed without uninitializing.
	default:
		return 0, nil, 0, nil, fmt.Errorf("RoInitialize failed: HRESULT 0x%08x", uint32(hr))
	}

	u16 := utf16.Encode([]rune(winrtClipboardClassName))
	var hstr uintptr
	hr, _, _ = procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)),
		uintptr(unsafe.Pointer(&hstr)),
	)
	if uint32(hr) != 0 {
		cleanup()
		return 0, nil, 0, nil, fmt.Errorf("WindowsCreateString failed: HRESULT 0x%08x", uint32(hr))
	}
	defer func() {
		_, _, _ = procWindowsDeleteString.Call(hstr)
	}()

	hr, _, _ = procRoGetActivationFactory.Call(
		hstr,
		uintptr(unsafe.Pointer(&iidIClipboardStatics2)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if uint32(hr) != 0 || factory == 0 {
		cleanup()
		return 0, nil, 0, nil, fmt.Errorf("RoGetActivationFactory(IClipboardStatics2) failed: HRESULT 0x%08x", uint32(hr))
	}

	var vtblPtr uintptr
	_, _, _ = procRtlMoveMemory.Call(
		uintptr(unsafe.Pointer(&vtblPtr)),
		factory,
		unsafe.Sizeof(vtblPtr),
	)
	var vtbl [16]uintptr
	_, _, _ = procRtlMoveMemory.Call(
		uintptr(unsafe.Pointer(&vtbl[0])),
		vtblPtr,
		unsafe.Sizeof(vtbl),
	)
	release = func() {
		_, _, _ = syscall.SyscallN(vtbl[2], factory) // IUnknown::Release
	}
	clearSlot = vtbl[7] // IClipboardStatics2::ClearHistory
	return factory, release, clearSlot, cleanup, nil
}

// clearWinRTClipboardHistory invokes WinRT Clipboard.ClearHistory() to remove unpinned Win+V items.
// Bounded to 2 seconds on a dedicated OS-locked thread so /panic can never hang.
func clearWinRTClipboardHistory() error {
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

		var cleared byte
		hr, _, _ := syscall.SyscallN(clearSlot, factory, uintptr(unsafe.Pointer(&cleared)))
		if uint32(hr) != 0 {
			done <- fmt.Errorf("Clipboard.ClearHistory failed: HRESULT 0x%08x", uint32(hr))
			return
		}
		done <- nil
	}()

	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		return fmt.Errorf("Clipboard.ClearHistory timed out")
	}
}

// ClearAndHistory clears unpinned Windows Clipboard History (Win+V) via WinRT
// and empties the active Win32 clipboard slot. Best-effort: always attempts EmptyClipboard.
func ClearAndHistory() error {
	histErr := clearWinRTClipboardHistory()

	var emptyErr error
	runtime.LockOSThread()
	if err := openClipboardWithRetry(); err != nil {
		emptyErr = err
	} else {
		if ret, _, err := procEmptyClipboard.Call(); ret == 0 {
			emptyErr = fmt.Errorf("EmptyClipboard failed: %w", err)
		}
		_, _, _ = procCloseClipboard.Call()
	}
	runtime.UnlockOSThread()

	if emptyErr != nil {
		return emptyErr
	}
	return histErr
}
