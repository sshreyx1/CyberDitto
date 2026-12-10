// Package elevation tells whether the collector runs with administrator
// rights and, on Windows, relaunches it through the UAC prompt. Nothing
// here elevates silently: Relaunch only asks Windows to show its own
// consent prompt to the person at the machine.
package elevation

import (
	"errors"
	"path/filepath"
	"strings"
)

// ErrDeclined: the person at the machine answered No to the UAC prompt.
var ErrDeclined = errors.New("the administrator prompt was declined")

// ErrUnsupported: this platform has no relaunch-elevated route.
var ErrUnsupported = errors.New("relaunching elevated is only supported on Windows (use sudo)")

// pathFlags take a file path. An elevated process starts in
// C:\Windows\System32, not here, so relative paths are made absolute
// before relaunching.
var pathFlags = map[string]bool{"output": true, "pseudonymise-map": true, "key-dir": true}

// RelaunchArgs returns args for the elevated copy: --elevate removed (the
// copy must not try again) and path-valued flags made absolute against
// cwd. Both "-flag value" and "-flag=value" forms are handled, with one or
// two leading dashes, as the flag package accepts them.
func RelaunchArgs(args []string, cwd string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			out = append(out, args[i:]...)
			break
		}
		name, value, hasValue := splitFlag(a)
		if name == "" {
			out = append(out, a)
			continue
		}
		if name == "elevate" {
			continue
		}
		if !pathFlags[name] {
			out = append(out, a)
			continue
		}
		if hasValue {
			out = append(out, "--"+name+"="+absolute(value, cwd))
			continue
		}
		out = append(out, a)
		if i+1 < len(args) {
			i++
			out = append(out, absolute(args[i], cwd))
		}
	}
	return out
}

func splitFlag(a string) (name, value string, hasValue bool) {
	if !strings.HasPrefix(a, "-") || a == "-" {
		return "", "", false
	}
	a = strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-")
	name, value, hasValue = strings.Cut(a, "=")
	if name == "elevate" && hasValue {
		// --elevate=true / --elevate=false: drop it either way.
		return name, "", false
	}
	return name, value, hasValue
}

func absolute(p, cwd string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(cwd, p)
}
