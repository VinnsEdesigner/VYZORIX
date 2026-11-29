package organization

import (
	"errors"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appOrganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.OrganizationPolicyResult
	_ openapi.OrganizationPolicyUpdateRequest
)

// PolicyHandler handles the organisation policy endpoints.
type PolicyHandler struct {
	policyService *appOrganization.PolicyService
	memberService *appOrganization.MemberService
	presenter     *response.Presenter
}

// NewPolicyHandler creates a new PolicyHandler.
func NewPolicyHandler(
	policyService *appOrganization.PolicyService,
	memberService *appOrganization.MemberService,
	presenter *response.Presenter,
) *PolicyHandler {
	return &PolicyHandler{
		policyService: policyService,
		memberService: memberService,
		presenter:     presenter,
	}
}

// GetPolicy handles GET /v1/organizations/:id/policy.
// @Summary      Get organization policy
// @Description  Returns the organisation's explicit policy values plus the default for every known key. Readable by any member: a person is entitled to know the rules that apply to them.
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.OrganizationPolicyResult  "organization policy"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "not a member"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/policy [get]
func (h *PolicyHandler) GetPolicy(c *gin.Context) {
	orgID, ok := authorizeOrgMember(c, h.memberService, h.presenter)
	if !ok {
		return
	}

	h.respondWithPolicy(c, orgID)
}

// respondWithPolicy writes the current policy in the shape both endpoints return:
// what the organisation set, plus the default for every known key so a console can
// render the full set without a second call.
func (h *PolicyHandler) respondWithPolicy(c *gin.Context, orgID string) {
	explicit, err := h.policyService.Explicit(c.Request.Context(), orgID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get policy")
		return
	}

	defaults := make(map[string]any, len(policy.Schema))
	for key, spec := range policy.Schema {
		defaults[key] = spec.Default
	}

	h.presenter.OK(c, openapi.OrganizationPolicyResult{Policy: explicit, Defaults: defaults})
}

// UpdatePolicy handles PATCH /v1/organizations/:id/policy.
// @Summary      Update organization policy
// @Description  Upserts each key in a flat map. A null value clears the key, returning it to its default. Every key and value is validated against the policy schema; an unknown key or an out-of-range value is 400.
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id    path  string  true  "organization ID"
// @Param        body  body  openapi.OrganizationPolicyUpdateRequest  true  "policy updates"
// @Success      200  {object}  openapi.OrganizationPolicyResult  "updated organization policy"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required / invalid policy"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/policy [patch]
func (h *PolicyHandler) UpdatePolicy(c *gin.Context) {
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

	// A policy reaches every member, so write is admin-only even though read is not.
	if err := h.memberService.CheckCanManageOrganization(c.Request.Context(), user.ID, orgID); err != nil {
		h.presenter.Forbidden(c, "access denied")
		return
	}

	var req openapi.OrganizationPolicyUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request body")
		return
	}

	updates := req.Policy
	if updates == nil {
		updates = map[string]any{}
	}

	changes, err := h.policyService.Update(c.Request.Context(), orgID, user.ID, updates)
	if err != nil {
		if errors.Is(err, policy.ErrValidation) {
			h.presenter.BadRequest(c, err.Error())
			return
		}
		h.presenter.InternalError(c, "failed to update policy")
		return
	}

	h.auditPolicyChanges(c, user.ID, orgID, changes)

	h.respondWithPolicy(c, orgID)
}

// auditPolicyChanges writes one activity entry per changed policy, so the trail
// names what moved rather than a single opaque "policy changed".
func (h *PolicyHandler) auditPolicyChanges(c *gin.Context, actorID, orgID string, changes map[string]appOrganization.OptionChange) {
	for key, change := range changes {
		h.presenter.AdminAction(c, actorID, "org_policy_changed", "organization", orgID, map[string]string{
			"key":       key,
			"old_value": formatAuditValue(change.Old, change.HadOld),
			"new_value": formatAuditValue(change.New, change.IsSet),
		})
	}
}
