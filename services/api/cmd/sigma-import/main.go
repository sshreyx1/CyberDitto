// Command sigma-import builds the pinned detection-rule set
// (internal/domain/sigma/sigmahq/rules.json) from a SigmaHQ release zip
// (docs/adr/0024). It is a developer tool, run when the pin changes —
// never at API runtime, and it never downloads anything: fetch the
// release zip yourself, then pass its path and the SHA-256 you expect.
//
// It keeps only the Windows rules for the events a twin records: process
// creation (Security 4688), PowerShell script blocks (4104) and Microsoft
// Defender (Windows Defender/Operational). Every rule is copied verbatim,
// with its own SHA-256, so the console can show and copy the rule exactly
// as its author published it (the Detection Rule License asks for the
// author and a link to be kept). Rules the evaluator can't run are kept
// too: the API counts them as skipped instead of hiding them.
//
// The zip is untrusted input: it is only read, nothing in it is run.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma/sigmahq"
	"gopkg.in/yaml.v3"
)

var (
	shaPattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
	tagPattern    = regexp.MustCompile(`^r\d{4}-\d{2}-\d{2}$`)
)

// Rule file size cap: the largest SigmaHQ rule is a few KiB.
const maxRuleFile = 128 << 10

func main() {
	zipPath := flag.String("zip", "", "path to the downloaded SigmaHQ release zip (e.g. sigma_core+.zip)")
	wantSHA := flag.String("sha256", "", "the zip's expected SHA-256")
	tag := flag.String("release", "", "release tag, e.g. r2026-07-01")
	asset := flag.String("asset", "", "release asset name, e.g. sigma_core+.zip")
	outPath := flag.String("out", "internal/domain/sigma/sigmahq/rules.json", "output")
	flag.Parse()
	if err := run(*zipPath, *wantSHA, *tag, *asset, *outPath); err != nil {
		fmt.Fprintln(os.Stderr, "sigma-import:", err)
		os.Exit(1)
	}
}

func run(zipPath, wantSHA, tag, asset, outPath string) error {
	if !shaPattern.MatchString(wantSHA) {
		return fmt.Errorf("-sha256 must be 64 lower-case hex characters")
	}
	if !tagPattern.MatchString(tag) || asset == "" {
		return fmt.Errorf("-release (rYYYY-MM-DD) and -asset are required")
	}
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != wantSHA {
		return fmt.Errorf("zip SHA-256 is %s, not the expected %s", got, wantSHA)
	}
	zr, err := zip.NewReader(strings.NewReader(string(raw)), int64(len(raw)))
	if err != nil {
		return err
	}

	out := sigmahq.File{
		Source:     "SigmaHQ",
		Repository: "https://github.com/SigmaHQ/sigma",
		Release:    tag,
		Asset:      asset,
		ZipSHA256:  wantSHA,
		License:    "DRL-1.1",
		LicenseURL: "https://github.com/SigmaHQ/Detection-Rule-License",
	}
	stats := map[string]int{}
	for _, f := range zr.File {
		if f.Name == "version.txt" {
			commit, err := versionCommit(f)
			if err != nil {
				return err
			}
			out.Commit = commit
			continue
		}
		if !wanted(f.Name) {
			continue
		}
		if f.UncompressedSize64 > maxRuleFile {
			return fmt.Errorf("%s is larger than %d bytes", f.Name, maxRuleFile)
		}
		text, err := readFile(f)
		if err != nil {
			return err
		}
		var head struct {
			LogSource sigma.LogSource `yaml:"logsource"`
		}
		if err := yaml.Unmarshal([]byte(text), &head); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		src := sigmahq.SourceOf(head.LogSource)
		if src == "" {
			continue
		}
		s := sha256.Sum256([]byte(text))
		e := sigmahq.Entry{Path: f.Name, SHA256: hex.EncodeToString(s[:]), Text: text}
		meta, spec, err := sigma.Read(text)
		e.Meta = meta
		if err == nil {
			e.Spec = &spec
			_, err = sigma.Compile(meta, spec, text)
		} else {
			e.Skip = sigmahq.SkipReason(err)
		}
		out.Rules = append(out.Rules, e)
		if err != nil {
			stats[src+" skipped: "+sigmahq.SkipReason(err)]++
			continue
		}
		stats[src+" ok"]++
	}
	if !commitPattern.MatchString(out.Commit) {
		return fmt.Errorf("version.txt has no full commit hash")
	}
	sort.Slice(out.Rules, func(i, j int) bool { return out.Rules[i].Path < out.Rules[j].Path })

	body, err := encode(out)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, body, 0o644); err != nil {
		return err
	}
	keys := make([]string, 0, len(stats))
	for k := range stats {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%5d  %s\n", stats[k], k)
	}
	fs := sha256.Sum256(body)
	fmt.Printf("wrote %d rules to %s\nsha256 %s (update sigmahq.RulesSHA256)\n", len(out.Rules), outPath, hex.EncodeToString(fs[:]))
	return nil
}

// encode writes the file compactly, one rule per line, so a re-pin's diff
// shows which rules changed.
func encode(f sigmahq.File) ([]byte, error) {
	rules := f.Rules
	f.Rules = nil
	head, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	// {"source":...,"rules":null} -> {"source":...,"rules":[\n...\n]}
	head = []byte(strings.TrimSuffix(string(head), "null}"))
	out := append(head, "[\n"...)
	for i, r := range rules {
		line, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		out = append(out, line...)
		if i < len(rules)-1 {
			out = append(out, ',')
		}
		out = append(out, '\n')
	}
	return append(out, "]}\n"...), nil
}

// wanted: the folders that hold the rules for the twin's log sources. The
// rule's own logsource is checked as well (SourceOf).
func wanted(name string) bool {
	if !strings.HasSuffix(name, ".yml") {
		return false
	}
	for _, dir := range []string{"rules/windows/process_creation/", "rules/windows/powershell/powershell_script/", "rules/windows/builtin/windefend/"} {
		if strings.HasPrefix(name, dir) {
			return true
		}
	}
	return false
}

func readFile(f *zip.File) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxRuleFile+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxRuleFile {
		return "", fmt.Errorf("%s is too large", f.Name)
	}
	return string(b), nil
}

func versionCommit(f *zip.File) (string, error) {
	text, err := readFile(f)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Commit-Hash:"); ok {
			return strings.TrimSpace(v), nil
		}
	}
	return "", nil
}
