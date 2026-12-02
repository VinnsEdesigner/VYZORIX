package serviceaccount

import (
	"net/http/httptest"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/gin-gonic/gin"
)

func testContext(t *testing.T, role string, instanceRole permission.InstanceRole) *gin.Context {
	t.Helper()

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set(middleware.ContextKeyPermissionEvaluator, permission.NewEvaluator(role, nil))
	if instanceRole != "" {
		c.Set(middleware.ContextKeyUser, &user.User{ID: "u1", InstanceRole: instanceRole})
	}

	return c
}

func TestAssertGrantableRefusesARoleTheCallerDoesNotHold(t *testing.T) {
	c := testContext(t, "operator", "")

	if err := assertGrantable(c, "admin", nil); err == nil {
		t.Fatal("an operator must not grant the admin basic role")
	}
	if err := assertGrantable(c, "", []permission.FixedRoleGrant{
		{Role: "members:writer", Scope: permission.ScopeOrgFixed},
	}); err == nil {
		t.Fatal("an operator must not grant members:writer")
	}
	if err := assertGrantable(c, "", []permission.FixedRoleGrant{
		{Role: "devices:writer", Scope: permission.ScopeOrgFixed},
	}); err != nil {
		t.Fatalf("an operator may grant a role it holds: %v", err)
	}
}

func TestAssertGrantableLimitsBreadthToTheCallersScopes(t *testing.T) {
	c := testContext(t, "admin", "")

	if err := assertGrantable(c, "", []permission.FixedRoleGrant{
		{Role: "devices:reader", Scope: permission.ScopeAllFixed},
	}); err == nil {
		t.Fatal("an organisation member must not grant the cross-organisation breadth")
	}
}

func TestGrantableFixedRoleScopesFollowsInstanceAuthority(t *testing.T) {
	member := grantableFixedRoleScopes(testContext(t, "admin", ""))
	if len(member) != 1 || member[0] != string(permission.ScopeOrgFixed) {
		t.Fatalf("member scopes = %v, want [organization]", member)
	}

	admin := grantableFixedRoleScopes(testContext(t, "admin", permission.InstanceAdmin))
	if len(admin) != 2 {
		t.Fatalf("instance admin scopes = %v, want organization and all", admin)
	}
}
