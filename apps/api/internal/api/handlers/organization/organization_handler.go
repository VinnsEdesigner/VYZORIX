package organization

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appOrganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.Organization
	_ openapi.OrganizationListResult
	_ openapi.CreateOrganizationRequest
	_ openapi.SelectOrganizationRequest
	_ openapi.ErrorResponse
)

// OrganizationHandler handles organization-related HTTP requests.
type OrganizationHandler struct {
	orgService    *appOrganization.OrganizationService
	memberService *appOrganization.MemberService
	presenter     *response.Presenter
}

// NewOrganizationHandler creates a new OrganizationHandler.
func NewOrganizationHandler(
	orgService *appOrganization.OrganizationService,
	memberService *appOrganization.MemberService,
	presenter *response.Presenter,
) *OrganizationHandler {
	return &OrganizationHandler{
		orgService:    orgService,
		memberService: memberService,
		presenter:     presenter,
	}
}

// Create handles POST /v1/organizations.
// @Summary      Create organization
// @Description  Creates a new organization and makes the caller its owner
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.CreateOrganizationRequest  true  "organization definition"
// @Success      201  {object}  openapi.Organization  "created organization"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations [post]
func (h *OrganizationHandler) Create(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	var req struct {
		Name        string `json:"name"`
		Description string `json:"description" binding:"required"`
		Role        string `json:"role" binding:"required"`
		MaxMembers  int    `json:"maxMembers"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "Invalid request body: description is required")
		return
	}

	// Validate description is not empty after trimming.
	if strings.TrimSpace(req.Description) == "" {
		h.presenter.BadRequest(c, "description is required and cannot be empty")
		return
	}

	// Validate role.
	if req.Role != "super_admin" && req.Role != "admin" {
		h.presenter.BadRequest(c, "role must be 'super_admin' or 'admin'")
		return
	}

	// Name defaults to "personal" if empty.
	if req.Name == "" {
		req.Name = "personal"
	}

	org, err := h.orgService.CreateOrganization(c.Request.Context(), user.ID, req.Name, req.Description, req.MaxMembers, req.Role)
	if err != nil {
		slog.Error("CreateOrganization failed", "userID", user.ID, "name", req.Name, "error", err)
		if errors.Is(err, appOrganization.ErrMaxOrgsReached) {
			h.presenter.Forbidden(c, "maximum 2 active organizations allowed")
			return
		}
		if errors.Is(err, organization.ErrOrganizationExists) {
			h.presenter.Conflict(c, "organization with this name already exists")
			return
		}
		h.presenter.InternalError(c, "failed to create organization: "+err.Error())
		return
	}

	h.presenter.Created(c, openapi.Organization{
		ID:          org.ID,
		Name:        org.Name,
		Description: org.Description,
		CreatedBy:   org.CreatedBy,
		CreatedAt:   org.CreatedAt.UnixMilli(),
		MaxMembers:  org.MaxMembers,
		IsActive:    org.IsActive(),
		Lifecycle:   string(org.Lifecycle),
	})
}

// List handles GET /v1/organizations.
// @Summary      List organizations
// @Description  Returns all organizations the user is a member of
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.OrganizationListResult  "organizations"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations [get]
func (h *OrganizationHandler) List(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgs, err := h.orgService.ListOrganizations(c.Request.Context(), user.ID)
	if err != nil {
		h.presenter.InternalError(c, "failed to list organizations")
		return
	}

	result := make([]openapi.Organization, len(orgs))
	for i, org := range orgs {
		item := openapi.Organization{
			ID:          org.ID,
			Name:        org.Name,
			CreatedBy:   org.CreatedBy,
			MaxMembers:  org.MaxMembers,
			IsActive:    org.IsActive(),
			Lifecycle:   string(org.Lifecycle),
			MemberCount: org.MemberCount,
		}
		if !org.CreatedAt.IsZero() {
			item.CreatedAt = org.CreatedAt.UnixMilli()
		}
		if !org.UpdatedAt.IsZero() {
			item.UpdatedAt = int64Ptr(org.UpdatedAt.UnixMilli())
		}
		result[i] = item
	}

	h.presenter.OK(c, openapi.OrganizationListResult{
		Organizations: result,
	})
}

// Get handles GET /v1/organizations/:id.
// @Summary      Get organization
// @Description  Returns one organization by ID with member count
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.Organization  "organization"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id} [get]
func (h *OrganizationHandler) Get(c *gin.Context) {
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

	// Use membership from context (set by OrganizationMembership middleware).
	// If middleware didn't run, fall back to service call.
	member := middleware.GetMembership(c)
	if member == nil {
		var err error
		_, err = h.memberService.GetMembership(c.Request.Context(), user.ID, orgID)
		if err != nil {
			h.presenter.Forbidden(c, "access denied")
			return
		}
	} else {
		// Check minimum role: require at least user role.
		if member.Role.Level() < organization.RoleOperator.Level() {
			h.presenter.Forbidden(c, "insufficient permissions: operator role required")
			return
		}
	}

	org, err := h.orgService.GetOrganizationWithMembers(c.Request.Context(), orgID)
	if err != nil {
		if errors.Is(err, organization.ErrNotFound) {
			h.presenter.NotFound(c, "organization not found")
			return
		}
		h.presenter.InternalError(c, "failed to get organization")
		return
	}

	h.presenter.OK(c, openapi.Organization{
		ID:          org.ID,
		Name:        org.Name,
		CreatedBy:   org.CreatedBy,
		CreatedAt:   org.CreatedAt.UnixMilli(),
		UpdatedAt:   int64Ptr(org.UpdatedAt.UnixMilli()),
		MaxMembers:  org.MaxMembers,
		IsActive:    org.IsActive(),
		Lifecycle:   string(org.Lifecycle),
		MemberCount: org.MemberCount,
	})
}

// Update handles PATCH /v1/organizations/:id.
// @Summary      Update organization
// @Description  Updates mutable organization fields. Sensitive fields (maxMembers, isActive) require super_admin
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Param        body  body  openapi.UpdateOrganizationRequest  true  "organization update"
// @Success      200  {object}  openapi.Organization  "updated organization"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied / insufficient role"
// @Failure      404  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id} [patch]
func (h *OrganizationHandler) Update(c *gin.Context) {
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

	var req struct {
		Name       *string `json:"name"`
		MaxMembers *int    `json:"maxMembers"`
		IsActive   *bool   `json:"isActive"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "Invalid request body")
		return
	}
	// These are sensitive fields that affect billing and org lifecycle.
	if req.MaxMembers != nil || req.IsActive != nil {
		member, err := h.memberService.GetMembership(c.Request.Context(), user.ID, orgID)
		if err != nil {
			h.presenter.Forbidden(c, "access denied")
			return
		}
		if !member.Role.IsSuperAdmin() {
			h.presenter.Forbidden(c, "modifying maxMembers or isActive requires super_admin role")
			return
		}
	} else {
		// For non-sensitive fields, just check if user can manage organization.
		if err := h.memberService.CheckCanManageOrganization(c.Request.Context(), user.ID, orgID); err != nil {
			h.presenter.Forbidden(c, "access denied")
			return
		}
	}

	org, err := h.orgService.UpdateOrganization(c.Request.Context(), orgID, req.Name, req.MaxMembers, req.IsActive)
	if err != nil {
		if errors.Is(err, organization.ErrNotFound) {
			h.presenter.NotFound(c, "organization not found")
			return
		}
		h.presenter.InternalError(c, "failed to update organization")
		return
	}

	h.presenter.OK(c, openapi.Organization{
		ID:          org.ID,
		Name:        org.Name,
		CreatedBy:   org.CreatedBy,
		CreatedAt:   org.CreatedAt.UnixMilli(),
		UpdatedAt:   int64Ptr(org.UpdatedAt.UnixMilli()),
		MaxMembers:  org.MaxMembers,
		IsActive:    org.IsActive(),
		Lifecycle:   string(org.Lifecycle),
		MemberCount: org.MemberCount,
	})
}

// Delete handles DELETE /v1/organizations/:id.
// @Summary      Delete organization
// @Description  Deletes an organization. Only super_admin members can delete
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id     path  string  true  "organization ID"
// @Success      200  {object}  openapi.MessageResult  "deletion result"
// @Failure      400  {object}  openapi.ErrorResponse  "organization id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "organization not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id} [delete]
func (h *OrganizationHandler) Delete(c *gin.Context) {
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

	// Use membership from context (set by OrganizationMembership middleware).
	// If middleware didn't run, fall back to service call.
	member := middleware.GetMembership(c)
	if member == nil {
		var err error
		member, err = h.memberService.GetMembership(c.Request.Context(), user.ID, orgID)
		if err != nil {
			h.presenter.Forbidden(c, "access denied")
			return
		}
	}

	if !member.Role.CanDeleteOrganization() {
		h.presenter.Forbidden(c, "only super_admin can delete organization")
		return
	}

	if err := h.orgService.DeleteOrganization(c.Request.Context(), orgID); err != nil {
		if errors.Is(err, organization.ErrNotFound) {
			h.presenter.NotFound(c, "organization not found")
			return
		}
		h.presenter.InternalError(c, "failed to delete organization")
		return
	}

	h.presenter.OK(c, openapi.MessageResult{
		Message: "organization deleted",
	})
}

// Pause handles POST /v1/organizations/:id/pause.
// @Summary      Pause organization
// @Description  Pauses an organization. Its members keep their membership but every org-scoped route refuses them until it is resumed, and the organization is no longer offered for selection. Requires super_admin.
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.Organization  "paused organization"
// @Failure      400  {object}  openapi.ErrorResponse  "organization id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "organization not found"
// @Failure      409  {object}  openapi.ErrorResponse  "organization already paused or deleted"
// @Router       /organizations/{id}/pause [post]
func (h *OrganizationHandler) Pause(c *gin.Context) {
	h.setPaused(c, true)
}

// Resume handles POST /v1/organizations/:id/resume.
// @Summary      Resume organization
// @Description  Resumes a paused organization, restoring access for its members. Requires super_admin.
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.Organization  "resumed organization"
// @Failure      400  {object}  openapi.ErrorResponse  "organization id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "organization not found"
// @Failure      409  {object}  openapi.ErrorResponse  "organization is not paused"
// @Router       /organizations/{id}/resume [post]
func (h *OrganizationHandler) Resume(c *gin.Context) {
	h.setPaused(c, false)
}

// setPaused is the shared body of Pause and Resume. Pausing and resuming are one
// transition seen from two sides, so the authorization, the not-found mapping and the
// response projection live once rather than twice with a difference.
func (h *OrganizationHandler) setPaused(c *gin.Context, paused bool) {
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

	member := middleware.GetMembership(c)
	if member == nil {
		var err error
		member, err = h.memberService.GetMembership(c.Request.Context(), user.ID, orgID)
		if err != nil {
			h.presenter.Forbidden(c, "access denied")
			return
		}
	}

	// Pausing changes what every member can do, so it is the same authority as
	// deletion rather than settings.write.
	if !member.Role.CanDeleteOrganization() {
		h.presenter.Forbidden(c, "only super_admin can pause or resume an organization")
		return
	}

	isActive := !paused

	org, err := h.orgService.UpdateOrganization(c.Request.Context(), orgID, nil, nil, &isActive)
	if err != nil {
		switch {
		case errors.Is(err, organization.ErrNotFound):
			h.presenter.NotFound(c, "organization not found")
		case errors.Is(err, organization.ErrInvalidOrganizationTransition):
			// Pausing an already-paused org, or resuming an active or deleted one, is a
			// no-op the state machine rightly refuses. 409 says the request was well
			// formed but the organisation was not in a state to accept it, rather than
			// inventing a 200 for a change that did not happen.
			if paused {
				h.presenter.Conflict(c, "organization is already paused, or has been deleted")
			} else {
				h.presenter.Conflict(c, "organization is not paused")
			}
		default:
			h.presenter.InternalError(c, "failed to change organization state")
		}

		return
	}

	h.presenter.OK(c, openapi.Organization{
		ID:          org.ID,
		Name:        org.Name,
		CreatedBy:   org.CreatedBy,
		CreatedAt:   org.CreatedAt.UnixMilli(),
		UpdatedAt:   int64Ptr(org.UpdatedAt.UnixMilli()),
		MaxMembers:  org.MaxMembers,
		IsActive:    org.IsActive(),
		Lifecycle:   string(org.Lifecycle),
		MemberCount: org.MemberCount,
	})
}
