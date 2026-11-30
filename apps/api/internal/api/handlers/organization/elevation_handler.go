package organization

import (
	"errors"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appOrganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.GrantElevationRequest
	_ openapi.Elevation
	_ openapi.ElevationListResult
	_ openapi.SuccessResult
	_ openapi.ErrorResponse
)

// ElevationHandler serves time-boxed org permission grants.
type ElevationHandler struct {
	service   *appOrganization.ElevationService
	presenter *response.Presenter
}

// NewElevationHandler builds the handler.
func NewElevationHandler(service *appOrganization.ElevationService, presenter *response.Presenter) *ElevationHandler {
	return &ElevationHandler{service: service, presenter: presenter}
}

// Grant handles POST /v1/organizations/:id/elevations.
// @Summary      Grant a time-boxed permission
// @Description  Grants one action on one scope to a member for a bounded time. The actor must have a strictly higher role and already hold the action durably.
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id    path  string  true  "organization ID"
// @Param        body  body  openapi.GrantElevationRequest  true  "elevation"
// @Success      201  {object}  openapi.Elevation  "granted"
// @Failure      400  {object}  openapi.ErrorResponse  "bad action, scope or ttl"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "insufficient authority or target role"
// @Failure      404  {object}  openapi.ErrorResponse  "target is not a member"
// @Router       /organizations/{id}/elevations [post]
func (h *ElevationHandler) Grant(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")

		return
	}

	orgID := c.Param("id")
	if orgID == "" {
		h.presenter.BadRequest(c, "organization id is required")

		return
	}

	var req openapi.GrantElevationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "user_id, action, scope and ttl_minutes are required")

		return
	}

	e, err := h.service.Grant(c.Request.Context(), appOrganization.GrantElevationInput{
		OrgID:        orgID,
		ActorID:      user.ID,
		TargetUserID: req.UserID,
		Action:       req.Action,
		Scope:        req.Scope,
		Reason:       req.Reason,
		IPAddress:    c.ClientIP(),
		TTLMinutes:   req.TtlMinutes,
		Delegable:    req.Delegable,
	})
	if err != nil {
		h.writeElevationError(c, err)

		return
	}

	h.presenter.Created(c, elevationJSON(e))
}

// List handles GET /v1/organizations/:id/elevations.
// @Summary      List time-boxed permissions
// @Description  Returns the organisation's elevations, newest first, optionally filtered to one user.
// @Tags         members
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        id       path   string  true   "organization ID"
// @Param        user_id  query  string  false  "filter to one user"
// @Success      200  {object}  openapi.ElevationListResult  "elevations"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /organizations/{id}/elevations [get]
func (h *ElevationHandler) List(c *gin.Context) {
	orgID := c.Param("id")
	if orgID == "" {
		h.presenter.BadRequest(c, "organization id is required")

		return
	}

	elevations, err := h.service.List(c.Request.Context(), orgID, c.Query("user_id"))
	if err != nil {
		h.presenter.InternalError(c, "failed to list elevations")

		return
	}

	out := make([]openapi.Elevation, 0, len(elevations))
	for _, e := range elevations {
		out = append(out, elevationJSON(e))
	}

	h.presenter.OK(c, openapi.ElevationListResult{Elevations: out})
}

// Revoke handles DELETE /v1/organizations/:id/elevations/:elevationId.
// @Summary      Revoke a time-boxed permission
// @Description  Ends an elevation early. The actor must have a strictly higher role than the target.
// @Tags         members
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id           path  string  true  "organization ID"
// @Param        elevationId  path  string  true  "elevation ID"
// @Success      200  {object}  openapi.SuccessResult  "revoked"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "insufficient authority"
// @Failure      404  {object}  openapi.ErrorResponse  "elevation not found"
// @Router       /organizations/{id}/elevations/{elevationId} [delete]
func (h *ElevationHandler) Revoke(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")

		return
	}

	orgID := c.Param("id")
	elevationID := c.Param("elevationId")
	if orgID == "" || elevationID == "" {
		h.presenter.BadRequest(c, "organization id and elevation id are required")

		return
	}

	if err := h.service.Revoke(c.Request.Context(), orgID, user.ID, elevationID, c.ClientIP()); err != nil {
		h.writeElevationError(c, err)

		return
	}

	h.presenter.OK(c, openapi.SuccessResult{Success: true, Message: "elevation revoked"})
}

func (h *ElevationHandler) writeElevationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appOrganization.ErrElevationInvalidAction),
		errors.Is(err, appOrganization.ErrElevationInvalidScope),
		errors.Is(err, appOrganization.ErrElevationInvalidTTL):
		h.presenter.BadRequest(c, err.Error())
	case errors.Is(err, appOrganization.ErrElevationSelf),
		errors.Is(err, appOrganization.ErrElevationTargetRole),
		errors.Is(err, appOrganization.ErrElevationNotPermitted):
		h.presenter.Forbidden(c, err.Error())
	case errors.Is(err, permission.ErrElevationNotFound):
		h.presenter.NotFound(c, "elevation not found")
	case errors.Is(err, organization.ErrMemberNotFound),
		errors.Is(err, appOrganization.ErrNotOrgMember):
		h.presenter.NotFound(c, "member not found")
	default:
		h.presenter.InternalError(c, "failed to update elevation")
	}
}

func elevationJSON(e *permission.Elevation) openapi.Elevation {
	out := openapi.Elevation{
		ID:        e.ID,
		OrgID:     e.OrgID,
		UserID:    e.UserID,
		Action:    string(e.Action),
		Scope:     e.Scope,
		GrantedBy: e.GrantedBy,
		GrantedAt: e.GrantedAt,
		ExpiresAt: e.ExpiresAt,
		Reason:    e.Reason,
		RevokedBy: e.RevokedBy,
	}
	if e.RevokedAt != 0 {
		revokedAt := e.RevokedAt
		out.RevokedAt = &revokedAt
	}

	return out
}

// Grantable handles GET /v1/organizations/:id/grantable.
// @Summary      List permissions a user can grant
// @Description  Returns the (action, scope, source) set a member may grant to others.
// @Tags         members
// @Produce      json
// @Param        id       path   string  true   "organization ID"
// @Param        user_id  query  string  false  "user id (defaults to the caller)"
// @Success      200  {object}  openapi.GrantablePermissionListResult  "grantable permissions"
// @Failure      400  {object}  openapi.ErrorResponse  "bad request"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /organizations/{id}/grantable [get]
func (h *ElevationHandler) Grantable(c *gin.Context) {
	orgID := c.Param("id")
	userID := strings.TrimSpace(c.Query("user_id"))
	if userID == "" {
		if user := middleware.GetUserFromContext(c); user != nil {
			userID = user.ID
		}
	}
	if orgID == "" || userID == "" {
		h.presenter.BadRequest(c, "organization id and user id are required")

		return
	}

	perms, err := h.service.Grantable(c.Request.Context(), orgID, userID)
	if err != nil {
		h.writeElevationError(c, err)

		return
	}

	out := make([]openapi.GrantablePermission, 0, len(perms))
	for _, p := range perms {
		item := openapi.GrantablePermission{Action: p.Action, Scope: p.Scope, Source: p.Source}
		if p.ExpiresAt != 0 {
			expires := p.ExpiresAt
			item.ExpiresAt = &expires
		}
		out = append(out, item)
	}

	h.presenter.OK(c, openapi.GrantablePermissionListResult{Permissions: out})
}
