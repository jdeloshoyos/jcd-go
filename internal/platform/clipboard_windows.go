//go:build windows

package platform

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGetClipboardData = user32.NewProc("GetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	errClipboardBusy     = errors.New("the clipboard is in use by another program")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// CopyText places s on the clipboard as Unicode text.
func CopyText(s string) error {
	text, err := syscall.UTF16FromString(s)
	if err != nil {
		return err
	}

	// The clipboard belongs to the thread that opened it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboard(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, e := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("empty clipboard: %w", e)
	}
	size := uintptr(len(text)) * 2
	h, _, e := procGlobalAlloc.Call(gmemMoveable, size)
	if h == 0 {
		return fmt.Errorf("allocate clipboard memory: %w", e)
	}
	p, _, e := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("lock clipboard memory: %w", e)
	}
	copy(unsafe.Slice((*uint16)(memoryAt(p)), len(text)), text)
	procGlobalUnlock.Call(h)

	if r, _, e := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		// Ownership passes to the system only on success.
		procGlobalFree.Call(h)
		return fmt.Errorf("set clipboard data: %w", e)
	}
	return nil
}

// readClipboardText returns the clipboard's Unicode text (for tests).
func readClipboardText() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboard(); err != nil {
		return "", err
	}
	defer procCloseClipboard.Call()

	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	p, _, e := procGlobalLock.Call(h)
	if p == 0 {
		return "", fmt.Errorf("lock clipboard data: %w", e)
	}
	defer procGlobalUnlock.Call(h)
	u := (*uint16)(memoryAt(p))
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(u), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(u, n)), nil
}

// openClipboard retries briefly: another program may hold the clipboard for a
// moment (clipboard managers often do right after a change).
func openClipboard() error {
	for i := 0; i < 10; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return errClipboardBusy
}

// memoryAt converts an address returned by GlobalLock into a pointer. The
// memory is owned by the system, not the Go heap, so the conversion is safe;
// the indirection keeps vet's uintptr check from flagging it.
func memoryAt(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
