package organization

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

type fakeMembers struct {
	byUser map[string]*organization.OrganizationMember
}

func (f *fakeMembers) GetMembership(_ context.Context, userID, orgID string) (*organization.OrganizationMember, error) {
	m, ok := f.byUser[userID]
	if !ok || m.OrganizationID != orgID {
		return nil, ErrNotOrgMember
	}

	return m, nil
}

type fakeGrants struct {
	byUser map[string][]*permission.ResourcePermission
}

func (f *fakeGrants) Save(context.Context, *permission.ResourcePermission) error { return nil }

func (f *fakeGrants) ListEffective(_ context.Context, userID, _ string) ([]*permission.ResourcePermission, error) {
	return f.byUser[userID], nil
}

func (f *fakeGrants) ListByOrg(context.Context, string) ([]*permission.ResourcePermission, error) {
	return nil, nil
}

func (f *fakeGrants) Revoke(context.Context, string) (bool, error) { return false, nil }

func (f *fakeGrants) RevokeForSubject(context.Context, permission.SubjectType, string) error {
	return nil
}

type fakeElevations struct {
	byID    map[string]*permission.Elevation
	revoked map[string]bool
}

func newFakeElevations() *fakeElevations {
	return &fakeElevations{byID: map[string]*permission.Elevation{}, revoked: map[string]bool{}}
}

func (f *fakeElevations) CreateElevation(_ context.Context, e *permission.Elevation) error {
	f.byID[e.ID] = e

	return nil
}

func (f *fakeElevations) GetElevation(_ context.Context, id string) (*permission.Elevation, error) {
	e, ok := f.byID[id]
	if !ok {
		return nil, permission.ErrElevationNotFound
	}

	return e, nil
}

func (f *fakeElevations) ListElevations(_ context.Context, orgID, userID string) ([]*permission.Elevation, error) {
	out := make([]*permission.Elevation, 0, len(f.byID))
	for _, e := range f.byID {
		if e.OrgID != orgID {
			continue
		}
		if userID != "" && e.UserID != userID {
			continue
		}
		out = append(out, e)
	}

	return out, nil
}

func (f *fakeElevations) RevokeElevation(_ context.Context, id, _ string) (bool, error) {
	if _, ok := f.byID[id]; !ok {
		return false, nil
	}
	f.revoked[id] = true

	return true, nil
}

type fakeAuditor struct {
	actions []string
}

func (f *fakeAuditor) AdminAction(_ context.Context, _, action, _, _, _ string, _ map[string]string) {
	f.actions = append(f.actions, action)
}

func member(orgID, userID string, role organization.OrganizationRole) *organization.OrganizationMember {
	return &organization.OrganizationMember{
		ID:             "member-" + userID,
		OrganizationID: orgID,
		UserID:         userID,
		Role:           role,
		UserEmail:      userID + "@acme.io",
	}
}

func newElevationFixture() (*ElevationService, *fakeMembers, *fakeGrants, *fakeElevations, *fakeAuditor) {
	members := &fakeMembers{byUser: map[string]*organization.OrganizationMember{
		"u-super":  member("org-1", "u-super", organization.RoleSuperAdmin),
		"u-admin":  member("org-1", "u-admin", organization.RoleAdmin),
		"u-op":     member("org-1", "u-op", organization.RoleOperator),
		"u-viewer": member("org-1", "u-viewer", organization.RoleViewer),
	}}
	grants := &fakeGrants{byUser: map[string][]*permission.ResourcePermission{}}
	elevs := newFakeElevations()
	auditor := &fakeAuditor{}

	return NewElevationService(members, grants, elevs, auditor, nil), members, grants, elevs, auditor
}

func TestElevationGrantByHigherRole(t *testing.T) {
	svc, _, _, elevs, auditor := newElevationFixture()

	e, err := svc.Grant(context.Background(), GrantElevationInput{OrgID: "org-1", ActorID: "u-super", TargetUserID: "u-viewer", Action: "devices.shell.write", Scope: "devices:dev-1", TTLMinutes: 30, Reason: "debug", IPAddress: "203.0.113.7"})
	if err != nil {
		t.Fatalf("Grant: %v", err)
	}
	if e.UserID != "u-viewer" || e.Action != permission.ActionDevicesShellWrite || e.Scope != "devices:dev-1" {
		t.Fatalf("unexpected elevation: %+v", e)
	}
	if e.ExpiresAt <= e.GrantedAt {
		t.Fatal("elevation has no future deadline")
	}
	if _, ok := elevs.byID[e.ID]; !ok {
		t.Fatal("elevation was not persisted")
	}
	if len(auditor.actions) != 1 || auditor.actions[0] != "permission_elevated" {
		t.Fatalf("audit calls = %v, want permission_elevated", auditor.actions)
	}
}

func TestElevationGrantRefusesEqualOrHigherRole(t *testing.T) {
	svc, _, _, _, _ := newElevationFixture()

	_, err := svc.Grant(context.Background(), GrantElevationInput{OrgID: "org-1", ActorID: "u-admin", TargetUserID: "u-super", Action: "devices.shell.write", Scope: "devices:dev-1", TTLMinutes: 30, Reason: "", IPAddress: ""})
	if !errors.Is(err, ErrElevationTargetRole) {
		t.Fatalf("err = %v, want ErrElevationTargetRole", err)
	}
}

func TestElevationGrantRefusesActionActorLacks(t *testing.T) {
	svc, _, _, _, _ := newElevationFixture()

	// An operator outranks a viewer but does not hold shell.execute (admin-only).
	_, err := svc.Grant(context.Background(), GrantElevationInput{OrgID: "org-1", ActorID: "u-op", TargetUserID: "u-viewer", Action: "devices.shell.write", Scope: "devices:dev-1", TTLMinutes: 30, Reason: "", IPAddress: ""})
	if !errors.Is(err, ErrElevationNotPermitted) {
		t.Fatalf("err = %v, want ErrElevationNotPermitted", err)
	}
}

func TestElevationGrantRefusesReLendingTemporaryAuthority(t *testing.T) {
	svc, _, grants, _, _ := newElevationFixture()
	grants.byUser["u-op"] = []*permission.ResourcePermission{{
		Actions:   []permission.Action{permission.ActionDevicesShellWrite},
		Scope:     "devices:*",
		ExpiresAt: time.Now().Add(time.Minute).UnixMilli(),
	}}

	_, err := svc.Grant(context.Background(), GrantElevationInput{OrgID: "org-1", ActorID: "u-op", TargetUserID: "u-viewer", Action: "devices.shell.write", Scope: "devices:dev-1", TTLMinutes: 30, Reason: "", IPAddress: ""})
	if !errors.Is(err, ErrElevationNotPermitted) {
		t.Fatalf("err = %v, want ErrElevationNotPermitted: a loan must not be re-lent", err)
	}
}

func TestElevationGrantRefusesSelf(t *testing.T) {
	svc, _, _, _, _ := newElevationFixture()

	_, err := svc.Grant(context.Background(), GrantElevationInput{OrgID: "org-1", ActorID: "u-admin", TargetUserID: "u-admin", Action: "devices.shell.write", Scope: "devices:dev-1", TTLMinutes: 30, Reason: "", IPAddress: ""})
	if !errors.Is(err, ErrElevationSelf) {
		t.Fatalf("err = %v, want ErrElevationSelf", err)
	}
}

func TestElevationGrantValidatesActionScopeAndTTL(t *testing.T) {
	svc, _, _, _, _ := newElevationFixture()

	cases := []struct {
		name    string
		action  string
		scope   string
		ttl     int
		wantErr error
	}{
		{"unknown action", "not.an.action", "devices:*", 30, ErrElevationInvalidAction},
		{"org action on device scope", "settings.write", "devices:*", 30, ErrElevationInvalidScope},
		{"device action on org scope", "devices.shell.write", "org:*", 30, ErrElevationInvalidScope},
		{"empty resource", "devices.shell.write", "devices:", 30, ErrElevationInvalidScope},
		{"ttl too small", "devices.shell.write", "devices:*", 0, ErrElevationInvalidTTL},
		{"ttl too large", "devices.shell.write", "devices:*", 1441, ErrElevationInvalidTTL},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Grant(context.Background(), GrantElevationInput{OrgID: "org-1", ActorID: "u-super", TargetUserID: "u-viewer", Action: tc.action, Scope: tc.scope, TTLMinutes: tc.ttl, Reason: "", IPAddress: ""})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestElevationRevokeRequiresHigherRole(t *testing.T) {
	svc, _, _, elevs, _ := newElevationFixture()
	elevs.byID["elev-1"] = &permission.Elevation{
		ID: "elev-1", OrgID: "org-1", UserID: "u-super", Action: permission.ActionDevicesShellWrite,
		Scope: "devices:*", GrantedBy: "u-super", ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	}

	err := svc.Revoke(context.Background(), "org-1", "u-admin", "elev-1", "")
	if !errors.Is(err, ErrElevationTargetRole) {
		t.Fatalf("err = %v, want ErrElevationTargetRole", err)
	}
}

func TestElevationRevokeUnknownAndCrossOrg(t *testing.T) {
	svc, _, _, elevs, auditor := newElevationFixture()
	elevs.byID["elev-2"] = &permission.Elevation{
		ID: "elev-2", OrgID: "org-2", UserID: "u-viewer", Action: permission.ActionDevicesShellWrite,
		Scope: "devices:*", GrantedBy: "u-super", ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	}

	if err := svc.Revoke(context.Background(), "org-1", "u-super", "elev-2", ""); !errors.Is(err, permission.ErrElevationNotFound) {
		t.Fatalf("cross-org revoke err = %v, want ErrElevationNotFound", err)
	}
	if err := svc.Revoke(context.Background(), "org-1", "u-super", "missing", ""); !errors.Is(err, permission.ErrElevationNotFound) {
		t.Fatalf("unknown revoke err = %v, want ErrElevationNotFound", err)
	}
	if len(auditor.actions) != 0 {
		t.Fatalf("audit calls = %v, want none", auditor.actions)
	}

	// A successful revoke records the event.
	elevs.byID["elev-3"] = &permission.Elevation{
		ID: "elev-3", OrgID: "org-1", UserID: "u-viewer", Action: permission.ActionDevicesShellWrite,
		Scope: "devices:*", GrantedBy: "u-super", ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	}
	if err := svc.Revoke(context.Background(), "org-1", "u-super", "elev-3", "203.0.113.7"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if !elevs.revoked["elev-3"] || len(auditor.actions) != 1 || auditor.actions[0] != "permission_elevation_revoked" {
		t.Fatalf("revoke not recorded: revoked=%v audit=%v", elevs.revoked, auditor.actions)
	}
}
