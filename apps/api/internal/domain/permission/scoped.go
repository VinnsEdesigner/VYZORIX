// Package permission provides scoped, resource-aware authorization. A
// permission is an action granted on a resource scope, where the scope is a
// hierarchical resource path (for example "devices:imei:<id>") that may end in
// a trailing wildcard ("devices:*"). Evaluation matches a user's action
// and scope against its granted permissions rather than relying on role tier
// alone. This is the scoped-RBAC model the coarse role-bundle replaced.
package permission

import "strings"

// Action is a resource-scoped operation, for example "devices.read". Resource
// actions are declared in resources.go; the constants here are the three axes
// that are not organisation resources.
type Action string

const (
	// Org bootstrap: held by every authenticated account so a new user can list
	// and create their first organisation. Deployment-scoped, never an org grant.
	ActionOrgList   Action = "org.list"
	ActionOrgCreate Action = "org.create"

	// Personal: the caller's own account. Identity-derived, never an org grant.
	ActionAccountRead    Action = "account.read"
	ActionAccountWrite   Action = "account.write"
	ActionInvitationRead Action = "invitation.read"
)

// Well-known resource scope prefixes. A scope is a sequence of `prefix:id`
// segments optionally ending with a trailing wildcard `:*`.
const (
	ScopeDevices     = "devices"
	ScopeOrg         = "org"
	ScopeUpdates     = "updates"
	ScopeTelemetry   = "telemetry"
	ScopeDiagnostics = "diagnostics"
	ScopeInbox       = "inbox"
	// ScopeInstance is the deployment itself; disjoint from every org scope.
	ScopeInstance = "instance"
	// ScopePersonal is the caller's own account. It is identity-derived — the
	// caller is the subject — rather than granted by a membership, so it is
	// disjoint from every org scope and from the instance scope.
	ScopePersonal = "personal"
)

// ScopedPermission is one action granted on one resource scope.
type ScopedPermission struct {
	Action Action
	Scope  string
}

// ScopedPermissions is the set a user may act with in an organization.
type ScopedPermissions []ScopedPermission

// Grants reports whether the set grants `action` on the resource `scope`. A
// grant matches when the requested scope equals the granted scope or sits under
// the granted scope's trailing wildcard.
func (s ScopedPermissions) Grants(action Action, scope string) bool {
	for _, p := range s {
		if p.Action == action && MatchScope(p.Scope, scope) {
			return true
		}
	}
	return false
}

// MatchScope reports whether a granted scope covers a target scope. A trailing
// ":*" in the grant is a prefix wildcard, so "devices:*" covers every device.
// Wildcards anywhere else are invalid and never match (fail closed).
func MatchScope(grant, target string) bool {
	if grant == "" || target == "" {
		return false
	}
	if !ValidScope(grant) || !ValidScope(target) {
		return false
	}
	if grant == target {
		return true
	}
	// Trailing wildcard: match as a prefix.
	if strings.HasSuffix(grant, ":*") {
		prefix := grant[:len(grant)-1] // Strip the wildcard itself.
		return strings.HasPrefix(target, prefix)
	}
	return false
}

// ValidScope reports whether a scope string is well-formed: non-empty segments,
// and a wildcard only permitted as the final character. Wildcards in any other
// position or a bare empty segment make the scope invalid.
func ValidScope(scope string) bool {
	if scope == "" {
		return false
	}
	star := strings.Index(scope, "*")
	if star >= 0 && star != len(scope)-1 {
		return false // Wildcard only allowed as the trailing character.
	}
	for _, seg := range strings.Split(scope, ":") {
		if seg == "" {
			return false
		}
	}
	return true
}

// BuildScope joins a resource prefix and id into a scope string.
func BuildScope(prefix, id string) string {
	if id == "" {
		return prefix
	}
	return prefix + ":" + id
}

// WildcardScope returns the wildcard form of a resource prefix, e.g. "devices:*".
func WildcardScope(prefix string) string {
	return prefix + ":*"
}

// Capability tags — the second authorization axis.
//
// The scoped engine above answers "on which resource may this user act?".
// Tags answer a different question: "does this role hold the capability an API
// requires?". The two compose; neither implies the other. A capability tag is
// written "dimension:value" and carries no resource identity — the resource axis
// stays in Scope, so there is exactly one source of truth for it.

// Tag is one capability attribute of the form "dimension:value".
type Tag string

const (
	// Data sensitivity.
	DataPublic   Tag = "data:public"
	DataApp      Tag = "data:app"
	DataHardware Tag = "data:hardware"
	DataPrivate  Tag = "data:private"

	// Operation.
	OpRead  Tag = "op:read"
	OpWrite Tag = "op:write"

	// Android permission class the API needs at runtime.
	ProtectionNormal    Tag = "protection:normal"
	ProtectionDangerous Tag = "protection:dangerous"
	ProtectionSignature Tag = "protection:signature"

	// Who may see the result.
	VisibilityPublic  Tag = "visibility:public"
	VisibilityPrivate Tag = "visibility:private"

	// Hardware touched. Only HwUsb exists because only USB is in the catalog;
	// camera/location/mic are added with their APIs, not before. A tag no
	// requirement names is inert — it would make a role look like it holds a
	// capability that no check consults.
	HwUsb Tag = "hw:usb"

	// Bluetooth is the second hardware capability: it turns a radio on and off and
	// pairs with physical devices, the same class as USB.
	HwBluetooth Tag = "hw:bluetooth"
)

// Tier is a device's state capability level, read from the device record and
// never asserted by a caller. An unrooted device can never be handed an API that
// requires a higher tier, because resolution intersects on MinTier.
type Tier int

const (
	// TierUnrooted is a stock device: app-private storage and the UsbManager path.
	TierUnrooted Tier = 1
	// TierShell adds a wireless-debugging shell: the device's own `adb shell` as
	// uid 2000, which reaches package management, the full logcat and the platform's
	// shell tools without root. It does not add root-only paths.
	TierShell Tier = 2
	// TierRooted is unrestricted: direct device nodes and full filesystem access.
	TierRooted Tier = 3
)

// TagSet is an unordered set of capability tags held by a role, a path, or a
// requirement check.
type TagSet []Tag

// AllTags is every capability tag the system defines. It exists so a test can
// assert each one is actually required by a catalog entry: a tag nothing names
// is inert, and it makes a role look like it holds a capability no check
// consults.
var AllTags = []Tag{
	DataPublic, DataApp, DataHardware, DataPrivate,
	OpRead, OpWrite,
	ProtectionNormal, ProtectionDangerous, ProtectionSignature,
	VisibilityPublic, VisibilityPrivate,
	HwUsb, HwBluetooth,
}

// Has reports whether the set contains t.
func (s TagSet) Has(t Tag) bool {
	for _, have := range s {
		if have == t {
			return true
		}
	}
	return false
}

// Requirement is a capability requirement expressed as three tag sets. All must
// be held, at least one of Any must be held, and none of Deny may be held. Any
// and Deny are what a flat conjunction cannot express: UsbApi works on tier 1 OR
// tier 2 (Any), and a deny makes a boundary readable without reading the
// complement of a grant.
type Requirement struct {
	All  []Tag
	Any  []Tag
	Deny []Tag
}

// SatisfiedBy reports whether grant holds every tag the requirement demands.
//
// Fail-closed: an empty requirement is satisfied by an empty grant (an API that
// needs nothing needs nothing), but a requirement with tags is never satisfied by
// a grant that lacks them. There is deliberately no "empty grant means
// everything" case — that inversion is what made the earlier sketch fail open.
func (r Requirement) SatisfiedBy(grant TagSet) bool {
	for _, t := range r.All {
		if !grant.Has(t) {
			return false
		}
	}
	if len(r.Any) > 0 {
		found := false
		for _, t := range r.Any {
			if grant.Has(t) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	for _, t := range r.Deny {
		if grant.Has(t) {
			return false
		}
	}
	return true
}

// The filesystem is NOT modelled here.
//
// An earlier revision of this package carried a PathPolicy/PathBindable model
// with fs:* tags, mirroring the device's bind rules. It was removed: the server
// has no filesystem, so it could not enforce any of it, and nothing consumed it.
// It had also drifted — it listed `rootfs`, `overlay` and `android.sock` as an
// "sandbox zone" to protect, when the rootfs is the container's own root and the
// socket is the door exists to open.
//
// Bind rules are a device concern and live in exactly one place:
// `ProotLauncher.binds()` and `ProotLauncher.isSandboxZonePath()` in the Android
// repo, where the closed-world list and the sandbox-zone assertion actually run.
// Duplicating them here would give two sources of truth for one boundary.
