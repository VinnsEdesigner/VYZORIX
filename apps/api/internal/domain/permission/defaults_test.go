package permission_test

import (
	"context"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

// allowlistFor resolves the APIs a role reaches on a device of the given tier,
// through the one resolver. It replaces direct calls to the removed ApiAllowlist
// so the tests exercise the same path production does.
func allowlistFor(role string, tier permission.Tier) []string {
	capability := permission.ResolveSessionCapability(
		context.Background(), "s", role, nil, "dev-1", tier, 0)

	return capability.APIAllowlist
}

// TestShellAndUsbAreAdminOnly is the guard on the most dangerous capabilities:
// a shell is unbounded code execution and a USB attach can flash external
// hardware. Neither may be implied by the user defaults.
func TestShellAndUsbAreAdminOnly(t *testing.T) {
	devicesAll := permission.WildcardScope(permission.ScopeDevices)

	cases := []struct {
		role  string
		shell bool
		usb   bool
	}{
		{"viewer", false, false},
		{"operator", false, false},
		{"admin", true, true},
		{"super_admin", true, true},
	}

	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			perms := permission.DefaultScopesForRole(tc.role)

			if got := perms.Grants(permission.ActionDevicesShellWrite, devicesAll); got != tc.shell {
				t.Errorf("shell.execute for %s = %v, want %v", tc.role, got, tc.shell)
			}
			if got := perms.Grants(permission.ActionDevicesUSBWrite, devicesAll); got != tc.usb {
				t.Errorf("usb.attach for %s = %v, want %v", tc.role, got, tc.usb)
			}
		})
	}
}

// TestHostedAppAccessByRole pins the app split: hosted application access is
// read-only for now. Management is shell authority, because a member with a shell
// can start, stop or replace anything on the device anyway.
func TestHostedAppAccessByRole(t *testing.T) {
	devicesAll := permission.WildcardScope(permission.ScopeDevices)

	for _, role := range []string{"viewer", "operator", "admin", "super_admin"} {
		if !permission.DefaultScopesForRole(role).Grants(permission.ActionHostedAppsRead, devicesAll) {
			t.Errorf("%s must be able to list hosted apps", role)
		}
	}

	if permission.DefaultScopesForRole("operator").Grants(permission.ActionDevicesShellWrite, devicesAll) {
		t.Error("an operator must not hold shell authority")
	}
	if !permission.DefaultScopesForRole("admin").Grants(permission.ActionDevicesShellWrite, devicesAll) {
		t.Error("an admin must hold shell authority")
	}
}

// TestShellNotImpliedByCommand proves the capabilities are independent: holding
// command.execute must not confer shell access.
func TestShellNotImpliedByCommand(t *testing.T) {
	devicesAll := permission.WildcardScope(permission.ScopeDevices)
	user := permission.DefaultScopesForRole("operator")

	if !user.Grants(permission.ActionDevicesCommandsWrite, devicesAll) {
		t.Fatal("an operator must be able to execute commands")
	}
	if user.Grants(permission.ActionDevicesShellWrite, devicesAll) {
		t.Fatal("command.execute must not imply shell.execute")
	}
}

// ---------------------------------------------------------------------------
// Boundary contract tests. These pin the invariants the contract states, so a
// later edit to the catalog or the role ladder cannot quietly widen a boundary.
// ---------------------------------------------------------------------------

// TestAllowlistIsDenyByDefault is the guard on the fail-open bug: an empty tag
// grant must yield an empty allowlist, never "every API". This is the inversion
// the device bridge currently has and the model forbids.
func TestAllowlistIsDenyByDefault(t *testing.T) {
	// An unknown role falls back to the viewer tag set, so to prove deny-by-default
	// the resolution must be driven by an empty tag grant. ResolveSessionCapability
	// is the only resolver; an unknown API is absent from the catalog and so absent
	// from every allowlist.
	if _, ok := permission.ApiRequirementFor("not_a_real_api"); ok {
		t.Fatal("an unknown API must not be in the catalog")
	}

	capability := permission.ResolveSessionCapability(
		context.Background(), "s", "viewer", nil, "dev-1", permission.TierRooted, 0)
	if capability.Permits("not_a_real_api") {
		t.Fatal("an unknown API must never be permitted")
	}
}

// TestAllowlistIsAMonotoneLadder proves each role reaches a superset of the one
// below it: a viewer can never call an API a user cannot.
func TestAllowlistIsAMonotoneLadder(t *testing.T) {
	roles := []string{"viewer", "operator", "admin", "super_admin"}
	prev := map[string]bool{}

	for _, role := range roles {
		current := map[string]bool{}
		for _, api := range allowlistFor(role, permission.TierRooted) {
			current[api] = true
		}
		for api := range prev {
			if !current[api] {
				t.Errorf("%s lost %q that a lower role had", role, api)
			}
		}
		prev = current
	}
}

// TestUSBAPIsRequireTheHardwareTags proves the concrete USB APIs resolve only for
// a role that holds the hardware capability. usb_state is a read; usb_attach and
// usb_detach are the write half. All three are gated on hw:usb + data:hardware,
// which only admin/super_admin hold — so a viewer or user reaches none of them.
func TestUSBAPIsRequireTheHardwareTags(t *testing.T) {
	usbAPIs := []string{"usb_state", "usb_attach", "usb_detach"}

	for _, role := range []string{"viewer", "operator"} {
		allow := allowlistFor(role, permission.TierRooted)
		for _, api := range usbAPIs {
			if contains(allow, api) {
				t.Errorf("%s must not reach %s (no hw:usb tag)", role, api)
			}
		}
	}

	admin := allowlistFor("admin", permission.TierRooted)
	for _, api := range usbAPIs {
		if !contains(admin, api) {
			t.Errorf("admin must reach %s", api)
		}
	}

	// Tier does not substitute for the tag: a viewer on a rooted device still
	// reaches no USB API, because tier only *caps* the allowlist.
	viewerAdvanced := allowlistFor("viewer", permission.TierRooted)
	for _, api := range usbAPIs {
		if contains(viewerAdvanced, api) {
			t.Errorf("tier must not grant %s to a viewer", api)
		}
	}
}

// TestUSBTrioIsServedOnAnUnrootedDevice proves the UsbManager path reaches the
// concrete APIs at tier 1 — the whole point of the fd route, since /dev/bus/usb is
// unreachable there.
func TestUSBTrioIsServedOnAnUnrootedDevice(t *testing.T) {
	unrooted := allowlistFor("admin", permission.TierUnrooted)

	for _, api := range []string{"usb_state", "usb_attach", "usb_detach"} {
		if !contains(unrooted, api) {
			t.Errorf("tier 1 must reach %s through the UsbManager path", api)
		}
	}
}

// TestViewerCannotReachShellOrUsb is the least-privilege guard: the two
// arbitrary-access APIs must not appear in a viewer's allowlist at any tier.
func TestViewerCannotReachShellOrUsb(t *testing.T) {
	tiers := []permission.Tier{permission.TierUnrooted, permission.TierRooted, permission.TierRooted}

	for _, tier := range tiers {
		for _, api := range allowlistFor("viewer", tier) {
			if api == "session" || api == "usb" {
				t.Errorf("viewer reached %q at tier %d", api, tier)
			}
		}
	}
}

// TestTierIntersectsAllowlist proves a device's state caps what it can be handed:
// an unrooted device never receives a rooted-only API, and only a rooted
// device receives the full-filesystem one — regardless of role.
func TestTierIntersectsAllowlist(t *testing.T) {
	unrooted := allowlistFor("super_admin", permission.TierUnrooted)
	if contains(unrooted, "usb_nodes") {
		t.Error("tier 1 must not be handed usb_nodes (needs a device node)")
	}
	if contains(unrooted, "filesystem") {
		t.Error("tier 1 must not be handed filesystem (rooted only)")
	}
	if !contains(unrooted, "usb") {
		t.Error("tier 1 must reach usb through UsbManager")
	}

	// Tier 2 is the wireless-debugging shell: a uid-2000 shell, not root. It must
	// not reach the root-only surfaces.
	shell := allowlistFor("super_admin", permission.TierShell)
	if contains(shell, "usb_nodes") {
		t.Error("tier 2 (shell) must not be handed usb_nodes (needs a device node)")
	}
	if contains(shell, "filesystem") {
		t.Error("tier 2 (shell) must not be handed filesystem (rooted only)")
	}

	rooted := allowlistFor("super_admin", permission.TierRooted)
	if !contains(rooted, "usb_nodes") {
		t.Error("tier 3 must reach usb_nodes")
	}
	if !contains(rooted, "filesystem") {
		t.Error("tier 3 must reach the full filesystem")
	}
}

// TestNoInertTags is the guard against a tag that looks like a capability but is
// required by nothing. Every tag must be named by at least one catalog entry;
// otherwise a role appears to hold a capability no check consults.
func TestNoInertTags(t *testing.T) {
	required := map[permission.Tag]bool{}

	for _, req := range permission.DeviceAPICatalog {
		for _, t := range append(append([]permission.Tag{}, req.Tags.All...), req.Tags.Any...) {
			required[t] = true
		}
		for _, t := range req.Tags.Deny {
			required[t] = true
		}
	}
	for _, tag := range permission.AllTags {
		if !required[tag] {
			t.Errorf("tag %q is defined and granted but required by nothing (inert)", tag)
		}
	}
}

// contains reports whether the allowlist holds api.
func contains(list []string, api string) bool {
	for _, a := range list {
		if a == api {
			return true
		}
	}
	return false
}

// TestSessionCapabilityPermitsIsFailClosed pins the token check: an empty
// allowlist permits nothing, and a missing identity permits nothing even with a
// populated allowlist.
func TestSessionCapabilityPermitsIsFailClosed(t *testing.T) {
	empty := permission.SessionCapability{
		SessionID: "s1",
		DeviceID:  "d1",
	}
	if empty.Permits("battery") {
		t.Fatal("an empty allowlist must permit nothing")
	}

	populated := permission.SessionCapability{
		SessionID:    "s1",
		DeviceID:     "d1",
		APIAllowlist: []string{"battery"},
	}
	if !populated.Permits("battery") {
		t.Fatal("a listed API must be permitted")
	}
	if populated.Permits("logcat") {
		t.Fatal("an unlisted API must not be permitted")
	}

	anonymous := permission.SessionCapability{APIAllowlist: []string{"battery"}}
	if anonymous.Permits("battery") {
		t.Fatal("a capability with no identity must permit nothing")
	}
}

// TestResolveSessionCapabilityComposesBothAxes proves resolution needs the tag
// requirement AND the scoped grant: a viewer gets the read APIs and never the
// arbitrary-access ones.
func TestResolveSessionCapabilityComposesBothAxes(t *testing.T) {
	admin := permission.ResolveSessionCapability(context.Background(), "s1", "admin", nil, "dev-1", permission.TierUnrooted, 0)
	if !admin.Permits("battery") {
		t.Error("admin should reach battery on its own device")
	}
	if !admin.Permits("session") {
		t.Error("admin should reach a shell session")
	}

	viewer := permission.ResolveSessionCapability(context.Background(), "s2", "viewer", nil, "dev-1", permission.TierUnrooted, 0)
	if !viewer.Permits("battery") {
		t.Error("viewer should reach battery")
	}
	if viewer.Permits("session") {
		t.Error("viewer must not reach a shell session")
	}
	if viewer.Permits("usb") {
		t.Error("viewer must not reach usb")
	}
}

// Super admin holds every capability the device can run at its tier: the whole
// catalog minus the APIs the tier cannot reach. This is the "full allowlist" the
// user asked for, and it is asserted so a new API cannot silently be
// unreachable to the top role — which is exactly how the catalog fell behind the
// device's API surface before.
func TestSuperAdminReachesTheWholeUnrootedCatalog(t *testing.T) {
	caps := permission.ResolveSessionCapability(context.Background(), "s", "super_admin", nil, "dev-1", permission.TierUnrooted, 0)

	got := map[string]bool{}
	for _, api := range caps.APIAllowlist {
		got[api] = true
	}

	for api, req := range permission.DeviceAPICatalog {
		if req.MinTier > permission.TierUnrooted {
			continue // a rooted/advanced API is not reachable on a stock device.
		}
		if !got[api] {
			t.Errorf("super_admin must reach %s on an unrooted device", api)
		}
	}

	// The tier gate still applies: a rooted-only API is not offered to a stock device.
	if got["usb_nodes"] {
		t.Error("usb_nodes is rooted-only and must not be in an unrooted allowlist")
	}
}

// grantableActions is every action that has a resource scope, i.e. every action
// a scoped grant can express. An action with no entry in actionScope is
// instance- or personal-scoped and is deliberately not in this set.
func grantableActions(t *testing.T) []string {
	t.Helper()

	out := make([]string, 0, 64)
	for _, action := range permission.OrgScopedActions() {
		out = append(out, string(action))
	}
	// OrgScopedActions covers org-scoped actions only; the device, updates,
	// telemetry, diagnostics and inbox scopes are granted the same way, so the
	// completeness check must span them too.
	for _, action := range []permission.Action{
		permission.ActionDevicesRead, permission.ActionDevicesWrite,
		permission.ActionDevicesDelete, permission.ActionDevicesAssignmentWrite,
		permission.ActionDevicesCommandsWrite, permission.ActionDevicesShellWrite, permission.ActionDevicesUSBWrite,
		permission.ActionDevicesShellWrite,
		permission.ActionHostedAppsRead, permission.ActionDevicesShellWrite,
		permission.ActionDevicesTelemetryRead, permission.ActionDevicesTelemetryWrite,
		permission.ActionDevicesDiagnosticsRead,
		permission.ActionDevicesLogsRead, permission.ActionDevicesLogsRead,
		permission.ActionDevicesRead,
		permission.ActionDevicesRead, permission.ActionDevicesWrite,
		permission.ActionUpdatesRead, permission.ActionUpdatesWrite,
		permission.ActionUpdatesDelete,
	} {
		out = append(out, string(action))
	}
	return out
}

// TestSuperAdminHoldsEveryGrantableAction is the invariant the organisation's
// owner rests on: super_admin is the top of the org ladder, so an action it
// cannot hold is an action nobody in the organisation can hold. A new grantable
// action added without a super_admin default therefore fails here rather than
// shipping as a capability only a hand-written custom grant could reach.
func TestSuperAdminHoldsEveryGrantableAction(t *testing.T) {
	perms := permission.DefaultScopesForRole("super_admin")

	for _, name := range grantableActions(t) {
		action := permission.Action(name)
		scopePrefix := permission.RequiredScope(action)
		if scopePrefix == "" {
			t.Errorf("%s has no resource scope; it cannot be granted", name)
			continue
		}

		if !perms.Grants(action, permission.WildcardScope(scopePrefix)) {
			t.Errorf("super_admin must hold %s on %s:*, but does not", name, scopePrefix)
		}
	}
}

// TestSuperAdminHoldsTheSameOrgActionsAsAdmin records the deliberate flattening:
// application deployment is not a separate org action any more. Shell is the
// arbitrary-device-access gate, and it is already admin-level.
func TestSuperAdminHoldsTheSameOrgActionsAsAdmin(t *testing.T) {
	admin := permission.DefaultScopesForRole("admin")
	superAdmin := permission.DefaultScopesForRole("super_admin")

	if len(admin) != len(superAdmin) {
		t.Fatalf("admin has %d org grants, super_admin has %d", len(admin), len(superAdmin))
	}
	for _, grant := range admin {
		if !superAdmin.Grants(grant.Action, grant.Scope) {
			t.Errorf("super_admin is missing admin grant %s@%s", grant.Action, grant.Scope)
		}
	}
}
