package api

import (
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/gin-gonic/gin"
)

// setupLogsRoutes registers the global activity log.
//
// The three scopes are three different authorities, so authorisation is decided
// per request by requireLogScope: a personal read needs only a signed-in
// account, an organisation read needs audit.read on that organisation, and an
// instance read needs deployment-level authority. A single instance guard here
// used to refuse every personal and organisation read with "insufficient
// instance authority", which made the Logs page unusable for ordinary members.
func (s *Server) setupLogsRoutes(r *gin.RouterGroup) {
	if s.logsHandler == nil {
		return
	}

	group := r.Group("/logs")
	group.Use(middleware.NoCache())
	// The org context is resolved but not required: it supplies the organisation the org
	// scope reads, and is absent for a personal read.
	group.Use(middleware.NewOrganizationContext(skipIfMissing).Middleware())
	group.Use(s.requireLogScope())

	group.GET("", s.logsHandler.List)
	group.GET("/facets", s.logsHandler.Facets)
	group.GET("/volume", s.logsHandler.Volume)
}

// requireLogScope applies the guard that matches the requested scope:
//
// personal      any authenticated account (the handler narrows to the caller)
// organization  audit.read on org:* — the org context is required
// instance      audit.read.instance — deployment authority (instance admins and viewers)
//
// The sub-guards call c.Next() themselves on success, so this middleware only
// delegates and never continues the chain twice.
func (s *Server) requireLogScope() gin.HandlerFunc {
	orgGuard := s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg))
	instanceGuard := s.requireInstanceScope(permission.ActionAuditReadInstance)

	return func(c *gin.Context) {
		switch strings.TrimSpace(c.Query("scope")) {
		case "organization":
			orgGuard(c)
		case "instance":
			instanceGuard(c)
		default:
			c.Next()
		}
	}
}
