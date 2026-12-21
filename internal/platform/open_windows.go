//go:build windows

package platform

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	shell32            = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW  = shell32.NewProc("ShellExecuteW")
	ole32              = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx = ole32.NewProc("CoInitializeEx")
	procCoUninitialize = ole32.NewProc("CoUninitialize")
	errShellExecute    = errors.New("ShellExecute failed")
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOLE1DDE    = 0x4
	swShowNormal            = 1
)

// shellExecute performs the actual launch. Tests replace it to observe the
// exact arguments without starting any program.
var shellExecute = shellExecuteW

// OpenFile opens path with the operating system's default handler.
//
// The path is handed to ShellExecuteW as-is (the same API the legacy app
// used). No command interpreter is involved, so characters that are special to
// cmd.exe, such as '&', '^', '%', and '(', are never interpreted.
func OpenFile(path string) error {
	return shellExecute(path, filepath.Dir(path))
}

// shellExecuteW calls ShellExecuteW with the default verb. COM is initialized
// on a dedicated, locked OS thread, as the Shell requires for handlers that are
// activated through COM.
func shellExecuteW(file, dir string) error {
	filePtr, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	dirPtr, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}

	done := make(chan uintptr, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE)
		// S_OK (0) and S_FALSE (1) must be balanced by CoUninitialize; any
		// other result (for example RPC_E_CHANGED_MODE) must not.
		if hr == 0 || hr == 1 {
			defer procCoUninitialize.Call()
		}

		ret, _, _ := procShellExecuteW.Call(
			0, // no owner window
			0, // default verb
			uintptr(unsafe.Pointer(filePtr)),
			0, // no parameters
			uintptr(unsafe.Pointer(dirPtr)),
			swShowNormal,
		)
		done <- ret
	}()
	return shellExecuteError(<-done)
}

// shellExecuteError converts a ShellExecuteW return value into an error. Values
// greater than 32 indicate success.
func shellExecuteError(ret uintptr) error {
	if ret > 32 {
		return nil
	}
	var reason string
	switch ret {
	case 0, 8:
		reason = "out of memory or resources"
	case 2:
		reason = "file not found"
	case 3:
		reason = "path not found"
	case 5:
		reason = "access denied"
	case 11:
		reason = "invalid executable format"
	case 26:
		reason = "sharing violation"
	case 27:
		reason = "file association is incomplete or invalid"
	case 28, 29, 30:
		reason = "DDE transaction failed"
	case 31:
		reason = "no application is associated with this file type"
	case 32:
		reason = "DLL not found"
	default:
		reason = "unknown error"
	}
	return fmt.Errorf("%w: %s (code %d)", errShellExecute, reason, ret)
}
