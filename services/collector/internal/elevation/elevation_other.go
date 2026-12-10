//go:build !windows

package elevation

import "os"

// Elevated reports whether this process runs as root.
func Elevated() (bool, error) { return os.Geteuid() == 0, nil }

// Relaunch is Windows-only.
func Relaunch(args []string) (int, error) { return 0, ErrUnsupported }
