package middleware

import (
	"context"
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/gin-gonic/gin"
)

// ContextKeyMembership is the key used to store organization membership in gin context.
const ContextKeyMembership = "org_membership"

// OrganizationMembershipChecker defines the interface for checking organization membership.
type OrganizationMembershipChecker interface {
	GetMembership(ctx context.Context, userID, orgID string) (interface{}, error)
}

// OrganizationLifecycleReader reports whether an organisation is active, paused or
// archived. It is optional: a checker that does not implement it leaves the pause
// gate unenforced, and the middleware records that rather than assuming active.
type OrganizationLifecycleReader interface {
	OrganizationLifecycle(ctx context.Context, orgID string) (string, error)
}

// OrganizationMembership middleware validates user's membership in the organization.
type OrganizationMembership struct {
	membershipChecker OrganizationMembershipChecker
}

// NewOrganizationMembership creates a new OrganizationMembership middleware.
func NewOrganizationMembership(checker OrganizationMembershipChecker) *OrganizationMembership {
	return &OrganizationMembership{
		membershipChecker: checker,
	}
}

// Middleware returns the gin middleware handler.
func (m *OrganizationMembership) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID := GetOrganizationID(c)
		if orgID == "" {
			responses.RespondStructuredAbort(c, http.StatusBadRequest,

				"organization context required",
			)
			return
		}

		// A service account has no user and no membership row; its credential is the
		// membership, and auth already pinned the org to the owning account.
		if c.GetString("auth_type") == "service_account" {
			if acctOrg := c.GetString("service_account_org_id"); acctOrg != "" && acctOrg != orgID {
				responses.RespondStructuredAbort(c, http.StatusForbidden, "service account does not belong to this organization")
				return
			}
			c.Next()
			return
		}

		// Get user from context (set by auth middleware).
		user := GetUserFromContext(c)
		if user == nil {
			responses.RespondStructuredAbort(c, http.StatusUnauthorized,

				"authentication required",
			)
			return
		}

		// If no membership checker is configured, deny access (fail secure).
		if m.membershipChecker == nil {
			responses.RespondStructuredAbort(c, http.StatusInternalServerError,

				"membership validation not configured",
			)
			return
		}

		// Check if user is a member of the organization.
		membership, err := m.membershipChecker.GetMembership(c.Request.Context(), user.ID, orgID)
		if err != nil {
			responses.RespondStructuredAbort(c, http.StatusForbidden,

				"not a member of this organization",
			)
			return
		}

		// Store actual membership object in context for downstream use.
		// GetMembership returns interface{}, so we need to assert the type.
		if member, ok := membership.(*organization.OrganizationMember); ok {
			c.Set(ContextKeyMembership, member)
		} else {
			// Fallback: store the raw value if it's not the expected type.
			c.Set(ContextKeyMembership, membership)
		}

		// A paused organisation is closed to its members. Everything above proved who
		// the caller is and that they belong; this decides whether the organisation is
		// open for business. It runs after membership so a non-member learns nothing
		// about the organisation's state.
		//
		// The two paths that must still work are exempted by route, not by role: a
		// super_admin has to be able to resume what they paused, and the console has to
		// read the organisation to show them the control that does it.
		if reason := m.pausedRefusal(c); reason != "" {
			responses.RespondStructuredAbort(c, http.StatusForbidden, reason)
			return
		}

		c.Next()
	}
}

// pausedRefusal returns a refusal message when the organisation is paused and the
// current route is not one of the ones that must keep working, or "" when the request
// may continue.
func (m *OrganizationMembership) pausedRefusal(c *gin.Context) string {
	reader, ok := m.membershipChecker.(OrganizationLifecycleReader)
	if !ok {
		// A checker that cannot answer is not evidence of a pause. Refusing here would
		// break every deployment that has not wired the reader, so this fails open on a
		// capability gap while failing closed on a real read error below.
		return ""
	}

	orgID := GetOrganizationID(c)
	lifecycle, err := reader.OrganizationLifecycle(c.Request.Context(), orgID)
	if err != nil {
		// A read failure must not silently open a paused organisation.
		return "organization state could not be verified"
	}

	if lifecycle == string(organization.OrganizationLifecycleArchived) {
		return "organization has been deleted"
	}

	if lifecycle != string(organization.OrganizationLifecycleInactive) {
		return ""
	}

	if pausedRouteAllowed(c) {
		return ""
	}

	return "organization is paused; ask an organisation admin to resume it"
}

// pausedRouteAllowed reports whether the request is one of the few that must keep
// working while an organisation is paused.
//
// The split is lifecycle versus content, not role: the lifecycle routes read and
// change the organisation's own state, so they must stay reachable or a pause could
// never be undone, and each of them decides its own state error (pausing twice is a
// 409 from the state machine, not a 403 from here). Everything else is content, and
// content is closed while paused.
func pausedRouteAllowed(c *gin.Context) bool {
	method := c.Request.Method
	fullPath := c.FullPath()

	switch fullPath {
	case "/v1/organizations/:id":
		return method == http.MethodGet || method == http.MethodPatch || method == http.MethodDelete
	case "/v1/organizations/:id/pause", "/v1/organizations/:id/resume":
		return true
	default:
		return false
	}
}

// RequireOrganizationMembership is a convenience function for requiring organization membership.
// Note: This should only be used when the membership checker has been set via NewOrganizationMembership.
func RequireOrganizationMembership() gin.HandlerFunc {
	return NewOrganizationMembership(nil).Middleware()
}
