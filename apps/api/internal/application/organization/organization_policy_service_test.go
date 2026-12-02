package organization

import (
	"context"
	"errors"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

func newPolicyService(t *testing.T) (*PolicyService, *storage.SQLite) {
	t.Helper()
	s := setupOrgSettingsTestDB(t)
	seedOrg(t, s)
	return NewPolicyService(storage.NewPolicyRepository(s.DB())), s
}

// TestPolicyEffectiveFillsDefaults proves an unset policy reports its schema
// default rather than an empty value: a reader must never have to distinguish
func TestPolicyEffectiveFillsDefaults(t *testing.T) {
	svc, _ := newPolicyService(t)

	got, err := svc.Effective(context.Background(), "org-1")
	if err != nil {
		t.Fatalf("effective: %v", err)
	}

	for key, spec := range policy.Schema {
		resolved, ok := got[key]
		if !ok {
			t.Errorf("%s missing from the effective set", key)

			continue
		}
		if !equalValue(resolved.Value, spec.Default) {
			t.Errorf("%s = %v, want default %v", key, resolved.Value, spec.Default)
		}
	}

	// Nothing was set, so the explicit set is empty.
	explicit, err := svc.Explicit(context.Background(), "org-1")
	if err != nil {
		t.Fatalf("explicit: %v", err)
	}
	if len(explicit) != 0 {
		t.Errorf("explicit set = %v, want empty", explicit)
	}
}

// TestPolicyUpdateAndClear proves the write path: a set key is readable back as
// configured, and a cleared key returns to its default.
func TestPolicyUpdateAndClear(t *testing.T) {
	svc, _ := newPolicyService(t)
	ctx := context.Background()

	changes, err := svc.Update(ctx, "org-1", "op-1", map[string]any{
		policy.KeyMFARequired:             true,
		policy.KeyAutoSuspendAfter:        3,
		policy.KeyDisabledCapabilities:    []any{"devices.shell.write", "devices.usb.write"},
		policy.KeyAllowedInvitationDomain: []any{"acme.io"},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(changes) != 4 {
		t.Fatalf("got %d changes, want 4", len(changes))
	}

	effective, err := svc.Effective(ctx, "org-1")
	if err != nil {
		t.Fatalf("effective: %v", err)
	}
	if effective[policy.KeyMFARequired].Value != true {
		t.Errorf("mfa_required = %v, want true", effective[policy.KeyMFARequired].Value)
	}

	explicit, err := svc.Explicit(ctx, "org-1")
	if err != nil {
		t.Fatalf("explicit: %v", err)
	}
	caps, ok := policy.ToStringSlice(explicit[policy.KeyDisabledCapabilities])
	if !ok || len(caps) != 2 || caps[0] != "devices.shell.write" || caps[1] != "devices.usb.write" {
		t.Errorf("disabled capabilities = %v, want [devices.shell.write devices.usb.write]", caps)
	}

	// Clearing with nil returns the key to its default.
	if _, err := svc.Update(ctx, "org-1", "op-1", map[string]any{policy.KeyMFARequired: nil}); err != nil {
		t.Fatalf("clear: %v", err)
	}

	after, err := svc.Effective(ctx, "org-1")
	if err != nil {
		t.Fatalf("effective after clear: %v", err)
	}
	afterExplicit, err := svc.Explicit(ctx, "org-1")
	if err != nil {
		t.Fatalf("explicit after clear: %v", err)
	}
	if _, present := afterExplicit[policy.KeyMFARequired]; present {
		t.Error("mfa_required should no longer be set after being cleared")
	}
	if after[policy.KeyMFARequired].Value != false {
		t.Errorf("mfa_required = %v, want the default false", after[policy.KeyMFARequired].Value)
	}
}

// TestPolicyUpdateRejectsUnknownKey proves an unknown key is refused before
// anything is written, so a typo never half-applies a bulk patch.
func TestPolicyUpdateRejectsUnknownKey(t *testing.T) {
	svc, _ := newPolicyService(t)
	ctx := context.Background()

	_, err := svc.Update(ctx, "org-1", "op-1", map[string]any{
		policy.KeyMFARequired: true,
		"not_a_policy":        "x",
	})
	if !errors.Is(err, policy.ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}

	explicit, err := svc.Explicit(ctx, "org-1")
	if err != nil {
		t.Fatalf("explicit: %v", err)
	}
	if len(explicit) != 0 {
		t.Errorf("a rejected update wrote %v", explicit)
	}
}

// TestPolicyUpdateRejectsNonSwitchableCapability is the K1 guard at the service
// boundary: an organisation cannot switch off something the guard does not know.
func TestPolicyUpdateRejectsNonSwitchableCapability(t *testing.T) {
	svc, _ := newPolicyService(t)

	_, err := svc.Update(context.Background(), "org-1", "op-1", map[string]any{
		policy.KeyDisabledCapabilities: []any{"devices.delete"},
	})
	if !errors.Is(err, policy.ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
}

// TestPolicyIsScopedPerOrganisation proves one organisation's policy does not
// apply to another.
func TestPolicyIsScopedPerOrganisation(t *testing.T) {
	svc, s := newPolicyService(t)
	ctx := context.Background()

	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO organizations (id, name, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"org-2", "Second", "op-1", 1, 1); err != nil {
		t.Fatalf("seed org-2: %v", err)
	}

	if _, err := svc.Update(ctx, "org-1", "op-1", map[string]any{policy.KeyMFARequired: true}); err != nil {
		t.Fatalf("update org-1: %v", err)
	}

	other, err := svc.Effective(ctx, "org-2")
	if err != nil {
		t.Fatalf("effective org-2: %v", err)
	}
	if other[policy.KeyMFARequired].Value != false {
		t.Errorf("org-2 mfa_required = %v, want the default false", other[policy.KeyMFARequired].Value)
	}
	otherExplicit, err := svc.Explicit(ctx, "org-2")
	if err != nil {
		t.Fatalf("explicit org-2: %v", err)
	}
	if len(otherExplicit) != 0 {
		t.Errorf("org-2 must not inherit org-1's policy, got %v", otherExplicit)
	}
}

// equalValue compares a decoded value with a schema default. JSON decoding turns
// an int default into float64 only after a round trip, so compare numerically.
func equalValue(a, b any) bool {
	switch av := a.(type) {
	case []string:
		bv, ok := b.([]string)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if av[i] != bv[i] {
				return false
			}
		}
		return true
	case []any:
		return len(av) == 0
	case map[string]any:
		// The schema now holds a map default (capability_schedules). Compare by
		// emptiness like the list case: a bare `==` panics on a map.
		bv, ok := b.(map[string]any)

		return ok && len(av) == 0 && len(bv) == 0
	default:
		return a == b
	}
}
