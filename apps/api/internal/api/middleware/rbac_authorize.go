package middleware

import (
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/gin-gonic/gin"
)

// RequireOrgRole returns middleware that requires a minimum role level in the organization.
func RequireOrgRole(minRole organization.OrganizationRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := GetUserFromContext(c)
		if user == nil {
			responses.RespondStructured(c, http.StatusUnauthorized,

				"authentication required",
			)
			c.Abort()
			return
		}

		membership := user.GetMembership(GetOrganizationID(c))
		if membership == nil || !membership.IsActive() || membership.Role.Level() < minRole.Level() {
			responses.RespondStructured(c, http.StatusForbidden,

				"insufficient organization role",
			)
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequirePermission returns middleware that requires a specific permission.
func RequirePermission(perm user.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := GetUserFromContext(c)
		if user == nil {
			responses.RespondStructured(c, http.StatusUnauthorized,

				"authentication required",
			)
			c.Abort()
			return
		}

		if !user.HasPermission(perm) {
			responses.RespondStructured(c, http.StatusForbidden,

				"insufficient permissions",
			)
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireAnyPermission returns middleware that checks for any of the given permissions.
func RequireAnyPermission(perms ...user.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := GetUserFromContext(c)
		if user == nil {
			responses.RespondStructured(c, http.StatusUnauthorized,

				"authentication required",
			)
			c.Abort()
			return
		}

		if !user.HasAnyPermission(perms...) {
			responses.RespondStructured(c, http.StatusForbidden,

				"insufficient permissions",
			)
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireAllPermissions returns middleware that checks for all of the given permissions.
func RequireAllPermissions(perms ...user.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := GetUserFromContext(c)
		if user == nil {
			responses.RespondStructured(c, http.StatusUnauthorized,

				"authentication required",
			)
			c.Abort()
			return
		}

		if !user.HasAllPermissions(perms...) {
			responses.RespondStructured(c, http.StatusForbidden,

				"insufficient permissions",
			)
			c.Abort()
			return
		}

		c.Next()
	}
}
