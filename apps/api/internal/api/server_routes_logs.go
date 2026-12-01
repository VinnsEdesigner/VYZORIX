package api

import (
	"net/http"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	activitylogs "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/logs"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/gin-gonic/gin"
)

// setupLogsRoutes registers the global activity log.
//
// The log spans organisations, so authority is decided per requested scope rather than for
// the whole surface at once (see requireLogScope):
//
//   - personal     — any authenticated member, filtered to their own rows;
//   - organization — audit.read in the selected org, filtered to that org;
//   - instance     — audit.read.instance on the deployment, filtered to deployment-level
//     admin actions and never to a tenant's rows.
//
// The org context is resolved but not required: it supplies the organisation the org scope
// reads and is absent for a personal or instance read.
func (s *Server) setupLogsRoutes(r *gin.RouterGroup) {
	if s.logsHandler == nil {
		return
	}

	group := r.Group("/logs")
	group.Use(middleware.NoCache())
	group.Use(middleware.NewOrganizationContext(skipIfMissing).Middleware())
	group.Use(s.requireLogScope())

	group.GET("", s.logsHandler.List)
	group.GET("/facets", s.logsHandler.Facets)
	group.GET("/volume", s.logsHandler.Volume)
}

// requireLogScope authorises the activity log per requested scope instead of gating the
// whole surface on one store.
//
// Each branch delegates to the same checker the dedicated guard uses, so there is exactly one
// implementation of the grant evaluation. The checker writes its own denial and returns
// false; this guard only continues the chain when it returns true. It deliberately does not
// nest the guard middleware, because a nested c.Next() would run the handler chain twice.
func (s *Server) requireLogScope() gin.HandlerFunc {
	orgAction := permission.ActionAuditRead
	orgScope := permission.WildcardScope(permission.ScopeOrg)
	instanceAction := permission.ActionAuditReadInstance
	instanceScope := permission.WildcardScope(permission.ScopeInstance)

	// The route can reach either store depending on `scope`; record both so the
	// authorization contract walks what is actually registered.
	s.recordGuard(guardStoreOrg, orgAction, orgScope)
	s.recordGuard(guardStoreInstance, instanceAction, instanceScope)

	return func(c *gin.Context) {
		switch strings.TrimSpace(c.Query("scope")) {
		case "", string(activitylogs.ScopePersonal):
			// Personal reads are filtered to the caller by the service, so any
			// authenticated member may use them. A service account has no person to
			// scope to.
			if middleware.GetUserFromContext(c) == nil {
				responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
				c.Abort()

				return
			}
			c.Next()
		case string(activitylogs.ScopeOrganization):
			if s.checkOrgScope(c, orgAction, orgScope) {
				c.Next()
			}
		case string(activitylogs.ScopeInstance):
			if s.checkInstanceScope(c, instanceAction, instanceScope) {
				c.Next()
			}
		default:
			responses.RespondStructured(c, http.StatusBadRequest, "scope must be personal, organization or instance")
			c.Abort()
		}
	}
}
