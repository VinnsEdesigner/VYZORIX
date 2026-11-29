package auth_test

import (
	"context"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// These tests pin how an organisation reaches the client. The bug they cover:
// SetOrganizationRepository had no caller, so the listing degraded to id + role
// and every organisation arrived with an empty name. The console then had nothing
// to title an org-scoped surface with, which reads as "the organisation data was
// never fetched".

// fakeOrgRepo answers FindByID from a fixed set.
type fakeOrgRepo struct {
	organization.OrganizationRepository

	orgs map[string]*organization.Organization
}

func (f *fakeOrgRepo) FindByID(_ context.Context, id string) (*organization.Organization, error) {
	org, ok := f.orgs[id]
	if !ok {
		return nil, organization.ErrNotFound
	}

	return org, nil
}

// fakeMemberRepo answers ListByUser, which is how memberships are loaded.
type fakeMemberRepo struct {
	organization.MemberRepository

	members []*organization.OrganizationMember
}

func (f *fakeMemberRepo) ListByUser(_ context.Context, _ string) ([]*organization.OrganizationMember, error) {
	return f.members, nil
}

func activeMember(orgID string) *organization.OrganizationMember {
	return &organization.OrganizationMember{
		OrganizationID: orgID,
		Role:           organization.RoleSuperAdmin,
		Lifecycle:      organization.MemberLifecycleActive,
	}
}

func liveOrg(id, name string) *organization.Organization {
	return &organization.Organization{
		ID:        id,
		Name:      name,
		Lifecycle: organization.OrganizationLifecycleActive,
	}
}

// buildService wires the two repositories the listing depends on.
func buildService(orgs map[string]*organization.Organization, members []*organization.OrganizationMember) *auth.AuthService {
	svc := auth.NewAuthService(nil, nil, nil, nil, nil, 0)
	svc.SetMemberRepository(&fakeMemberRepo{members: members})
	svc.SetOrganizationRepository(&fakeOrgRepo{orgs: orgs})

	return svc
}

// TestOrganizationsCarryTheirName is the regression guard: an organisation in the
// listing must carry the name the client renders, not an empty string.
func TestOrganizationsCarryTheirName(t *testing.T) {
	svc := buildService(
		map[string]*organization.Organization{"org-1": liveOrg("org-1", "Acme Ltd")},
		[]*organization.OrganizationMember{activeMember("org-1")},
	)

	orgs, err := svc.GetUserOrganizations(context.Background(), &userdomain.User{ID: "u1"})
	if err != nil {
		t.Fatalf("GetUserOrganizations: %v", err)
	}

	if len(orgs) != 1 {
		t.Fatalf("expected 1 organisation, got %d", len(orgs))
	}

	if orgs[0].Name != "Acme Ltd" {
		t.Errorf("organisation name = %q, want %q — an unnamed organisation is unfetchable data for the console", orgs[0].Name, "Acme Ltd")
	}

	if orgs[0].Role != string(organization.RoleSuperAdmin) {
		t.Errorf("role = %q, want super_admin", orgs[0].Role)
	}

	if !orgs[0].IsActive {
		t.Error("an active organisation must report is_active, or it looks paused to the client")
	}

	if orgs[0].Lifecycle != string(organization.OrganizationLifecycleActive) {
		t.Errorf("lifecycle = %q, want active", orgs[0].Lifecycle)
	}
}

// TestPausedOrganizationsAreNotOffered: a paused organisation must not be handed
// to the client as a selectable context, because the server refuses its routes.
func TestPausedOrganizationsAreNotOffered(t *testing.T) {
	paused := liveOrg("org-2", "Paused Co")
	paused.Lifecycle = organization.OrganizationLifecycleInactive

	svc := buildService(
		map[string]*organization.Organization{
			"org-1": liveOrg("org-1", "Acme Ltd"),
			"org-2": paused,
		},
		[]*organization.OrganizationMember{activeMember("org-1"), activeMember("org-2")},
	)

	orgs, err := svc.GetUserOrganizations(context.Background(), &userdomain.User{ID: "u1"})
	if err != nil {
		t.Fatalf("GetUserOrganizations: %v", err)
	}

	if len(orgs) != 1 || orgs[0].ID != "org-1" {
		t.Fatalf("expected only the active organisation, got %+v", orgs)
	}
}

// TestMissingOrganizationRowDoesNotPanic: a membership pointing at a deleted
// organisation must be skipped, not crash the listing or emit a blank entry.
func TestMissingOrganizationRowDoesNotPanic(t *testing.T) {
	svc := buildService(
		map[string]*organization.Organization{},
		[]*organization.OrganizationMember{activeMember("gone")},
	)

	orgs, err := svc.GetUserOrganizations(context.Background(), &userdomain.User{ID: "u1"})
	if err != nil {
		t.Fatalf("GetUserOrganizations: %v", err)
	}

	if len(orgs) != 0 {
		t.Fatalf("expected no organisations for a dangling membership, got %+v", orgs)
	}
}
