package api

import (
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// permissionCatalogHandler handles GET /v1/organizations/:id/permissions/catalog.
// @Summary      Get organization permission catalog
// @Description  Returns the org-scoped actions, action sets, role defaults and access-audit actions. The server is the only source of role permissions.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.PermissionCatalogResult  "permission catalog"
// @Failure      400  {object}  openapi.ErrorResponse  "organization id is required"
// @Failure      403  {object}  openapi.ErrorResponse  "organization mismatch"
// @Router       /organizations/{id}/permissions/catalog [get]
func (s *Server) permissionCatalogHandler(c *gin.Context) {
	orgID := c.Param("id")
	if orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id is required")
		return
	}
	if resolved := middleware.GetOrganizationID(c); resolved != "" && resolved != orgID {
		responses.RespondStructured(c, http.StatusForbidden, "organization does not match the authenticated credential")
		return
	}

	catalog := permission.BuildCatalog()

	result := openapi.PermissionCatalogResult{
		Roles:        catalog.Roles,
		Actions:      make([]openapi.PermissionActionInfo, 0, len(catalog.Actions)),
		ActionSets:   make([]openapi.PermissionActionSetInfo, 0, len(catalog.ActionSets)),
		RoleDefaults: make([]openapi.PermissionRoleDefaults, 0, len(catalog.RoleDefaults)),
		AuditActions: audit.AccessActions(),
	}
	for _, action := range catalog.Actions {
		result.Actions = append(result.Actions, openapi.PermissionActionInfo{
			Action: string(action.Action),
			Scope:  action.Scope,
			Access: action.Access.String(),
		})
	}
	for _, set := range catalog.ActionSets {
		members := make([]string, 0, len(set.Members))
		for _, member := range set.Members {
			members = append(members, string(member))
		}
		result.ActionSets = append(result.ActionSets, openapi.PermissionActionSetInfo{
			Action:  string(set.Action),
			Members: members,
			Roles:   set.Roles,
		})
	}
	for _, defaults := range catalog.RoleDefaults {
		grants := make([]openapi.PermissionGrantInfo, 0, len(defaults.Grants))
		for _, grant := range defaults.Grants {
			grants = append(grants, openapi.PermissionGrantInfo{
				Action: string(grant.Action),
				Scope:  grant.Scope,
			})
		}
		result.RoleDefaults = append(result.RoleDefaults, openapi.PermissionRoleDefaults{
			Role:   defaults.Role,
			Grants: grants,
		})
	}

	c.JSON(http.StatusOK, result)
}
