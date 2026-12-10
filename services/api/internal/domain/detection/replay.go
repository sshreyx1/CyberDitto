package detection

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma/sigmahq"
)

// RuleSet describes the pinned rules, with the counts a reader needs to
// judge a "no rule fired": how many were checked and how many could not be.
type RuleSet struct {
	Source     string         `json:"source"`
	Repository string         `json:"repository"`
	Release    string         `json:"release"`
	Commit     string         `json:"commit"`
	License    string         `json:"license"`
	LicenseURL string         `json:"license_url"`
	Loaded     int            `json:"loaded"`
	BySource   map[string]int `json:"by_source"`
	// Skipped rules use Sigma features the evaluator doesn't support; they
	// are never approximated.
	Skipped        int            `json:"skipped"`
	SkippedReasons map[string]int `json:"skipped_reasons"`
	// NeedSysmon process-creation rules ask only for fields Windows' own
	// 4688 never records (OriginalFileName, Hashes, ...), so they can't
	// fire on a twin without Sysmon.
	NeedSysmon int `json:"need_sysmon"`
	// Error is set when the pinned file failed verification: then nothing
	// was checked, and "no match" means nothing.
	Error string `json:"error,omitempty"`
}

// Match is one rule that fires on this test's events. Author and Link are
// kept with every match, as the Detection Rule License asks.
type Match struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Level       string   `json:"level"`
	Status      string   `json:"status"`
	Author      string   `json:"author"`
	Description string   `json:"description"`
	Link        string   `json:"link"`
	LogSource   string   `json:"log_source"`
	Techniques  []string `json:"techniques"`
	// Rule is the rule as its author published it, for copying.
	Rule string `json:"rule"`
	// Events is how many of the test's events it fired on; Example is
	// the first of them.
	Events  int    `json:"events"`
	Example string `json:"example"`
}

// Gap is evidence a rule would have needed and the twin didn't record.
type Gap struct {
	LogSource string `json:"log_source"`
	Control   string `json:"control"`
	Detail    string `json:"detail"`
	// Rules is how many more rules could have been checked with it.
	Rules int `json:"rules"`
}

// Alert is when, and by what, the twin first raised an alert for a test.
type Alert struct {
	Source  string     `json:"source"` // defender_av | defender_behavior | asr_block | asr_audit | amsi | windows
	Label   string     `json:"label"`
	EventID int        `json:"event_id,omitempty"`
	At      *time.Time `json:"at,omitempty"`
	// Seconds from the test's start to the first alert event; nil when a
	// timestamp is missing or the source has none (AMSI, Windows).
	Seconds *float64 `json:"seconds,omitempty"`
	Note    string   `json:"note,omitempty"`
}

// Execution is the replay result for one test.
type Execution struct {
	Index       int               `json:"index"` // position in the run's executions
	TestGUID    string            `json:"test_guid"`
	TechniqueID string            `json:"technique_id"`
	TestName    string            `json:"test_name"`
	Outcome     emulation.Outcome `json:"outcome"`
	Phase       emulation.Phase   `json:"phase"`
	// Ran: the test executed in a twin and has evidence to replay on.
	Ran            bool    `json:"ran"`
	ProcessEvents  int     `json:"process_events"`
	ScriptBlocks   int     `json:"script_block_events"`
	DefenderEvents int     `json:"defender_events"`
	CommandLines   bool    `json:"command_lines"`
	Truncated      bool    `json:"truncated"`
	Matches        []Match `json:"matches"`
	Gaps           []Gap   `json:"gaps"`
	Alert          *Alert  `json:"alert,omitempty"`
}

// CaughtBy counts the first alert source over a set of tests.
type CaughtBy struct {
	Source string `json:"source"`
	Label  string `json:"label"`
	Tests  int    `json:"tests"`
}

// Summary is the run-level view for one phase.
type Summary struct {
	Phase emulation.Phase `json:"phase"`
	// Ran counts tests with evidence; WithMatches those where at least
	// one rule fired; Unalerted the missed and logged ones, and
	// UnalertedWithMatches the ones of those a public rule would have
	// caught.
	Ran                  int `json:"ran"`
	WithMatches          int `json:"with_matches"`
	Unalerted            int `json:"unalerted"`
	UnalertedWithMatches int `json:"unalerted_with_matches"`
	DistinctRules        int `json:"distinct_rules"`
	// Alerted counts blocked or detected tests; Timed those with a
	// measurable time to alert, whose median is MedianSeconds.
	Alerted       int        `json:"alerted"`
	Timed         int        `json:"timed"`
	MedianSeconds *float64   `json:"median_seconds,omitempty"`
	CaughtBy      []CaughtBy `json:"caught_by"`
}

// Report is everything GET /runs/{id}/detections returns.
type Report struct {
	RunID      string      `json:"run_id"`
	RuleSet    RuleSet     `json:"rule_set"`
	Executions []Execution `json:"executions"`
	Summaries  []Summary   `json:"summaries"`
}

// Describe summarises a loaded rule set.
func Describe(set *sigmahq.Set) RuleSet {
	rs := RuleSet{
		Source: set.Meta.Source, Repository: set.Meta.Repository, Release: set.Meta.Release, Commit: set.Meta.Commit,
		License: set.Meta.License, LicenseURL: set.Meta.LicenseURL, Loaded: len(set.Rules),
		BySource: map[string]int{}, Skipped: len(set.Skipped), SkippedReasons: map[string]int{},
	}
	if set.Err != nil {
		rs.Error = set.Err.Error()
		rs.Release, rs.Commit = sigmahq.PinnedRelease, sigmahq.PinnedCommit
	}
	for src, rules := range set.BySource {
		rs.BySource[src] = len(rules)
	}
	for _, s := range set.Skipped {
		rs.SkippedReasons[s.Reason]++
	}
	full := fieldSet(processFields...)
	for _, r := range set.BySource[sigmahq.SourceProcessCreation] {
		if !r.CanMatchWith(full) {
			rs.NeedSysmon++
		}
	}
	return rs
}

func fieldSet(fs ...string) map[string]bool {
	m := map[string]bool{"EventID": true}
	for _, f := range fs {
		m[f] = true
	}
	return m
}

// Replay builds the report for a run.
func Replay(set *sigmahq.Set, run emulation.Run) Report {
	rep := Report{RunID: run.ID.String(), RuleSet: Describe(set), Executions: []Execution{}}
	for i, e := range run.Executions {
		rep.Executions = append(rep.Executions, replayOne(set, i, e))
	}
	phases := []emulation.Phase{emulation.PhaseBefore}
	for _, x := range rep.Executions {
		if x.Phase == emulation.PhaseAfter {
			phases = append(phases, emulation.PhaseAfter)
			break
		}
	}
	for _, p := range phases {
		rep.Summaries = append(rep.Summaries, summarise(p, rep.Executions))
	}
	return rep
}

func phaseOf(p emulation.Phase) emulation.Phase {
	if p == "" {
		return emulation.PhaseBefore
	}
	return p
}

func replayOne(set *sigmahq.Set, i int, e emulation.Execution) Execution {
	x := Execution{
		Index: i, TestGUID: e.TestGUID, TechniqueID: e.TechniqueID, TestName: e.TestName,
		Outcome: e.Outcome, Phase: phaseOf(e.Phase), Matches: []Match{}, Gaps: []Gap{},
	}
	if len(e.Evidence) == 0 {
		return x
	}
	var ev emulation.Evidence
	if err := json.Unmarshal(e.Evidence, &ev); err != nil {
		return x
	}
	x.Ran = true
	x.ProcessEvents, x.ScriptBlocks, x.DefenderEvents = len(ev.ProcessEvents), len(ev.ScriptBlockEvents), len(ev.DefenderEvents)
	x.Alert = timeToAlert(e, ev)
	if set.Err != nil {
		return x
	}

	events := mapEvidence(ev)
	byRule := map[*sigmahq.Rule]*Match{}
	var order []*sigmahq.Rule
	for _, m := range events {
		if m.fromSummary {
			x.Truncated = true
		}
		if m.ev["CommandLine"] != "" {
			x.CommandLines = true
		}
		p := sigma.Prepare(m.ev)
		for _, r := range set.BySource[m.source] {
			if !r.MatchPrepared(p) {
				continue
			}
			if mt, ok := byRule[r]; ok {
				mt.Events++
				continue
			}
			byRule[r] = &Match{
				ID: r.ID, Title: r.Title, Level: r.Level, Status: r.Status, Author: r.Author, Description: r.Description,
				Link: r.Link, LogSource: r.Source, Techniques: techniques(r.Tags), Rule: r.Text, Events: 1, Example: m.rec.Summary,
			}
			order = append(order, r)
		}
	}
	for _, r := range order {
		x.Matches = append(x.Matches, *byRule[r])
	}
	sort.SliceStable(x.Matches, func(a, b int) bool { return levelRank(x.Matches[a].Level) > levelRank(x.Matches[b].Level) })
	x.Gaps = gaps(set, ev, x)
	return x
}

func techniques(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		l := strings.ToLower(t)
		if strings.HasPrefix(l, "attack.t") {
			out = append(out, strings.ToUpper(strings.TrimPrefix(l, "attack.")))
		}
	}
	return out
}

func levelRank(l string) int {
	switch l {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	}
	return 0
}

// unreadable reports whether the agent said it couldn't read a log.
func unreadable(ev emulation.Evidence, log string) bool {
	for _, e := range ev.TelemetryErrors {
		if strings.HasPrefix(e, log) {
			return true
		}
	}
	return false
}

func gaps(set *sigmahq.Set, ev emulation.Evidence, x Execution) []Gap {
	out := []Gap{}
	pc := set.BySource[sigmahq.SourceProcessCreation]
	switch {
	case unreadable(ev, "Security"):
		out = append(out, Gap{LogSource: sigmahq.SourceProcessCreation, Control: "CD-AUD-001", Rules: len(pc),
			Detail: "The Security log could not be read, so none of the process-creation rules could be checked."})
	case x.ProcessEvents == 0:
		out = append(out, Gap{LogSource: sigmahq.SourceProcessCreation, Control: "CD-AUD-001", Rules: len(pc),
			Detail: "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing."})
	case !x.CommandLines:
		with := fieldSet(processFields...)
		without := fieldSet("Image", "ParentImage", "ProcessId", "ParentProcessId")
		n := 0
		for _, r := range pc {
			if r.CanMatchWith(with) && !r.CanMatchWith(without) {
				n++
			}
		}
		out = append(out, Gap{LogSource: sigmahq.SourceProcessCreation, Control: "CD-AUD-002", Rules: n,
			Detail: fmt.Sprintf("Process-creation events were recorded without their command lines. %d rules look at the command line and could not match; turn on \"Include command line in process creation events\".", n)})
	}
	ps := set.BySource[sigmahq.SourcePSScript]
	switch {
	case unreadable(ev, "Microsoft-Windows-PowerShell"):
		out = append(out, Gap{LogSource: sigmahq.SourcePSScript, Control: "CD-LOG-001", Rules: len(ps),
			Detail: "The PowerShell log could not be read, so none of the script-block rules could be checked."})
	case x.ScriptBlocks == 0:
		out = append(out, Gap{LogSource: sigmahq.SourcePSScript, Control: "CD-LOG-001", Rules: len(ps),
			Detail: "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious."})
	}
	return out
}

// alertSource names what raised a Defender event.
func alertSource(id int) (string, string) {
	switch id {
	case 1116, 1117:
		return "defender_av", "Microsoft Defender Antivirus"
	case 1015:
		return "defender_behavior", "Defender behaviour monitoring"
	case 1121:
		return "asr_block", "Attack surface reduction rule (block)"
	case 1122:
		return "asr_audit", "Attack surface reduction rule (audit)"
	}
	return "", ""
}

// timeToAlert: for a blocked or detected test, the first alert event the
// classifier counted and how long after the test's start it came.
func timeToAlert(e emulation.Execution, ev emulation.Evidence) *Alert {
	if e.Outcome != emulation.OutcomeBlocked && e.Outcome != emulation.OutcomeDetected {
		return nil
	}
	switch ev.Rule {
	case "amsi":
		return &Alert{Source: "amsi", Label: "Antimalware scan interface (AMSI)",
			Note: "AMSI refused the script before it ran; it reports to the script's output, which has no timestamp, so there is no time to alert to measure."}
	case "os_denied":
		return &Alert{Source: "windows", Label: "Windows (access denied)",
			Note: "Windows refused the operation. That stops the attack but raises no alert, so there is no time to alert."}
	}
	var first *Alert
	for _, d := range ev.DefenderEvents {
		src, label := alertSource(d.EventID)
		if src == "" {
			continue
		}
		if first != nil && (d.Time.IsZero() || (first.At != nil && !d.Time.Before(*first.At))) {
			continue
		}
		a := &Alert{Source: src, Label: label, EventID: d.EventID}
		if !d.Time.IsZero() {
			t := d.Time
			a.At = &t
		}
		first = a
	}
	if first == nil {
		return nil
	}
	switch {
	case first.At == nil:
		first.Note = "The alert event has no timestamp, so the time to alert is unknown."
	case e.StartedAt.IsZero():
		first.Note = "The test's start time was not recorded, so the time to alert is unknown."
	default:
		d := first.At.Sub(e.StartedAt).Seconds()
		if d < 0 {
			// The log window opens a second before the start marker; an
			// alert in that second is a clock-rounding difference.
			if d < -1 {
				first.Note = "The alert is timestamped before the test started, so the time to alert can't be measured."
				return first
			}
			d = 0
		}
		first.Seconds = &d
	}
	return first
}

func summarise(phase emulation.Phase, xs []Execution) Summary {
	s := Summary{Phase: phase, CaughtBy: []CaughtBy{}}
	rules := map[string]bool{}
	by := map[string]*CaughtBy{}
	var times []float64
	for _, x := range xs {
		if x.Phase != phase || !x.Ran {
			continue
		}
		s.Ran++
		if len(x.Matches) > 0 {
			s.WithMatches++
		}
		for _, m := range x.Matches {
			rules[m.ID] = true
		}
		if x.Outcome == emulation.OutcomeMissed || x.Outcome == emulation.OutcomeLogged {
			s.Unalerted++
			if len(x.Matches) > 0 {
				s.UnalertedWithMatches++
			}
		}
		if x.Outcome == emulation.OutcomeBlocked || x.Outcome == emulation.OutcomeDetected {
			s.Alerted++
		}
		if x.Alert != nil {
			c, ok := by[x.Alert.Source]
			if !ok {
				c = &CaughtBy{Source: x.Alert.Source, Label: x.Alert.Label}
				by[x.Alert.Source] = c
			}
			c.Tests++
			if x.Alert.Seconds != nil {
				times = append(times, *x.Alert.Seconds)
			}
		}
	}
	s.DistinctRules = len(rules)
	s.Timed = len(times)
	if m, ok := median(times); ok {
		s.MedianSeconds = &m
	}
	for _, c := range by {
		s.CaughtBy = append(s.CaughtBy, *c)
	}
	sort.Slice(s.CaughtBy, func(a, b int) bool {
		if s.CaughtBy[a].Tests != s.CaughtBy[b].Tests {
			return s.CaughtBy[a].Tests > s.CaughtBy[b].Tests
		}
		return s.CaughtBy[a].Source < s.CaughtBy[b].Source
	})
	return s
}

func median(v []float64) (float64, bool) {
	if len(v) == 0 {
		return 0, false
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	n := len(c)
	if n%2 == 1 {
		return c[n/2], true
	}
	return (c[n/2-1] + c[n/2]) / 2, true
}
