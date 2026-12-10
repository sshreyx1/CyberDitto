package iam

// Capability is a single authorizable action. Handlers check capabilities,
// never roles directly, so the mapping stays in one place
// (docs/MASTER_PLAN.md §6.2: "check on every handler via a single policy
// function"). This table is also what the authZ-matrix tests enumerate.
type Capability string

const (
	CapViewWorkspace    Capability = "workspace:view"
	CapManageMembers    Capability = "members:manage"
	CapManageAssets     Capability = "assets:manage"
	CapViewAssets       Capability = "assets:view"
	CapManageTwins      Capability = "twins:manage"
	CapViewTwins        Capability = "twins:view"
	CapRunAssessment    Capability = "assessments:run"
	CapViewAssessments  Capability = "assessments:view"
	CapViewEmulation    Capability = "emulation:view"
	CapRunEmulation     Capability = "emulation:run"     // requires Approver, see Can
	CapApplyRemediation Capability = "remediation:apply" // requires Approver, see Can
	CapViewAuditLog     Capability = "audit:view"
	CapUseCopilot       Capability = "copilot:use"        // ask Ditto Copilot (read-only tools; proposals need CapRunEmulation to approve)
	CapManageTokens     Capability = "tokens:manage"      // create/list/revoke one's own read-only API tokens
	CapUploadSnapshots  Capability = "snapshots:upload"   // send a collector snapshot for an existing asset
	CapTrustSigningKeys Capability = "signing_keys:trust" // re-pin a machine's collector key after a reinstall (docs/adr/0023)
)

// roleCapabilities is the base grant per role, before the Approver overlay.
var roleCapabilities = map[Role]map[Capability]bool{
	RoleOwner: {
		CapViewWorkspace: true, CapManageMembers: true,
		CapManageAssets: true, CapViewAssets: true, CapUploadSnapshots: true,
		CapManageTwins: true, CapViewTwins: true,
		CapRunAssessment: true, CapViewAssessments: true, CapViewEmulation: true,
		CapRunEmulation: true, CapApplyRemediation: true,
		CapViewAuditLog: true, CapUseCopilot: true, CapManageTokens: true,
		CapTrustSigningKeys: true,
	},
	RoleAdmin: {
		CapViewWorkspace: true, CapManageMembers: true,
		CapManageAssets: true, CapViewAssets: true, CapUploadSnapshots: true,
		CapManageTwins: true, CapViewTwins: true,
		CapRunAssessment: true, CapViewAssessments: true, CapViewEmulation: true,
		CapRunEmulation: true, CapApplyRemediation: true,
		CapViewAuditLog: true, CapUseCopilot: true, CapManageTokens: true,
		CapTrustSigningKeys: true,
	},
	RoleAnalyst: {
		CapViewWorkspace: true,
		CapManageAssets:  true, CapViewAssets: true, CapUploadSnapshots: true,
		CapManageTwins: true, CapViewTwins: true,
		CapRunAssessment: true, CapViewAssessments: true, CapViewEmulation: true,
		CapRunEmulation: true, CapApplyRemediation: true,
		CapUseCopilot: true, CapManageTokens: true,
	},
	RoleViewer: {
		CapViewWorkspace:   true,
		CapViewAssets:      true,
		CapViewTwins:       true,
		CapViewAssessments: true,
		CapViewEmulation:   true,
		CapUseCopilot:      true,
		CapManageTokens:    true,
	},
}

// approverGated capabilities additionally require Membership.Approver = true,
// regardless of role (docs/MASTER_PLAN.md §6.4 invariant 4: every attack run
// and remediation apply needs a recorded authorisation acknowledgement by an
// approver).
var approverGated = map[Capability]bool{
	CapRunEmulation:     true,
	CapApplyRemediation: true,
}

// Can is the single authZ policy function. Every HTTP handler that mutates
// or reads workspace-scoped state must call this rather than inspecting
// Role directly.
func Can(m Membership, cap Capability) bool {
	if !m.Role.Valid() {
		return false
	}
	caps := roleCapabilities[m.Role]
	if caps == nil || !caps[cap] {
		return false
	}
	if approverGated[cap] && !m.Approver {
		return false
	}
	return true
}

// Scope limits what a credential can do on top of the membership's role.
// Sessions are unscoped (the full role); API tokens carry ScopeRead.
type Scope string

const (
	ScopeFull Scope = ""
	// ScopeRead allows only the view capabilities: an API token used by the
	// MCP server can read posture data and nothing else — not even ask the
	// Copilot, mint tokens, or export anything that changes state.
	ScopeRead Scope = "read"
	// ScopeUpload allows only sending snapshots: the token a remote
	// machine's collector uses to upload its own scan, and nothing else.
	ScopeUpload Scope = "upload"
)

var uploadCapabilities = map[Capability]bool{CapUploadSnapshots: true}

var readCapabilities = map[Capability]bool{
	CapViewWorkspace: true, CapViewAssets: true, CapViewTwins: true,
	CapViewAssessments: true, CapViewEmulation: true,
}

// CanScoped is Can intersected with a credential scope.
func CanScoped(m Membership, scope Scope, cap Capability) bool {
	if !Can(m, cap) {
		return false
	}
	switch scope {
	case ScopeFull:
		return true
	case ScopeRead:
		return readCapabilities[cap]
	case ScopeUpload:
		return uploadCapabilities[cap]
	default:
		return false
	}
}
