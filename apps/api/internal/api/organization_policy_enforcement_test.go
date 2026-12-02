package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	organizationapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	"github.com/gin-gonic/gin"
)

// policyTestServer builds a Server with a real policy service backed by a real
// database, so the kill-switch is exercised through the same reader the guard
// uses in production rather than a stub.
func policyTestServer(t *testing.T) (*Server, *storage.SQLite) {
	t.Helper()

	cfg := storage.DefaultConfig(filepath.Join(t.TempDir(), "policy-guard-test.db"))
	s, err := storage.Open(cfg)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if _, err := s.DB().ExecContext(context.Background(),
		`INSERT INTO users (id, email, password_hash, name, email_verified, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"op-1", "op@test.local", "hash", "Operator", 1, 1, 1); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := s.DB().ExecContext(context.Background(),
		`INSERT INTO organizations (id, name, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"org-1", "Org", "op-1", 1, 1); err != nil {
		t.Fatalf("seed org: %v", err)
	}

	svc := organizationapp.NewPolicyService(storage.NewPolicyRepository(s.DB()))

	return &Server{policyService: svc}, s
}

// policyTestContext builds a gin context for a bare request, so the enforcement
// helpers can be called without a running router.
func policyTestContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	return c
}

// TestCapabilityDisabledReadsThePolicy proves the guard's reader sees a
// switched-off capability and nothing else.
func TestCapabilityDisabledReadsThePolicy(t *testing.T) {
	srv, db := policyTestServer(t)
	ctx := context.Background()

	if _, err := srv.policyService.Update(ctx, "org-1", "op-1", map[string]any{
		policy.KeyDisabledCapabilities: []any{string(permission.ActionDevicesShellWrite)},
	}); err != nil {
		t.Fatalf("set policy: %v", err)
	}

	_ = db

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	disabled, err := srv.capabilityDisabled(c, "org-1", permission.ActionDevicesShellWrite)
	if err != nil {
		t.Fatalf("capabilityDisabled: %v", err)
	}
	if !disabled {
		t.Error("devices.shell.write should be reported disabled")
	}

	// A capability the organisation did not switch off stays available.
	other, err := srv.capabilityDisabled(c, "org-1", permission.ActionDevicesRead)
	if err != nil {
		t.Fatalf("capabilityDisabled: %v", err)
	}
	if other {
		t.Error("devices.read must not be disabled by a devices.shell.write switch")
	}
}

// TestCapabilityDisabledWithNoPolicy is the default case: an organisation that
// has set nothing disables nothing.
func TestCapabilityDisabledWithNoPolicy(t *testing.T) {
	srv, _ := policyTestServer(t)

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	disabled, err := srv.capabilityDisabled(c, "org-1", permission.ActionDevicesShellWrite)
	if err != nil {
		t.Fatalf("capabilityDisabled: %v", err)
	}
	if disabled {
		t.Error("nothing is switched off when the organisation has set no policy")
	}
}

// TestFilterDisabledCapabilitiesRemovesOnlySwitchedOff proves the capability
// report drops the switched-off action and keeps every other one, so the console
// never offers a button the guard would refuse.
func TestFilterDisabledCapabilitiesRemovesOnlySwitchedOff(t *testing.T) {
	srv, _ := policyTestServer(t)
	ctx := context.Background()

	if _, err := srv.policyService.Update(ctx, "org-1", "op-1", map[string]any{
		policy.KeyDisabledCapabilities: []any{string(permission.ActionDevicesShellWrite)},
	}); err != nil {
		t.Fatalf("set policy: %v", err)
	}

	perms := permission.ScopedPermissions{
		{Action: permission.ActionDevicesShellWrite, Scope: "devices:*"},
		{Action: permission.ActionDevicesCommandsWrite, Scope: "devices:*"},
		{Action: permission.ActionDevicesRead, Scope: "devices:*"},
	}

	got := srv.filterDisabledCapabilities(policyTestContext(), "org-1", perms)

	for _, p := range got {
		if p.Action == permission.ActionDevicesShellWrite {
			t.Error("shell.execute should have been filtered out of the capability report")
		}
	}
	if len(got) != len(perms)-1 {
		t.Errorf("filtered set has %d entries, want %d", len(got), len(perms)-1)
	}
}

// TestKillSwitchNeverGrants is the load-bearing property: a switched-off set
// must not admit any action to a role that does not already hold it. It compares
// the filtered set against the unfiltered one, so a future change that reorders
// the guard cannot turn the deny layer into a grant.
func TestKillSwitchNeverGrants(t *testing.T) {
	srv, _ := policyTestServer(t)
	ctx := context.Background()

	if _, err := srv.policyService.Update(ctx, "org-1", "op-1", map[string]any{
		policy.KeyDisabledCapabilities: []any{"devices.shell.write", "devices.commands.write"},
	}); err != nil {
		t.Fatalf("set policy: %v", err)
	}

	// A viewer holds no dangerous capability to begin with.
	viewer := permission.DefaultScopesForRole("viewer")
	before := len(viewer)
	after := srv.filterDisabledCapabilities(policyTestContext(), "org-1", viewer)

	if len(after) > before {
		t.Fatalf("filtering grew the set from %d to %d entries", before, len(after))
	}
	for _, p := range after {
		if !viewer.Grants(p.Action, p.Scope) {
			t.Errorf("filtering produced a grant the viewer did not hold: %s on %s", p.Action, p.Scope)
		}
	}
}

// TestCapabilityDisabledIsPerRequestCached proves the guard does not read the
// policy twice in one request: the first read populates the gin context and the
// second reuses it.
func TestCapabilityDisabledIsPerRequestCached(t *testing.T) {
	srv, db := policyTestServer(t)
	ctx := context.Background()

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	// Prime the cache with a policy that disables nothing.
	if _, err := srv.capabilityDisabled(c, "org-1", permission.ActionDevicesShellWrite); err != nil {
		t.Fatalf("first read: %v", err)
	}

	// Change the policy behind the request's back; a cached request must still see
	// the value it already resolved, which is what "per request" means.
	if _, err := db.DB().ExecContext(ctx,
		`INSERT INTO organization_policy (organization_id, key, value, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"org-1", policy.KeyDisabledCapabilities, `["devices.shell.write"]`, "op-1", 1); err != nil {
		t.Fatalf("insert policy: %v", err)
	}

	disabled, err := srv.capabilityDisabled(c, "org-1", permission.ActionDevicesShellWrite)
	if err != nil {
		t.Fatalf("second read: %v", err)
	}
	if disabled {
		t.Error("a value written mid-request must not change the request's own view")
	}

	// A fresh request must see the new value: the cache is per request, not per
	// process.
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	disabled2, err := srv.capabilityDisabled(c2, "org-1", permission.ActionDevicesShellWrite)
	if err != nil {
		t.Fatalf("third read: %v", err)
	}
	if !disabled2 {
		t.Error("a new request must observe the changed policy")
	}
}
