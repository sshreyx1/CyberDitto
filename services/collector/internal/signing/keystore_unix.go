//go:build !windows

package signing

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// DefaultKeyDir is where the machine key lives outside Windows.
func DefaultKeyDir() string { return "/var/lib/cyberditto/collector-key" }

func ensureKeyDir(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("signing: key directory: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("signing: key directory: %w", err)
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("signing: key directory: %w", err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("signing: %s is not a directory", dir)
	}
	return checkOwnerAndMode(dir, fi)
}

func checkKeyFile(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("signing: %s is not a regular file", path)
	}
	return checkOwnerAndMode(path, fi)
}

func checkOwnerAndMode(path string, fi fs.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("signing: cannot read the owner of %s", path)
	}
	if st.Uid != 0 && int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("signing: %s is owned by another user (uid %d); refusing to use it", path, st.Uid)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("signing: %s is accessible to other users (mode %v); refusing to use it", path, fi.Mode().Perm())
	}
	return nil
}
