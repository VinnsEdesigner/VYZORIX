package permission

import "testing"

// A new role value is only usable if IsValid accepts it. ParseInstanceRole fails closed, so a
// value it rejects silently becomes "none" — which is how instance_viewer was stored, read
// back as no authority at all, and an entire JIT elevation appeared to do nothing.
func TestAllInstanceRolesRoundTrip(t *testing.T) {
	for _, role := range []InstanceRole{InstanceNone, InstanceAdmin, InstanceViewer} {
		if !role.IsValid() {
			t.Fatalf("%q must be a valid instance role", role)
		}
		if got := ParseInstanceRole(string(role)); got != role {
			t.Fatalf("ParseInstanceRole(%q) = %q, want it to round-trip", role, got)
		}
	}
}
