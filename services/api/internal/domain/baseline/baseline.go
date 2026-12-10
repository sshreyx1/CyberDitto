// Package baseline turns a proposed security baseline into the typed twin
// operations the lab agent already understands (services/lab/protocol),
// so it can be tried on a twin before anyone rolls it out
// (docs/adr/0024-baseline-validation.md).
//
// A baseline comes from one of two places, safest first: a selection of
// CyberDitto's own reviewed fix templates, or an uploaded file in a
// declarative format (a CyberDitto baseline in JSON or YAML, a Group
// Policy registry.pol, or an auditpol backup CSV). Nothing in an upload is
// ever executed as code: each entry is parsed into a typed setting,
// checked against the same allow-lists the agent enforces, and anything
// that does not map is listed as "not applied" with the reason. This
// package only parses, checks and compares; it applies nothing.
package baseline

import (
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// Source is where a baseline came from.
type Source string

const (
	// SourceTemplates: a selection of CyberDitto's reviewed fix templates.
	SourceTemplates Source = "templates"
	// SourceUpload: a file someone uploaded.
	SourceUpload Source = "upload"
)

// Format is how an uploaded file was read.
type Format string

const (
	FormatTemplates   Format = "templates"
	FormatCyberDitto  Format = "cyberditto"   // CyberDitto baseline, JSON or YAML
	FormatRegistryPol Format = "registry_pol" // Group Policy Machine\registry.pol
	FormatAuditCSV    Format = "audit_csv"    // auditpol /backup (a GPO's audit.csv)
)

// Status is whether a baseline may be applied to a twin.
type Status string

const (
	// StatusReady: built from reviewed templates; it can be tested.
	StatusReady Status = "ready"
	// StatusPendingApproval: uploaded; an approver must approve applying
	// it to a twin before any run can use it.
	StatusPendingApproval Status = "pending_approval"
	// StatusApproved: an approver approved this exact file (by SHA-256).
	StatusApproved Status = "approved"
)

// Runnable reports whether a baseline in this status may be applied.
func (s Status) Runnable() bool { return s == StatusReady || s == StatusApproved }

// Limits on what an upload may contain. A real security baseline has a
// few hundred settings at most; anything larger is refused before it is
// parsed further.
const (
	MaxUploadBytes = 256 << 10
	MaxItems       = 500
	// maxEntries bounds how many raw entries a parser reads (applied or
	// not) before giving up.
	maxEntries  = 4000
	MaxNameLen  = 120
	maxDescLen  = 1000
	maxNotes    = 200
	maxSkipped  = 500
	maxYAMLNest = 10
)

// Item is one typed setting the baseline applies.
type Item struct {
	Setting protocol.Setting `json:"setting"`
	// Label says in plain words what it does ("Process Creation audit:
	// success").
	Label string `json:"label"`
	// Origin is where it came from in the file ("settings[3]", "entry 12",
	// "line 4") or the template it belongs to.
	Origin string `json:"origin"`
	// Controls are the CyberDitto checks whose reviewed fix touches the
	// same setting: the checks that show its effect.
	Controls []string `json:"controls"`
}

// Skipped is an entry that is not applied, and why. It is never executed.
type Skipped struct {
	Origin      string `json:"origin"`
	Description string `json:"description"`
	Reason      string `json:"reason"`
}

// NoteLevel is how much a lint note matters.
type NoteLevel string

const (
	// NoteWarning: the setting weakens a protection, or goes against a
	// reviewed fix. The baseline can still be tested; the result will
	// show what it did.
	NoteWarning NoteLevel = "warning"
	// NoteInfo: worth knowing (audit-only rules, duplicates).
	NoteInfo NoteLevel = "info"
)

// Note is one lint finding about an item that will be applied.
type Note struct {
	Level   NoteLevel `json:"level"`
	Origin  string    `json:"origin"`
	Message string    `json:"message"`
}

// Plan is a parsed, checked baseline: what would be applied, what would
// not, and what is worth a second look.
type Plan struct {
	Format      Format    `json:"format"`
	Description string    `json:"description,omitempty"`
	Items       []Item    `json:"items"`
	NotApplied  []Skipped `json:"not_applied"`
	Notes       []Note    `json:"notes"`
}

// Settings are the plan's typed operations, in file order.
func (p Plan) Settings() []protocol.Setting {
	out := make([]protocol.Setting, 0, len(p.Items))
	for _, it := range p.Items {
		out = append(out, it.Setting)
	}
	return out
}

// Baseline is a stored, checked baseline.
type Baseline struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Name        string
	Source      Source
	Filename    string
	// SHA256 is of the uploaded bytes (for templates, of the selection),
	// so an approval names exactly what was approved.
	SHA256     string
	Plan       Plan
	Status     Status
	CreatedBy  uuid.UUID
	CreatedAt  time.Time
	ApprovedBy *uuid.UUID
	ApprovedAt *time.Time
}
