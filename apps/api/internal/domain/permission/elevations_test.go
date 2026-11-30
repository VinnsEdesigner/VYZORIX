package permission

import (
	"testing"
	"time"
)

// TestUnionScopesSkipsExpiredElevation is the evaluator-side guard: even a slice that still
// contains a lapsed loan must not grant it, so a stale cache or a hand-built set cannot
// outlive the deadline.
func TestUnionScopesSkipsExpiredElevation(t *testing.T) {
	expired := []*ResourcePermission{{
		Actions:   []Action{ActionShell},
		Scope:     "devices:*",
		ExpiresAt: time.Now().Add(-time.Minute).UnixMilli(),
	}}

	eval := NewEvaluatorWithScopes(UnionScopes("viewer", expired))
	if eval.Grants(ActionShell, "devices:*") {
		t.Fatal("expired elevation still grants authority")
	}

	live := []*ResourcePermission{{
		Actions:   []Action{ActionShell},
		Scope:     "devices:*",
		ExpiresAt: time.Now().Add(time.Minute).UnixMilli(),
	}}
	if !NewEvaluatorWithScopes(UnionScopes("viewer", live)).Grants(ActionShell, "devices:*") {
		t.Fatal("live elevation did not grant authority")
	}
}
