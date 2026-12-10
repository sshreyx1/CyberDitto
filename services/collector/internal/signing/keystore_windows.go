//go:build windows

package signing

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// DefaultKeyDir is %ProgramData%\CyberDitto\collector-key.
func DefaultKeyDir() string {
	base := os.Getenv("ProgramData")
	if base == "" {
		base = `C:\ProgramData`
	}
	return filepath.Join(base, "CyberDitto", "collector-key")
}

// keyDirSDDL: a protected DACL (nothing inherited from ProgramData, where
// every user may read) granting full control to SYSTEM, Administrators
// and the directory's owner only. Files created inside inherit it.
const keyDirSDDL = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;OW)"

const (
	seFileObject             = 1 // SE_FILE_OBJECT
	ownerSecurityInformation = 1 // OWNER_SECURITY_INFORMATION
	sddlRevision1            = 1
	errAlreadyExists         = syscall.Errno(183) // ERROR_ALREADY_EXISTS
)

var (
	advapi32                  = syscall.NewLazyDLL("advapi32.dll")
	procConvertStringSDToSD   = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	procGetNamedSecurityInfoW = advapi32.NewProc("GetNamedSecurityInfoW")
	// Administrators and SYSTEM.
	trustedOwnerSIDs = map[string]bool{"S-1-5-32-544": true, "S-1-5-18": true}
	errNoOwner       = errors.New("signing: could not read the owner")
)

func ensureKeyDir(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("signing: key directory: %w", err)
	}
	if err := createRestrictedDir(dir); err != nil && !errors.Is(err, errAlreadyExists) {
		return fmt.Errorf("signing: key directory: %w", err)
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("signing: key directory: %w", err)
	}
	// A junction or symlink could point the key somewhere else.
	if fi.Mode().Type() != fs.ModeDir {
		return fmt.Errorf("signing: %s is not a plain directory", dir)
	}
	return checkOwner(dir)
}

func createRestrictedDir(dir string) error {
	sddl, err := syscall.UTF16PtrFromString(keyDirSDDL)
	if err != nil {
		return err
	}
	var sd uintptr
	r, _, e := procConvertStringSDToSD.Call(uintptr(unsafe.Pointer(sddl)), sddlRevision1, uintptr(unsafe.Pointer(&sd)), 0)
	if r == 0 {
		return fmt.Errorf("build security descriptor: %w", e)
	}
	defer syscall.LocalFree(syscall.Handle(sd)) //nolint:errcheck // nothing to do on failure
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	sa := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), SecurityDescriptor: sd}
	return syscall.CreateDirectory(p, &sa)
}

func checkKeyFile(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("signing: %s is not a regular file", path)
	}
	return checkOwner(path)
}

// checkOwner accepts Administrators, SYSTEM or the current user as owner.
// An elevated administrator's objects are owned by Administrators; a
// directory a standard user created in advance is owned by that user and
// is refused when anyone else runs the collector.
func checkOwner(path string) error {
	owner, err := ownerSID(path)
	if err != nil {
		return fmt.Errorf("%w of %s: %v", errNoOwner, path, err)
	}
	if trustedOwnerSIDs[owner] {
		return nil
	}
	if me, err := currentUserSID(); err == nil && me == owner {
		return nil
	}
	return fmt.Errorf("signing: %s is owned by %s, not an administrator or this user; refusing to use it", path, owner)
}

func ownerSID(path string) (string, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	var owner *syscall.SID
	var sd uintptr
	r, _, _ := procGetNamedSecurityInfoW.Call(uintptr(unsafe.Pointer(p)), seFileObject, ownerSecurityInformation,
		uintptr(unsafe.Pointer(&owner)), 0, 0, 0, uintptr(unsafe.Pointer(&sd)))
	if r != 0 {
		return "", syscall.Errno(r)
	}
	defer syscall.LocalFree(syscall.Handle(sd)) //nolint:errcheck // nothing to do on failure
	if owner == nil {
		return "", errors.New("no owner")
	}
	return owner.String()
}

func currentUserSID() (string, error) {
	t, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String()
}
