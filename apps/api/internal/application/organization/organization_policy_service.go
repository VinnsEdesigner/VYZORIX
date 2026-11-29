package organization

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
)

// PolicyService reads and writes the organisation-level policies.
//
// A policy is not a preference: no member can inherit or override it, so this
// service never consults the user tier. It exists so the policy vocabulary and
// its validation live in one place, and so the enforcement points (the scope
// guard, login, invitations, notifications) share one reader.
type PolicyService struct {
	repo policy.Repository
}

// NewPolicyService creates a new PolicyService.
func NewPolicyService(repo policy.Repository) *PolicyService {
	return &PolicyService{repo: repo}
}

// Resolved is one policy's effective value: what the organisation set, or the
// schema default when it set nothing.
//
// There is deliberately no "configured" flag: no caller needs to distinguish the
// two, and carrying one that nobody reads invites a future reader to treat the
// default as a decision the organisation made.
type Resolved struct {
	Value any
}

// ValueChange is one policy's before/after, so the caller can name what moved.
type ValueChange struct {
	Old    any
	New    any
	HadOld bool
	IsSet  bool
}

// Effective returns the organisation's policy values, with the schema default
// filled in for every key it has not set. The result always carries every known
// key, so a caller never has to distinguish "absent" from "default".
func (s *PolicyService) Effective(ctx context.Context, orgID string) (map[string]Resolved, error) {
	out := make(map[string]Resolved, len(policy.Schema))

	for key, spec := range policy.Schema {
		out[key] = Resolved{Value: spec.Default}
	}

	if orgID == "" || s.repo == nil {
		return out, nil
	}

	settings, err := s.repo.List(ctx, orgID)
	if err != nil {
		return nil, err
	}

	for _, setting := range settings {
		value, decodeErr := policy.Decode(setting.Key, setting.Value)
		if decodeErr != nil {
			// A stored value that no longer validates is skipped rather than
			// failing every reader: the organisation falls back to the default
			// for that key, and the bad row is reported for an operator to fix.
			slog.Warn("skipping undecodable organisation policy",
				"org_id", orgID, "key", setting.Key, "error", decodeErr)

			continue
		}

		out[setting.Key] = Resolved{Value: value}
	}

	return out, nil
}

// Explicit returns only the policies the organisation has set, as a flat map.
// This is what the GET endpoint returns: what the organisation decided, never
// the schema defaults standing in for it.
func (s *PolicyService) Explicit(ctx context.Context, orgID string) (map[string]any, error) {
	if orgID == "" || s.repo == nil {
		return map[string]any{}, nil
	}

	settings, err := s.repo.List(ctx, orgID)
	if err != nil {
		return nil, err
	}

	out := make(map[string]any, len(settings))

	for _, setting := range settings {
		value, decodeErr := policy.Decode(setting.Key, setting.Value)
		if decodeErr != nil {
			continue
		}

		out[setting.Key] = value
	}

	return out, nil
}

// DisabledCapabilitiesAt returns every capability the organisation has switched
// off at instant now: the permanently-disabled list, plus any capability whose
// schedule is active.
//
// The schedule is evaluated here, against the clock, so "off from 18:00" is
// enforced only then. The guard calls this on every gated request, so the union is
// computed once per request from the cached policy read.
func (s *PolicyService) DisabledCapabilitiesAt(ctx context.Context, orgID string, now time.Time) ([]string, error) {
	resolved, err := s.Effective(ctx, orgID)
	if err != nil {
		return nil, err
	}

	return DisabledCapabilitiesFrom(resolved, now), nil
}

// DisabledCapabilitiesFrom is the pure form: the union of the permanent list and
// the schedules active at now, given an already-resolved policy set. It is
// exported so the request-time enforcement and the capability report agree by
// construction rather than by two copies of the rule.
func DisabledCapabilitiesFrom(resolved map[string]Resolved, now time.Time) []string {
	permanent, _ := PolicyStringList(resolved, policy.KeyDisabledCapabilities)
	scheduled := schedulesFrom(resolved).DisabledAt(now)

	if len(scheduled) == 0 {
		return permanent
	}

	seen := make(map[string]struct{}, len(permanent)+len(scheduled))
	out := make([]string, 0, len(permanent)+len(scheduled))

	for _, action := range append(append([]string{}, permanent...), scheduled...) {
		if _, dup := seen[action]; dup {
			continue
		}
		seen[action] = struct{}{}
		out = append(out, action)
	}

	sort.Strings(out)

	return out
}

// schedulesFrom reads the schedule map out of a resolved policy set.
func schedulesFrom(resolved map[string]Resolved) policy.CapabilitySchedules {
	entry, ok := resolved[policy.KeyCapabilitySchedules]
	if !ok {
		return nil
	}

	schedules, _ := policy.ToCapabilitySchedules(entry.Value)

	return schedules
}

// PolicyStringList reads a list value out of an effective policy set. It is
// exported because the enforcement helpers live in the api package while the
// resolved shape lives here.
func PolicyStringList(resolved map[string]Resolved, key string) ([]string, bool) {
	entry, ok := resolved[key]
	if !ok {
		return nil, false
	}

	return policy.ToStringSlice(entry.Value)
}

// PolicyInt reads an integer value out of an effective policy set.
func PolicyInt(resolved map[string]Resolved, key string) (int, bool) {
	entry, ok := resolved[key]
	if !ok {
		return 0, false
	}

	switch n := entry.Value.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

// PolicyBool reads a boolean value out of an effective policy set.
func PolicyBool(resolved map[string]Resolved, key string) (bool, bool) {
	entry, ok := resolved[key]
	if !ok {
		return false, false
	}

	value, isBool := entry.Value.(bool)

	return value, isBool
}

// PolicyString reads a string value out of an effective policy set.
func PolicyString(resolved map[string]Resolved, key string) (string, bool) {
	entry, ok := resolved[key]
	if !ok {
		return "", false
	}

	str, isStr := entry.Value.(string)

	return str, isStr
}

// NotificationSeverityFloor returns the organisation's notification floor, or ""
// when it has set none. It implements the notification service's
// SeverityFloorSource.
func (s *PolicyService) NotificationSeverityFloor(ctx context.Context, orgID string) (string, error) {
	resolved, err := s.Effective(ctx, orgID)
	if err != nil {
		return "", err
	}

	floor, _ := PolicyString(resolved, policy.KeyNotifySeverityFloor)

	return floor, nil
}

// LockoutThreshold returns the organisation's failed-login threshold, or 0 when
// it has set none. It implements the login handler's LockoutPolicySource.
func (s *PolicyService) LockoutThreshold(ctx context.Context, orgID string) (int, error) {
	resolved, err := s.Effective(ctx, orgID)
	if err != nil {
		return 0, err
	}

	threshold, _ := PolicyInt(resolved, policy.KeyAutoSuspendAfter)

	return threshold, nil
}

// MFARequired implements auth.MFARequirementSource: whether the organisation
// requires its members to have enrolled MFA.
func (s *PolicyService) MFARequired(ctx context.Context, orgID string) (bool, error) {
	resolved, err := s.Effective(ctx, orgID)
	if err != nil {
		return false, err
	}

	required, _ := PolicyBool(resolved, policy.KeyMFARequired)

	return required, nil
}

// InvitationExpiryDays implements InvitationPolicySource: the organisation's
// invitation lifetime in days.
func (s *PolicyService) InvitationExpiryDays(ctx context.Context, orgID string) (int, error) {
	resolved, err := s.Effective(ctx, orgID)
	if err != nil {
		return 0, err
	}

	days, _ := PolicyInt(resolved, policy.KeyInvitationExpiryDays)

	return days, nil
}

// AllowedInvitationDomains implements InvitationPolicySource.
func (s *PolicyService) AllowedInvitationDomains(ctx context.Context, orgID string) ([]string, error) {
	resolved, err := s.Effective(ctx, orgID)
	if err != nil {
		return nil, err
	}

	domains, _ := PolicyStringList(resolved, policy.KeyAllowedInvitationDomain)

	return domains, nil
}

// Update validates a flat map against the policy schema, then upserts the set
// keys and deletes the cleared ones. It returns the previous value for each
// changed key so the caller can audit what actually moved.
func (s *PolicyService) Update(ctx context.Context, orgID, updatedBy string, updates map[string]any) (map[string]OptionChange, error) {
	for key, value := range updates {
		if value == nil {
			// A nil value clears the key; the key itself must still be known so a
			// typo never silently no-ops.
			if !policy.IsKnown(key) {
				return nil, policy.ErrValidation
			}

			continue
		}

		if err := policy.Validate(key, value); err != nil {
			return nil, err
		}
	}

	current, err := s.Explicit(ctx, orgID)
	if err != nil {
		return nil, err
	}

	setValues := make(map[string]string, len(updates))

	var clearKeys []string

	changes := make(map[string]OptionChange, len(updates))

	for key, value := range updates {
		oldValue, hadOld := current[key]

		if value == nil {
			if !hadOld {
				continue
			}

			clearKeys = append(clearKeys, key)
			changes[key] = OptionChange{Old: oldValue, HadOld: true}

			continue
		}

		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}

		setValues[key] = string(encoded)
		changes[key] = OptionChange{New: value, Old: oldValue, HadOld: hadOld, IsSet: true}
	}

	if len(setValues) == 0 && len(clearKeys) == 0 {
		return changes, nil
	}

	if err := s.repo.Apply(ctx, orgID, updatedBy, setValues, clearKeys); err != nil {
		return nil, err
	}

	return changes, nil
}
