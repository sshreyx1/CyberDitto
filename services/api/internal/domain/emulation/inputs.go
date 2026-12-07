package emulation

import (
	"fmt"
	"regexp"
	"strings"
)

var placeholder = regexp.MustCompile(`#\{([A-Za-z0-9_]+)\}`)

// ResolveCommand substitutes a catalog test's #{input} placeholders with
// the input defaults pinned in the catalog. There is no way to pass other
// values: what runs is exactly what the pinned, verified catalog says.
// An input without a default is an error rather than an empty string.
func ResolveCommand(t Test) (command, cleanup string, err error) {
	resolve := func(s string) (string, error) {
		var missing []string
		out := placeholder.ReplaceAllStringFunc(s, func(m string) string {
			name := placeholder.FindStringSubmatch(m)[1]
			in, ok := t.Inputs[name]
			if !ok || in.Default == "" {
				missing = append(missing, name)
				return m
			}
			return in.Default
		})
		if len(missing) > 0 {
			return "", fmt.Errorf("emulation: test %s has inputs without defaults: %s", t.GUID, strings.Join(missing, ", "))
		}
		return out, nil
	}
	if command, err = resolve(t.Command); err != nil {
		return "", "", err
	}
	if cleanup, err = resolve(t.Cleanup); err != nil {
		return "", "", err
	}
	return command, cleanup, nil
}
