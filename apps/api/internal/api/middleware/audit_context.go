// Package middleware provides HTTP middleware.
package middleware

import (
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/gin-gonic/gin"
)

// AuditContext stamps the authenticated actor onto the request context so a
// service that writes an audit entry with that context lands with an actor.
//
// Without it, entries written below the handler layer (service accounts, for
// instance) carried an empty user_id and could not be attributed to anyone.
// It must run after authentication — it reads the user the auth middleware put
// on the gin context — and the organisation is stamped separately by
// OrganizationContext, which is where the authoritative org is resolved.
func AuditContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		if user := GetUserFromContext(c); user != nil && user.ID != "" {
			c.Request = c.Request.WithContext(audit.WithActor(c.Request.Context(), user.ID))
		}

		c.Next()
	}
}
