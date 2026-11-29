package api

import (
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/gin-gonic/gin"
)

// setupLogsRoutes registers the global activity log.
//
// Access is instance-admin only. The log spans organisations — an entry names another
// tenant's actor, resource and request — so it is deployment authority, not org authority:
// an org admin holds audit.read for their own org and must not reach this. The guard is
// requireInstanceScope, so authority comes from the user's InstanceRole and never from a
// membership.
func (s *Server) setupLogsRoutes(r *gin.RouterGroup) {
	if s.logsHandler == nil {
		return
	}

	group := r.Group("/logs")
	group.Use(middleware.NoCache())
	// The org context is resolved but not required: it supplies the organisation the org
	// scope reads, and is absent for a personal read.
	group.Use(middleware.NewOrganizationContext(skipIfMissing).Middleware())
	group.Use(s.requireInstanceScope(permission.ActionAdminUsers))

	group.GET("", s.logsHandler.List)
	group.GET("/facets", s.logsHandler.Facets)
	group.GET("/volume", s.logsHandler.Volume)
}
