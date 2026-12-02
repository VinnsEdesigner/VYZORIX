// Package policy declares the organisation-level policies: the settings an
// organisation makes about itself, which no member can inherit, set or override.
//
// This is deliberately separate from the preference schema. A preference is a
// default a person may override and lives in organization_settings_option; a
// policy is binding and lives in organization_policy. They are separate
// vocabularies with separate lifetimes, so they are separate tables and separate
// validators.
package policy

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"strings"
)

// Kind is the value type a policy accepts.
type Kind int

const (
	// KindBool is a plain on/off policy.
	KindBool Kind = iota
	// KindInt is a bounded integer policy.
	KindInt
	// KindString is a policy restricted to an exhaustive value set.
	KindString
	// KindStringList is a policy holding a set of strings.
	KindStringList
	// KindActionList is a policy holding a set of permission actions.
	KindActionList
	// KindCapabilitySchedules is the per-capability schedule map. Its shape is a
	// nested object, so it has its own validator rather than the generic list one.
	KindCapabilitySchedules
)

// Spec describes one accepted policy key.
//
// Fields are ordered for alignment: the pointer-word fields (any, string, slice)
// come first, then the scalars, so the struct carries no padding.
type Spec struct {
	// Default is the value in force when the organisation has not set the key.
	// It is what "unset" means, and it must be a valid value of the kind.
	Default any
	// Title and Description are shown by the console so a policy explains itself.
	Title       string
	Description string
	// Allowed is the exhaustive value set for KindString, KindStringList and
	// KindActionList.
	Allowed []string
	Kind    Kind
	// Min and Max bound a KindInt policy, inclusive.
	Min int
	Max int
	// AllowZero admits 0 as the "not configured" value for an integer policy
	// whose range would otherwise exclude it. Retention uses this: 0 means "keep
	// forever" while any other value must respect the floor.
	AllowZero bool
}

// Known policy keys. They are constants so a typo is a compile error at the call
// site rather than a silently ignored setting.
const (
	// KeyDisabledCapabilities lists the capabilities switched off for every
	// member regardless of role, permanently. Kept alongside the schedule so a
	// deployment written before schedules existed keeps its meaning.
	KeyDisabledCapabilities = "disabled_capabilities"

	// KeyCapabilitySchedules holds a per-capability schedule: switched off forever,
	// or during recurring windows. A capability is disabled when either this
	// schedule or disabled_capabilities says so.
	KeyCapabilitySchedules = "capability_schedules"

	KeyMFARequired             = "mfa_required"
	KeyInvitationExpiryDays    = "invitation_expiry_days"
	KeyAllowedInvitationDomain = "allowed_invitation_domains"
	KeyAutoSuspendAfter        = "auto_suspend_after"

	KeyTelemetryRetentionDays = "telemetry_retention_days"
	KeyAuditRetentionDays     = "audit_retention_days"
	KeyLogRetentionDays       = "log_retention_days"

	KeyNotifySeverityFloor = "notify_severity_floor"
)

// NotificationSeverities is the accepted set for the notification floor, derived
// from the domain that ranks them. Deriving it rather than listing it here means
// the policy and the code that applies it cannot disagree about what a severity
// is — adding one in the domain adds it to the setting.
var NotificationSeverities = []string{
	string(organization.SeverityInfo),
	string(organization.SeverityWarning),
	string(organization.SeverityCritical),
}

// AuditRetentionFloorDays is the shortest audit retention an organisation may
// choose. A tenant must not be able to erase its own trail faster than the
// deployment's policy allows, so the floor is enforced at write time and is
// declared here rather than buried in a handler.
const AuditRetentionFloorDays = 7

// SwitchableCapabilities is the exhaustive set of actions an organisation may
// switch off. Every entry must be a real permission action, so a switch is a deny
// over an action the guard already evaluates; a name no route carries would be a
// setting that silently does nothing.
//
// pty is deliberately absent: there is no such action. The terminal and its
// recordings are both gated on devices.shell.write, so switching that off closes
// them.
var SwitchableCapabilities = []string{
	"devices.shell.write",
	"devices.usb.write",
	"devices.commands.write",
	"devices.notifications.read",
}

// Schema is the allowlist of policy keys. It is the single source for
// validation, for the API's GET response, and for the console's rendering, so a
// new policy is one entry rather than a validator plus a form field.
var Schema = map[string]Spec{
	KeyDisabledCapabilities: {
		Kind:        KindActionList,
		Default:     []string{},
		Title:       "Disabled capabilities",
		Description: "Capabilities switched off permanently for every member, whatever their role.",
		Allowed:     SwitchableCapabilities,
	},
	KeyCapabilitySchedules: {
		Kind:        KindCapabilitySchedules,
		Default:     map[string]any{},
		Title:       "Capability schedules",
		Description: "When each capability is switched off: forever, or during recurring windows. A capability is off when this schedule or the permanent list says so.",
	},
	KeyMFARequired: {
		Kind:        KindBool,
		Default:     false,
		Title:       "Require multi-factor authentication",
		Description: "A member who has not enrolled multi-factor authentication cannot open a session in this organisation.",
	},
	KeyInvitationExpiryDays: {
		Kind:        KindInt,
		Default:     7,
		Min:         1,
		Max:         30,
		Title:       "Invitation expiry",
		Description: "How many days an invitation stays valid. Invitations already sent keep the expiry they were created with.",
	},
	KeyAllowedInvitationDomain: {
		Kind:        KindStringList,
		Default:     []string{},
		Title:       "Allowed invitation domains",
		Description: "When set, invitations may only be sent to these domains. An empty list allows any domain.",
	},
	KeyAutoSuspendAfter: {
		Kind:        KindInt,
		Default:     5,
		Min:         1,
		Max:         50,
		Title:       "Lock out after failed logins",
		Description: "Access to this organisation is locked for a period after this many consecutive failed logins. The lock lifts on its own; the account is not suspended.",
	},
	KeyTelemetryRetentionDays: {
		Kind:        KindInt,
		Default:     0,
		AllowZero:   true,
		Min:         0,
		Max:         3650,
		Title:       "Telemetry retention",
		Description: "Days of telemetry to keep. 0 keeps it indefinitely.",
	},
	KeyAuditRetentionDays: {
		Kind:        KindInt,
		Default:     0,
		AllowZero:   true,
		Min:         AuditRetentionFloorDays,
		Max:         3650,
		Title:       "Activity log retention",
		Description: "Days of activity log to keep. 0 keeps it indefinitely; any other value must be at least the deployment minimum.",
	},
	KeyLogRetentionDays: {
		Kind:        KindInt,
		Default:     0,
		AllowZero:   true,
		Min:         0,
		Max:         3650,
		Title:       "Device log retention",
		Description: "Days of device logs to keep. 0 keeps them indefinitely.",
	},
	KeyNotifySeverityFloor: {
		Kind:        KindString,
		Default:     "info",
		Title:       "Notification severity floor",
		Description: "Notifications below this severity are not delivered on any channel.",
		Allowed:     NotificationSeverities,
	},
}

// IsKnown reports whether key is an accepted policy.
func IsKnown(key string) bool {
	_, ok := Schema[key]
	return ok
}

// Keys returns every accepted policy key, sorted so the API response and the
// console render deterministically.
func Keys() []string {
	keys := make([]string, 0, len(Schema))
	for key := range Schema {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	return keys
}

// Validate rejects an unknown key or a value of the wrong kind or outside the
// accepted set.
func Validate(key string, value any) error {
	spec, ok := Schema[key]
	if !ok {
		return fmt.Errorf("%w: unknown policy %q", ErrValidation, key)
	}

	switch spec.Kind {
	case KindBool:
		if _, isBool := value.(bool); !isBool {
			return fmt.Errorf("%w: policy %q must be a boolean", ErrValidation, key)
		}
	case KindInt:
		return validateInt(key, spec, value)
	case KindString:
		str, isString := value.(string)
		if !isString {
			return fmt.Errorf("%w: policy %q must be a string", ErrValidation, key)
		}
		if !slices.Contains(spec.Allowed, str) {
			return fmt.Errorf("%w: policy %q has an unsupported value", ErrValidation, key)
		}
	case KindStringList, KindActionList:
		return validateList(key, spec, value)
	case KindCapabilitySchedules:
		return validateCapabilitySchedules(value)
	}

	return nil
}

// ToCapabilitySchedules decodes a stored schedule map out of the value shape it
// arrives in. It is exported so the resolver in application/organization reads the
// same decoding the validator uses.
func ToCapabilitySchedules(value any) (CapabilitySchedules, bool) {
	return asScheduleMap(value)
}

// validateCapabilitySchedules checks the per-capability schedule map: every key
// must be a switchable capability, and every schedule must be evaluable.
func validateCapabilitySchedules(value any) error {
	entries, ok := asScheduleMap(value)
	if !ok {
		return fmt.Errorf("%w: capability_schedules must be a map of schedules", ErrValidation)
	}

	for action, schedule := range entries {
		if !slices.Contains(SwitchableCapabilities, action) {
			return fmt.Errorf("%w: %q is not a switchable capability", ErrValidation, action)
		}

		if err := ValidateSchedule(schedule); err != nil {
			return err
		}
	}

	return nil
}

// asScheduleMap accepts the shapes the map arrives in: a typed map from Go
// callers, or a map[string]any from JSON decoding.
func asScheduleMap(value any) (CapabilitySchedules, bool) {
	switch m := value.(type) {
	case CapabilitySchedules:
		return m, true
	case map[string]CapabilitySchedule:
		return CapabilitySchedules(m), true
	case map[string]any:
		out := make(CapabilitySchedules, len(m))

		for action, raw := range m {
			schedule, ok := asSchedule(raw)
			if !ok {
				return nil, false
			}
			out[action] = schedule
		}

		return out, true
	default:
		return nil, false
	}
}

// asSchedule converts one decoded JSON object into a CapabilitySchedule.
func asSchedule(value any) (CapabilitySchedule, bool) {
	m, ok := value.(map[string]any)
	if !ok {
		return CapabilitySchedule{}, false
	}

	var s CapabilitySchedule

	if mode, ok := m["mode"].(string); ok {
		s.Mode = mode
	}

	if zone, ok := m["zone"].(string); ok {
		s.Zone = zone
	}

	if rawWindows, ok := m["windows"].([]any); ok {
		for _, rawWindow := range rawWindows {
			if window, isWindow := asWindow(rawWindow); isWindow {
				s.Windows = append(s.Windows, window)
			}
		}
	}

	return s, true
}

func asWindow(value any) (ScheduleWindow, bool) {
	m, ok := value.(map[string]any)
	if !ok {
		return ScheduleWindow{}, false
	}

	var w ScheduleWindow

	if rawDays, ok := m["days"].([]any); ok {
		for _, rawDay := range rawDays {
			if n, isInt := asInt(rawDay); isInt {
				w.Days = append(w.Days, n)
			}
		}
	}

	if n, ok := asInt(m["startMinute"]); ok {
		w.StartMinute = n
	}

	if n, ok := asInt(m["endMinute"]); ok {
		w.EndMinute = n
	}

	return w, true
}

// validateInt checks an integer policy against its bounds. Zero is the
// "not configured" value for every integer policy that declares AllowZero, so it
// is accepted even when it sits below an otherwise positive range.
func validateInt(key string, spec Spec, value any) error {
	n, isInt := asInt(value)
	if !isInt {
		return fmt.Errorf("%w: policy %q must be an integer", ErrValidation, key)
	}

	if n == 0 && spec.AllowZero {
		return nil
	}

	if n < spec.Min || n > spec.Max {
		return fmt.Errorf("%w: policy %q must be between %d and %d", ErrValidation, key, spec.Min, spec.Max)
	}

	return nil
}

// validateList checks every element of a list policy against its allowed set.
// An empty Allowed means the list is free-form (the invitation-domain policy),
// so each element is validated by its own rule instead.
func validateList(key string, spec Spec, value any) error {
	list, ok := ToStringSlice(value)
	if !ok {
		return fmt.Errorf("%w: policy %q must be a list of strings", ErrValidation, key)
	}

	for _, item := range list {
		if len(spec.Allowed) > 0 && !slices.Contains(spec.Allowed, item) {
			return fmt.Errorf("%w: policy %q has an unsupported value %q", ErrValidation, key, item)
		}
	}

	if key == KeyAllowedInvitationDomain {
		return validateDomains(list)
	}

	return nil
}

// validateDomains checks that every entry is a bare DNS domain.
//
// A domain is matched against the whole domain part of an address, so anything
// that is not a plain domain would make the match meaningless: an entry with a
// leading dot, a scheme, an @ or a path would silently never match, or worse,
// match more than intended.
func validateDomains(domains []string) error {
	for _, domain := range domains {
		if !isValidDomain(domain) {
			return fmt.Errorf("%w: %q is not a valid domain", ErrValidation, domain)
		}
	}

	return nil
}

// isValidDomain reports whether s is a plain DNS name: at least two labels, no
// empty label, and every character a letter, digit or hyphen.
//
// A label may not start or end with a hyphen, which is what RFC 1034 requires and
// what stops "-evil.io" and "evil-.io" being accepted.
func isValidDomain(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}

	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return false
	}

	for _, label := range labels {
		if label == "" || len(label) > 63 {
			return false
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !isDomainChar(r) {
				return false
			}
		}
	}

	return true
}

// isDomainChar reports whether r may appear in a DNS label: an ASCII letter, a
// digit or a hyphen. Anything else — including an @, a slash or a space — would
// make the domain match meaningless.
func isDomainChar(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z':
		return true
	case r >= 'A' && r <= 'Z':
		return true
	case r >= '0' && r <= '9':
		return true
	case r == '-':
		return true
	default:
		return false
	}
}

// Decode converts a stored JSON value into the Go value the policy holds.
func Decode(key, raw string) (any, error) {
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return nil, fmt.Errorf("%w: policy %q is not valid JSON: %v", ErrValidation, key, err)
	}

	if err := Validate(key, value); err != nil {
		return nil, err
	}

	return value, nil
}

// ToStringSlice accepts the shapes a list arrives in: a []string from Go
// callers, or a []any from JSON decoding.
func ToStringSlice(value any) ([]string, bool) {
	switch list := value.(type) {
	case []string:
		return list, true
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			str, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, str)
		}
		return out, true
	default:
		return nil, false
	}
}

// asInt coerces the integer kinds a caller may use. JSON decoding yields
// float64; Go callers and tests pass int. A non-integral float is rejected so
// 7.5 does not silently truncate to 7.
func asInt(value any) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n != float64(int(n)) {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}
