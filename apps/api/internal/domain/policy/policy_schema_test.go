package policy

import (
	"errors"
	"testing"
)

// TestValidateAcceptsEverySchemaDefault is the invariant the whole layer rests
// on: whatever a key's default is must itself be a legal value. A default that
// does not validate would make an unset policy unusable.
func TestValidateAcceptsEverySchemaDefault(t *testing.T) {
	for key, spec := range Schema {
		if err := Validate(key, spec.Default); err != nil {
			t.Errorf("default for %q is not valid: %v", key, err)
		}
	}
}

func TestValidateRejectsUnknownKey(t *testing.T) {
	if err := Validate("not_a_policy", true); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for an unknown key, got %v", err)
	}
}

func TestValidateBool(t *testing.T) {
	if err := Validate(KeyMFARequired, true); err != nil {
		t.Fatalf("true should be valid: %v", err)
	}
	if err := Validate(KeyMFARequired, "yes"); !errors.Is(err, ErrValidation) {
		t.Fatalf("a string must not satisfy a boolean policy, got %v", err)
	}
}

// TestValidateIntBounds covers the bounded integers, including the "0 means not
// configured" case that every retention policy relies on.
func TestValidateIntBounds(t *testing.T) {
	tests := []struct {
		value any
		name  string
		key   string
		ok    bool
	}{
		{name: "invite expiry at minimum", key: KeyInvitationExpiryDays, value: 1, ok: true},
		{name: "invite expiry above maximum", key: KeyInvitationExpiryDays, value: 31, ok: false},
		{name: "invite expiry below minimum", key: KeyInvitationExpiryDays, value: 0, ok: false},
		{name: "retention zero means forever", key: KeyTelemetryRetentionDays, value: 0, ok: true},
		{name: "retention positive", key: KeyTelemetryRetentionDays, value: 90, ok: true},
		{name: "float is rejected", key: KeyTelemetryRetentionDays, value: 7.5, ok: false},
		{name: "json float integral accepted", key: KeyTelemetryRetentionDays, value: float64(30), ok: true},
		// Audit retention has a floor: a tenant must not erase its trail faster
		// than the deployment allows, so 1..6 is refused while 0 (forever) is not.
		{name: "audit retention below floor", key: KeyAuditRetentionDays, value: 3, ok: false},
		{name: "audit retention at floor", key: KeyAuditRetentionDays, value: AuditRetentionFloorDays, ok: true},
		{name: "audit retention zero means forever", key: KeyAuditRetentionDays, value: 0, ok: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.key, tc.value)
			if tc.ok && err != nil {
				t.Fatalf("expected %v to be valid: %v", tc.value, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf("expected %v to be rejected", tc.value)
			}
		})
	}
}

// TestValidateListRejectsUnswitchableCapability is the K1 guarantee: an
// organisation may only switch off the capabilities in the declared set, so it
// cannot invent a denial the guard does not understand.
func TestValidateListRejectsUnswitchableCapability(t *testing.T) {
	if err := Validate(KeyDisabledCapabilities, []any{"devices.shell.write"}); err != nil {
		t.Fatalf("a switchable capability should be valid: %v", err)
	}
	if err := Validate(KeyDisabledCapabilities, []any{"devices.delete"}); !errors.Is(err, ErrValidation) {
		t.Fatalf("a non-switchable capability must be rejected, got %v", err)
	}
	if err := Validate(KeyDisabledCapabilities, "devices.shell.write"); !errors.Is(err, ErrValidation) {
		t.Fatalf("a bare string must not satisfy a list policy, got %v", err)
	}
}

func TestValidateStringEnum(t *testing.T) {
	if err := Validate(KeyNotifySeverityFloor, "critical"); err != nil {
		t.Fatalf("critical should be valid: %v", err)
	}
	if err := Validate(KeyNotifySeverityFloor, "debug"); !errors.Is(err, ErrValidation) {
		t.Fatalf("an unknown severity must be rejected, got %v", err)
	}
}

// TestDecodeRoundTrips proves a stored value decodes back to the Go value the
// reader expects, and that a value that no longer validates is refused.
func TestDecodeRoundTrips(t *testing.T) {
	value, err := Decode(KeyAutoSuspendAfter, "3")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if value != float64(3) {
		t.Fatalf("decoded %v (%T), want 3", value, value)
	}

	if _, err := Decode(KeyDisabledCapabilities, `["devices.shell.write"]`); err != nil {
		t.Fatalf("decode list: %v", err)
	}

	if _, err := Decode(KeyAutoSuspendAfter, `"three"`); !errors.Is(err, ErrValidation) {
		t.Fatalf("a non-integer stored value must be refused, got %v", err)
	}
}
