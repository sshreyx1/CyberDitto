//go:build windows

package elevation

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	tokenElevation        = 20 // TOKEN_INFORMATION_CLASS TokenElevation
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	swShowNormal          = 1
	errorCancelled        = syscall.Errno(1223)
	waitFailed            = 0xFFFFFFFF
	verbRunAs             = "runas"
)

// Elevated reports whether this process holds an elevated token.
func Elevated() (bool, error) {
	t, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return false, fmt.Errorf("elevation: open token: %w", err)
	}
	defer t.Close()
	var elevated uint32
	var n uint32
	if err := syscall.GetTokenInformation(t, tokenElevation, (*byte)(unsafe.Pointer(&elevated)), uint32(unsafe.Sizeof(elevated)), &n); err != nil {
		return false, fmt.Errorf("elevation: read token: %w", err)
	}
	return elevated != 0, nil
}

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     syscall.Handle
}

var procShellExecuteExW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW")

// Relaunch starts this executable again with args through the "runas"
// verb, which shows the UAC prompt, waits for it to finish and returns its
// exit code. ErrDeclined when the prompt is answered No.
func Relaunch(args []string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("elevation: find executable: %w", err)
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = syscall.EscapeArg(a)
	}
	verb, _ := syscall.UTF16PtrFromString(verbRunAs)
	file, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	params, err := syscall.UTF16PtrFromString(strings.Join(quoted, " "))
	if err != nil {
		return 0, err
	}
	cwd, _ := os.Getwd()
	dir, _ := syscall.UTF16PtrFromString(cwd)
	info := shellExecuteInfo{
		fMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: params,
		lpDirectory:  dir,
		nShow:        swShowNormal,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	if r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		if e == errorCancelled {
			return 0, ErrDeclined
		}
		return 0, fmt.Errorf("elevation: start elevated: %w", e)
	}
	if info.hProcess == 0 {
		return 0, fmt.Errorf("elevation: the elevated process could not be tracked")
	}
	defer syscall.CloseHandle(info.hProcess) //nolint:errcheck // nothing to do on failure
	if ev, err := syscall.WaitForSingleObject(info.hProcess, syscall.INFINITE); ev == waitFailed {
		return 0, fmt.Errorf("elevation: wait: %w", err)
	}
	var code uint32
	if err := syscall.GetExitCodeProcess(info.hProcess, &code); err != nil {
		return 0, fmt.Errorf("elevation: exit code: %w", err)
	}
	return int(code), nil
}
