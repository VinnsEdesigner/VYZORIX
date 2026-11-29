package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// These tests pin who may read an organisation's roster. Every member may see who
// else is in their organisation — that is context, not administration — while the
// mutations stay admin and above.

func memberWithRole(orgID string, role organization.OrganizationRole) *user.User {
	return &user.User{
		ID: "u1",
		Memberships: []*organization.OrganizationMember{{
			OrganizationID: orgID,
			Role:           role,
			Lifecycle:      organization.MemberLifecycleActive,
		}},
	}
}

func orgRoleGate(t *testing.T, actor *user.User, min organization.OrganizationRole) int {
	t.Helper()
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	engine := gin.New()

	engine.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, actor)
		c.Set(middleware.ContextKeyOrganizationID, "org-1")
	})

	engine.Use(middleware.RequireOrgRole(min))
	engine.GET("/probe", func(c *gin.Context) { c.Status(http.StatusOK) })

	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/probe", nil))

	return recorder.Code
}

// TestEveryOrgRoleCanReadTheRoster: a person in an organisation can always see who
// else is in it. A 403 here is the bug the user reported ("there's no way you are in
// an organisation but you can't see any user").
func TestEveryOrgRoleCanReadTheRoster(t *testing.T) {
	for _, role := range []organization.OrganizationRole{
		organization.RoleViewer,
		organization.RoleOperator,
		organization.RoleAdmin,
		organization.RoleSuperAdmin,
	} {
		t.Run(string(role), func(t *testing.T) {
			if got := orgRoleGate(t, memberWithRole("org-1", role), organization.RoleViewer); got != http.StatusOK {
				t.Errorf("%s must be able to read the member roster, got %d", role, got)
			}
		})
	}
}

// TestMutationsStillRequireAdmin: reading is open to members, changing is not.
func TestMutationsStillRequireAdmin(t *testing.T) {
	for _, role := range []organization.OrganizationRole{organization.RoleViewer, organization.RoleOperator} {
		t.Run(string(role), func(t *testing.T) {
			if got := orgRoleGate(t, memberWithRole("org-1", role), organization.RoleAdmin); got != http.StatusForbidden {
				t.Errorf("%s must not pass an admin gate, got %d", role, got)
			}
		})
	}

	for _, role := range []organization.OrganizationRole{organization.RoleAdmin, organization.RoleSuperAdmin} {
		t.Run(string(role), func(t *testing.T) {
			if got := orgRoleGate(t, memberWithRole("org-1", role), organization.RoleAdmin); got != http.StatusOK {
				t.Errorf("%s must pass an admin gate, got %d", role, got)
			}
		})
	}
}

// TestRoleGateReadsTheOrgFromContextKey is the regression guard for the bug found
// while building this: the gate read c.GetString("organizationId") while the org
// context lives under "organization_id", so it denied everybody — including a
// super_admin. It now uses GetOrganizationID, so the key cannot drift again.
func TestRoleGateReadsTheOrgFromContextKey(t *testing.T) {
	actor := memberWithRole("org-1", organization.RoleSuperAdmin)

	if got := orgRoleGate(t, actor, organization.RoleViewer); got != http.StatusOK {
		t.Fatalf("a super_admin must pass the viewer gate, got %d — the org context key is wrong", got)
	}
}

// TestRoleGateRefusesANonMember: membership is still required; seeing the roster
// requires being in the organisation.
func TestRoleGateRefusesANonMember(t *testing.T) {
	outsider := &user.User{ID: "u2"}

	if got := orgRoleGate(t, outsider, organization.RoleViewer); got != http.StatusForbidden {
		t.Errorf("a non-member must be refused, got %d", got)
	}
}
