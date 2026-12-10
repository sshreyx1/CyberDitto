// Package sigmahq holds the pinned SigmaHQ detection rules that CyberDitto
// replays against a twin's own events (docs/adr/0024). The rule file is
// embedded at compile time and checked against RulesSHA256 when loaded;
// changing the pin means re-running cmd/sigma-import on a verified release
// zip and updating the constants here — a reviewed change, never automatic.
//
// The rules are licensed under the Detection Rule License 1.1: anything
// that shows a match must keep the rule's author, and shared copies keep a
// link to the rule and the licence. Rule carries all three for that reason.
package sigmahq

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma"
)

// The pin: release, the commit it was cut from, and the SHA-256 of the
// rules file cmd/sigma-import wrote from it.
const (
	PinnedRelease = "r2026-07-01"
	PinnedCommit  = "552f3fee420ef232a8e5790c4fae591847e32347"
	RulesSHA256   = "ade2b708142d24a8ea73042ec2f5638ad0faad00daa4a2ded705ca60a2245a3a"
)

//go:embed rules.json
var embedded []byte

// Log sources the twin records, as Sigma names them.
const (
	SourceProcessCreation = "process_creation" // Security 4688
	SourcePSScript        = "ps_script"        // PowerShell/Operational 4104
	SourceDefender        = "windefend"        // Windows Defender/Operational
)

// SourceOf maps a rule's logsource to one the twin records, or "".
// Registry, file, network and Sysmon-only sources are not captured.
func SourceOf(ls sigma.LogSource) string {
	if ls.Product != "windows" {
		return ""
	}
	switch {
	case ls.Category == "process_creation" && ls.Service == "":
		return SourceProcessCreation
	case ls.Category == "ps_script" && ls.Service == "":
		return SourcePSScript
	case ls.Category == "" && ls.Service == "windefend":
		return SourceDefender
	}
	return ""
}

// File is rules.json's shape.
type File struct {
	Source     string  `json:"source"`
	Repository string  `json:"repository"`
	Release    string  `json:"release"`
	Commit     string  `json:"commit"`
	Asset      string  `json:"asset"`
	ZipSHA256  string  `json:"zip_sha256"`
	License    string  `json:"license"`
	LicenseURL string  `json:"license_url"`
	Rules      []Entry `json:"rules"`
}

// Entry is one rule file, verbatim, with its detection already read from
// the YAML by cmd/sigma-import (YAML parsing ~1,200 rules at startup takes
// seconds; compiling the stored spec takes milliseconds). A test re-reads
// every Text and checks it gives the same Meta and Spec.
type Entry struct {
	Path   string      `json:"path"`
	SHA256 string      `json:"sha256"`
	Text   string      `json:"text"`
	Meta   sigma.Meta  `json:"meta"`
	Spec   *sigma.Spec `json:"spec,omitempty"`
	// Skip says why the rule couldn't be read (Spec is then nil).
	Skip string `json:"skip,omitempty"`
}

// Rule is a loaded rule with where it came from.
type Rule struct {
	*sigma.Rule
	Path   string
	Source string
	// Link is the rule's page at the pinned commit.
	Link string
}

// Skipped is a rule that is part of the pinned set but isn't evaluated.
type Skipped struct {
	Path   string `json:"path"`
	Title  string `json:"title,omitempty"`
	Source string `json:"source"`
	Reason string `json:"reason"`
}

// Set is the loaded, verified rule set.
type Set struct {
	Meta     File // without Rules
	Rules    []*Rule
	BySource map[string][]*Rule
	Skipped  []Skipped
	// Err is set when the embedded file fails verification; the set is
	// then empty, and callers must say so rather than report no matches.
	Err error
}

var (
	once   sync.Once
	loaded *Set
)

// Load parses and verifies the embedded rules once.
func Load() *Set {
	once.Do(func() { loaded = load(embedded, RulesSHA256, PinnedCommit) })
	return loaded
}

func load(data []byte, wantSHA, wantCommit string) *Set {
	s := &Set{BySource: map[string][]*Rule{}}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != wantSHA {
		s.Err = fmt.Errorf("sigma rules file sha256 %s does not match the pinned %s", got, wantSHA)
		return s
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		s.Err = fmt.Errorf("sigma rules file: %w", err)
		return s
	}
	if f.Commit != wantCommit {
		s.Err = fmt.Errorf("sigma rules commit %s is not the pinned %s", f.Commit, wantCommit)
		return s
	}
	for _, e := range f.Rules {
		sum := sha256.Sum256([]byte(e.Text))
		if hex.EncodeToString(sum[:]) != e.SHA256 {
			s.Err = fmt.Errorf("sigma rule %s: sha256 mismatch", e.Path)
			s.Rules, s.BySource, s.Skipped = nil, map[string][]*Rule{}, nil
			return s
		}
		if e.Spec == nil {
			s.Skipped = append(s.Skipped, Skipped{Path: e.Path, Title: e.Meta.Title, Source: sourceFromPath(e.Path), Reason: e.Skip})
			continue
		}
		r, err := sigma.Compile(e.Meta, *e.Spec, e.Text)
		if err != nil {
			s.Skipped = append(s.Skipped, Skipped{Path: e.Path, Title: e.Meta.Title, Source: sourceFromPath(e.Path), Reason: SkipReason(err)})
			continue
		}
		src := SourceOf(r.LogSource)
		if src == "" {
			s.Skipped = append(s.Skipped, Skipped{Path: e.Path, Title: r.Title, Reason: "log source not recorded by the twin"})
			continue
		}
		lr := &Rule{Rule: r, Path: e.Path, Source: src, Link: f.Repository + "/blob/" + f.Commit + "/" + e.Path}
		s.Rules = append(s.Rules, lr)
		s.BySource[src] = append(s.BySource[src], lr)
	}
	sort.Slice(s.Skipped, func(i, j int) bool { return s.Skipped[i].Path < s.Skipped[j].Path })
	f.Rules = nil
	s.Meta = f
	return s
}

// SkipReason words a read or compile error for the skipped list.
func SkipReason(err error) string {
	if r := sigma.UnsupportedReason(err); r != "" {
		return r
	}
	return "could not be parsed: " + err.Error()
}

func sourceFromPath(p string) string {
	switch {
	case strings.Contains(p, "/process_creation/"):
		return SourceProcessCreation
	case strings.Contains(p, "/powershell_script/"):
		return SourcePSScript
	case strings.Contains(p, "/windefend/"):
		return SourceDefender
	}
	return ""
}
