package collect

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// TreeRoot is one registry area the tree collector reads. Recursive roots
// are policy trees, where every value is configuration; the others are
// system keys read on their own, optionally limited to named values.
type TreeRoot struct {
	Key       string
	Recursive bool
	Values    []string // if set, only these value names are reported
}

// TreeRoots is everything the "registry.tree" category reads: every
// machine Group Policy value, and the system keys that hold Windows'
// security options (LSA, NTLM, Kerberos, SChannel/TLS, WDigest, SMB,
// NetBIOS, Remote Desktop, VBS, Spectre mitigations, DLL search order).
// User-scope (HKCU) settings are not read.
var TreeRoots = []TreeRoot{
	{Key: `HKLM\SOFTWARE\Policies`, Recursive: true},
	{Key: `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies`, Recursive: true},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\SecurityProviders`, Recursive: true},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard`, Recursive: true},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa\MSV1_0`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa\Kerberos\Parameters`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa\FipsAlgorithmPolicy`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa\pku2u`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp`, Values: []string{"UserAuthentication", "SecurityLayer", "MinEncryptionLevel", "PortNumber", "fInheritAutoLogon", "fPromptForPassword"}},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Services\LanmanServer\Parameters`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Services\Netlogon\Parameters`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Services\NetBT\Parameters`},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Services\mrxsmb10`, Values: []string{"Start"}},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Session Manager`, Values: []string{"SafeDllSearchMode", "ProtectionMode", "CWDIllegalInDllSearch"}},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Kernel`, Values: []string{"DisableExceptionChainValidation", "MitigationOptions"}},
	{Key: `HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`, Values: []string{"FeatureSettingsOverride", "FeatureSettingsOverrideMask", "ClearPageFileAtShutdown"}},
	{Key: `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`, Values: []string{"CachedLogonsCount", "ScRemoveOption", "PasswordExpiryWarning", "AutoAdminLogon", "AllocateDASD"}},
	{Key: `HKLM\SOFTWARE\Microsoft\Windows Script Host\Settings`, Values: []string{"Enabled"}},
	{Key: `HKLM\SOFTWARE\Microsoft\.NETFramework\v4.0.30319`, Values: []string{"SchUseStrongCrypto", "SystemDefaultTlsVersions"}},
	{Key: `HKLM\SOFTWARE\WOW6432Node\Microsoft\.NETFramework\v4.0.30319`, Values: []string{"SchUseStrongCrypto", "SystemDefaultTlsVersions"}},
}

// RegValue is one registry value exactly as reg.exe prints it.
type RegValue struct {
	Type string `json:"type"`
	Data string `json:"data"`
}

// RegistryTree is the "registry.tree" category. Keys maps a full key path
// (HKLM\...) to its values; a key with no values is still listed, because
// a policy key's existence can matter. AbsentRoots exist on other Windows
// installs but not this one (a real reading: nothing configured there).
// Errors names roots that could not be read; anything under them is
// unknown, never "not set".
type RegistryTree struct {
	Keys        map[string]map[string]RegValue `json:"keys"`
	AbsentRoots []string                       `json:"absent_roots,omitempty"`
	Errors      []string                       `json:"errors,omitempty"`
}

// TreeReader reads one key, optionally with all its subkeys, returning
// reg.exe's raw output.
type TreeReader interface {
	QueryTree(ctx context.Context, key string, recursive bool) ([]byte, error)
}

func (RegExeReader) QueryTree(ctx context.Context, key string, recursive bool) ([]byte, error) {
	args := []string{"query", key}
	if recursive {
		args = append(args, "/s")
	}
	cmd := exec.CommandContext(ctx, "reg.exe", args...)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			msg := strings.TrimSpace(string(exitErr.Stderr))
			if strings.Contains(strings.ToLower(msg), "unable to find the specified registry key") {
				return nil, ErrKeyNotFound
			}
			// A recursive query that hits one unreadable subkey still
			// prints everything it could read before failing.
			return out, fmt.Errorf("reg query %q: %s", key, msg)
		}
		return out, fmt.Errorf("reg query %q: %w", key, err)
	}
	return out, nil
}

// RegistryTreeCollector is the "registry.tree" category.
type RegistryTreeCollector struct {
	Reader TreeReader
	Roots  []TreeRoot
}

func (RegistryTreeCollector) ID() string { return "registry.tree" }

func (RegistryTreeCollector) Description() string {
	return "Every machine Group Policy value and the registry security options Windows keeps outside policy (LSA, NTLM, Kerberos, TLS, WDigest, SMB, NetBIOS, Remote Desktop, VBS). Values whose name suggests a secret (password, token, key material) are never read."
}

const (
	maxRegData       = 2048
	maxRegBinaryData = 128 // hex characters (64 bytes)
)

// sensitiveValueName matches value names that could hold a secret; they
// are dropped before anything leaves the machine.
var sensitiveValueName = regexp.MustCompile(`(?i)password|passwd|pwd|secret|token|apikey|api_key|privatekey|private_key`)

func (c RegistryTreeCollector) Collect(ctx context.Context) (any, error) {
	tree := RegistryTree{Keys: map[string]map[string]RegValue{}}
	readable := 0
	for _, root := range c.Roots {
		out, err := c.Reader.QueryTree(ctx, root.Key, root.Recursive)
		if errors.Is(err, ErrKeyNotFound) {
			tree.AbsentRoots = append(tree.AbsentRoots, root.Key)
			readable++
			continue
		}
		if err != nil {
			tree.Errors = append(tree.Errors, err.Error())
			if len(out) == 0 {
				continue
			}
		} else {
			readable++
		}
		for key, values := range ParseRegTree(out) {
			if !root.Recursive && !strings.EqualFold(key, root.Key) {
				continue // a non-recursive query also lists subkey names
			}
			kept := map[string]RegValue{}
			for name, v := range values {
				if len(root.Values) > 0 && !containsFold(root.Values, name) {
					continue
				}
				if keepRegValue(name, v) {
					kept[name] = v
				}
			}
			tree.Keys[key] = kept
		}
	}
	if readable == 0 && len(tree.Keys) == 0 {
		return nil, fmt.Errorf("no registry root could be read: %s", strings.Join(tree.Errors, "; "))
	}
	return tree, nil
}

func keepRegValue(name string, v RegValue) bool {
	if sensitiveValueName.MatchString(name) {
		return false
	}
	if v.Type == "REG_BINARY" && len(v.Data) > maxRegBinaryData {
		return false
	}
	return len(v.Data) <= maxRegData
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// regTreeLine is one value line of `reg query`: four spaces, the name,
// four spaces, the type, and (unless empty) four spaces and the data.
// Names may contain single spaces ("Security Packages").
var regTreeLine = regexp.MustCompile(`^ {4}(.+?) {4}(REG_[A-Z_]+)(?: {4}(.*))?$`)

// ParseRegTree turns reg.exe output into key -> value name -> value, with
// HKEY_LOCAL_MACHINE shortened to HKLM.
func ParseRegTree(out []byte) map[string]map[string]RegValue {
	keys := map[string]map[string]RegValue{}
	cur := ""
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "HKEY_") {
			cur = NormaliseHive(strings.TrimSpace(line))
			if keys[cur] == nil {
				keys[cur] = map[string]RegValue{}
			}
			continue
		}
		if cur == "" {
			continue
		}
		if m := regTreeLine.FindStringSubmatch(line); m != nil {
			keys[cur][m[1]] = RegValue{Type: m[2], Data: m[3]}
		}
	}
	return keys
}

// NormaliseHive shortens a hive name to the form reg.exe accepts as input.
func NormaliseHive(key string) string {
	for long, short := range map[string]string{"HKEY_LOCAL_MACHINE": "HKLM", "HKEY_CURRENT_USER": "HKCU", "HKEY_USERS": "HKU", "HKEY_CLASSES_ROOT": "HKCR"} {
		if strings.HasPrefix(key, long) {
			return short + key[len(long):]
		}
	}
	return key
}
