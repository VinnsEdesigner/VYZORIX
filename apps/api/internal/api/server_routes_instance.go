package api

import (
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/gin-gonic/gin"
)

// setupInstanceRoutes registers the deployment-scoped surface under /v1/instance.
//
// The group is the declaration of context: every route in it is guarded by
// requireInstanceScope, so authority comes from the user's InstanceRole and never
// from an org membership. The reverse holds too, which keeps the two axes
// orthogonal rather than hierarchical.
func (s *Server) setupInstanceRoutes(r *gin.RouterGroup) {
	instance := r.Group("/instance")
	instance.Use(middleware.NoCache())
	{
		// admin.lockout names a user and locks them out of the deployment, so its
		// blast radius is not contained by any org. The org-local sibling is
		// members.write (suspend/reinstate a member of this org), which stays on the
		// org routes: a different action, not a duplicate.
		instance.POST("/lockout/unlock/:user_id",
			s.requireInstanceScope(permission.ActionInstanceWrite),
			s.authHandlers.Lockout.UnlockAccount)

		// Account state is deployment authority: disabling or deleting an account
		// reaches every organisation the person belongs to, so an org super_admin
		// must not hold it. Guarded by admin.users on the instance store. The
		// org-local siblings are members.write (suspend a membership) and
		// members.delete (remove a membership), which leave the account intact.
		if s.authHandlers != nil && s.authHandlers.Admin != nil {
			instance.POST("/users/:id/disable",
				s.requireInstanceScope(permission.ActionInstanceWrite),
				s.authHandlers.Admin.DisableUser)
			instance.POST("/users/:id/enable",
				s.requireInstanceScope(permission.ActionInstanceWrite),
				s.authHandlers.Admin.EnableUser)
			instance.DELETE("/users/:id",
				s.requireInstanceScope(permission.ActionInstanceDelete),
				s.authHandlers.Admin.DeleteUser)
			// Deployment-wide authority is the same action as disable/delete: it reaches every
			// organisation the person belongs to. Guarded by admin.users on the instance store.
			// The handler refuses self-changes and the service refuses to remove the last admin,
			// so this cannot be used to lock a deployment out.
			instance.PUT("/users/:id/instance-role",
				s.requireInstanceScope(permission.ActionInstanceWrite),
				s.authHandlers.Admin.SetInstanceRole)
			// Look up ONE account by email AND display name, for the promote/demote flow.
			// There is deliberately no deployment-wide listing: the roster of accounts is
			// personal data, and an administrator acting on a person does not need to read
			// everyone. The org-scoped /v1/auth/admin/users is cookie-only and joins on one
			// organisation's memberships, which is a different question.
			instance.GET("/users/lookup",
				s.requireInstanceScope(permission.ActionInstanceWrite),
				s.authHandlers.Admin.LookupInstanceUser)
			// Administrators only — never the deployment's full roster. Seeing who holds
			// authority is needed to avoid locking yourself out; seeing every account is
			// personal data an administrator has no need for.
			instance.GET("/admins",
				s.requireInstanceScope(permission.ActionInstanceRead),
				s.authHandlers.Admin.ListInstanceAdmins)
			// Grant, optionally time-boxed (ttl_minutes) for just-in-time elevation.
			instance.POST("/admins",
				s.requireInstanceScope(permission.ActionInstanceWrite),
				s.authHandlers.Admin.GrantInstanceRole)
		}
	}
}
