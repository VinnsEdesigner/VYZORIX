package api

import (
	"context"
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/serviceaccount"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/gin-gonic/gin"
)

// authService returns the auth application service when the server has one.
// Guards use it for predicates that live with the service, such as the
// organisation MFA policy.
func (s *Server) authService() *appauth.AuthService {
	if s.authHandlers == nil {
		return nil
	}

	return s.authHandlers.AuthService
}

// requireScope returns gin middleware that enforces a scoped permission: the
// caller must hold `action` on `scope` in the current organization, resolved
// through the scoped permission engine (role defaults unioned with custom
// grants). This mirrors the standard scoped-RBAC pattern `authorize(EvalPermission(action, scope))`
// at the route level. The scope is normally a resource-type wildcard
// ("devices:*"); per-resource narrowing happens in the handler (e.g. the
// command path's owner-or-group check).
func (s *Server) requireScope(action permission.Action, scope string) gin.HandlerFunc {
	s.recordGuard(guardStoreOrg, action, scope)

	return func(c *gin.Context) {
		if s.checkOrgScope(c, action, scope) {
			c.Next()
		}
	}
}

// checkOrgScope evaluates an org-scoped permission and writes the denial itself. It returns
// true when the caller may proceed. A composite guard (the per-scope activity-log guard) uses
// it directly so it can dispatch on a request field without nesting middleware — nesting
// would call c.Next() twice and run the handler chain twice.
func (s *Server) checkOrgScope(c *gin.Context, action permission.Action, scope string) bool {
	// Service accounts have no user; evaluate the token's own permissions.
	if c.GetString("auth_type") == "service_account" {
		saToken := middleware.GetServiceAccountToken(c)
		if !serviceAccountGrants(saToken, middleware.GetOrganizationID(c), action) {
			responses.RespondStructured(c, http.StatusForbidden, "insufficient permissions")
			c.Abort()

			return false
		}
		// A kill-switch binds a service account too: it is a property of the
		// organisation, not of the caller. A token must not be a way around it.
		if s.denyIfCapabilityDisabled(c, middleware.GetOrganizationID(c), action) {
			return false
		}

		return true
	}

	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		c.Abort()

		return false
	}

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization context required")
		c.Abort()

		return false
	}

	m := user.GetMembership(orgID)
	if m == nil || !m.IsActive() {
		// The in-memory memberships are only populated on the session/login
		// path. API-key auth builds a minimal user (ID only), so fall
		// back to the authoritative DB membership check before denying.
		if s.memberHandler != nil {
			if loaded, err := s.memberHandler.MembershipChecker().GetMembership(c.Request.Context(), user.ID, orgID); err == nil {
				if member, ok := loaded.(*organization.OrganizationMember); ok && member.IsActive() {
					m = member
				}
			}
		}
	}
	if m == nil || !m.IsActive() {
		responses.RespondStructured(c, http.StatusForbidden, "not a member of this organization")
		c.Abort()

		return false
	}

	var grants []*permission.Grant
	if s.grantRepo != nil {
		grants, _ = s.grantRepo.ListEffective(c.Request.Context(), user.ID, orgID)
	}
	eval := permission.NewEvaluator(string(m.Role), grants)
	if !eval.Grants(action, scope) {
		responses.RespondStructured(c, http.StatusForbidden, "insufficient permissions")
		c.Abort()

		return false
	}

	// Handlers that must not offer authority the caller does not hold (the service
	// account role catalog, token grantability) read this. It is the same evaluator
	// the guard just used, so the picker and the enforcement cannot disagree.
	c.Set(middleware.ContextKeyPermissionEvaluator, eval)

	// The organisation MFA policy is a tenant boundary, not only a login
	// boundary: a session minted before the policy was turned on must not
	// keep using the organisation. Same predicate as login, so the two
	// answers cannot drift. Enrollment stays reachable under /v1/auth/mfa/*.
	if svc := s.authService(); svc != nil && svc.RequiresMFAForOrg(c.Request.Context(), user, orgID) {
		responses.RespondStructuredAbortDetails(c, http.StatusForbidden, apperrors.CodeAuthMFARequired,
			"multi-factor authentication must be enrolled for this organisation", nil)

		return false
	}

	// A kill-switch is a deny layer over the grant above, never a grant: the
	// caller has already been refused unless their role allows the action, so
	// this can only take authority away. It runs after the role check so the
	// two denials stay distinguishable.
	if s.denyIfCapabilityDisabled(c, orgID, action) {
		return false
	}

	return true
}

// denyIfCapabilityDisabled answers the request with a 403 and reports true when
// the organisation has switched off action. The message names the policy, so an
// operator is not left guessing why a capability their role grants is refused.
func (s *Server) denyIfCapabilityDisabled(c *gin.Context, orgID string, action permission.Action) bool {
	disabled, err := s.capabilityDisabled(c, orgID, action)
	if err != nil {
		// Fail closed: a policy that cannot be read must not silently widen
		// authority. The caller is refused rather than allowed through.
		responses.RespondStructured(c, http.StatusForbidden, "organization policy could not be read")
		c.Abort()

		return true
	}

	if !disabled {
		return false
	}

	responses.RespondStructured(c, http.StatusForbidden,
		"this capability is disabled by organisation policy: "+string(action))
	c.Abort()

	return true
}

// requireInstanceScope returns gin middleware that enforces an instance-scoped
// permission: the caller must hold `action` on the deployment (instance:*),
// resolved from the user's InstanceRole. It consults exactly one grant store —
// the instance one — so a route in the instance group can never be reached by an
// org role, and an org route can never be reached by instance authority. This is
// what keeps the two axes orthogonal rather than hierarchical.
//
// effectiveInstanceRole resolves a user's deployment-wide authority.
//
// This is the single answer every reader uses — the guard below, the capability report, the
// admins listing, and the last-admin count. It exists because there used to be two answers:
// the guard read the role column while /me/capabilities read the grant table, so the console
// offered authority the API then refused.
//
// The grant table wins when it has anything to say, because it carries expiry: a lapsed
// elevation stops counting with no cleanup. The column is the legacy fallback for an account
// that has no grant history at all.
func (s *Server) effectiveInstanceRole(ctx context.Context, user *user.User) permission.InstanceRole {
	fallback := permission.ParseInstanceRole(string(user.InstanceRole))

	if s.instanceGrants == nil {
		return fallback
	}

	live, err := s.instanceGrants.EffectiveRole(ctx, user.ID)
	if err != nil {
		// Fail closed on the read, but keep the caller working: a database blip must not
		// silently promote anybody. The column is the last known value, not a guess.
		return fallback
	}

	return live
}

func (s *Server) requireInstanceScope(action permission.Action) gin.HandlerFunc {
	scope := permission.WildcardScope(permission.ScopeInstance)
	s.recordGuard(guardStoreInstance, action, scope)

	return func(c *gin.Context) {
		if s.checkInstanceScope(c, action, scope) {
			c.Next()
		}
	}
}

// checkInstanceScope evaluates an instance-scoped permission and writes the denial itself.
// It returns true when the caller may proceed, so the per-scope activity-log guard can
// dispatch without nesting middleware.
func (s *Server) checkInstanceScope(c *gin.Context, action permission.Action, scope string) bool {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		c.Abort()

		return false
	}

	// Resolve through the grant store, not the session-loaded column: a just-in-time
	// elevation lives only in the grants table, so reading the column would refuse a
	// grant the caller legitimately holds.
	role := s.effectiveInstanceRole(c.Request.Context(), user)
	if !permission.DefaultScopesForInstanceRole(role).Grants(action, scope) {
		responses.RespondStructured(c, http.StatusForbidden, "insufficient instance authority")
		c.Abort()

		return false
	}

	// Deployment authority has the highest blast radius in the system, so an
	// instance administrator must use a second factor for administrative actions.
	// The test is on the ROLE and the ACTION, not on every instance-scoped route:
	// org.list / org.create are instance scoped so a brand-new account (and an
	// admin who has not enrolled yet) can bootstrap the first organisation, and
	// gating those on MFA locked every ordinary member out of the org picker.
	// Enrollment lives under /v1/auth/mfa/*, which this guard does not cover.
	if role == permission.InstanceAdmin && !user.HasMFA() && !isInstanceBootstrapAction(action, scope) {
		responses.RespondStructuredAbortDetails(c, http.StatusForbidden, apperrors.CodeAuthMFARequired,
			"instance administration requires multi-factor authentication", nil)

		return false
	}

	return true
}

// isInstanceBootstrapAction reports whether an instance-scoped action is part of
// account bootstrap (listing and creating organisations) rather than deployment
// administration. These are granted to every role, including InstanceNone, so they
// must not be held behind the administrator MFA requirement: a member who has not
// enrolled yet still needs the organisation picker.
func isInstanceBootstrapAction(action permission.Action, scope string) bool {
	return permission.DefaultScopesForInstanceRole(permission.InstanceNone).Grants(action, scope)
}

// serviceAccountGrants evaluates a token's effective permissions: its basic
// role's defaults and its fixed-role grants.
func serviceAccountGrants(token *serviceaccount.Token, orgID string, action permission.Action) bool {
	if token == nil {
		return false
	}
	scope := permission.BuildScope(permission.RequiredScope(action), orgID)
	if scope == "" {
		return false
	}
	return token.EffectivePermissions().Grants(action, scope)
}
