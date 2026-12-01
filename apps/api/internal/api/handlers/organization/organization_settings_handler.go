package organization

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	appOrganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

func orgThresholdsToOpenAPI(t *organization.Thresholds) *openapi.UserThresholds {
	if t == nil {
		return nil
	}
	return &openapi.UserThresholds{
		RiskWarn:    t.RiskWarn,
		RiskCrit:    t.RiskCrit,
		ThermalWarn: t.ThermalWarn,
		ThermalCrit: t.ThermalCrit,
		BufferWarn:  t.BufferWarn,
		BufferCrit:  t.BufferCrit,
	}
}

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.OrganizationSettingsResult
	_ openapi.OrganizationPreferencesResult
	_ openapi.OrganizationPreferencesUpdateRequest
	_ openapi.UpdateOrganizationSettingsRequest
	_ openapi.ThresholdsResult
	_ openapi.ThresholdUpdateRequest
	_ openapi.ErrorResponse
)

// SettingsHandler handles organization settings HTTP requests.
type SettingsHandler struct {
	settingsService *appOrganization.OrganizationSettingsService
	memberService   *appOrganization.MemberService
	presenter       *response.Presenter
}

// NewSettingsHandler creates a new SettingsHandler.
func NewSettingsHandler(
	settingsService *appOrganization.OrganizationSettingsService,
	memberService *appOrganization.MemberService,
	presenter *response.Presenter,
) *SettingsHandler {
	return &SettingsHandler{
		settingsService: settingsService,
		memberService:   memberService,
		presenter:       presenter,
	}
}

// GetSettings handles GET /v1/organizations/:id/settings.
// @Summary      Get organization settings
// @Description  Returns organization-level settings
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.OrganizationSettingsResult  "organization settings"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/settings [get]
func (h *SettingsHandler) GetSettings(c *gin.Context) {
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

	// Check membership and permissions.
	if err := h.memberService.CheckCanManageOrganization(c.Request.Context(), user.ID, orgID); err != nil {
		h.presenter.Forbidden(c, "access denied")
		return
	}

	settings, err := h.settingsService.GetOrCreateSettings(c.Request.Context(), orgID)
	if err != nil {
		if errors.Is(err, organization.ErrNotFound) {
			h.presenter.NotFound(c, "organization not found")
			return
		}
		h.presenter.InternalError(c, "failed to get settings")
		return
	}

	h.presenter.OK(c, settings)
}

// GetPreferences handles GET /v1/organizations/:id/preferences.
// @Summary      Get organization preference defaults
// @Description  Returns the organisation's explicit preference values as a flat map — only what it has set, never system defaults. Readable by any member (they inherit these), unlike the full settings which are admin-only.
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.OrganizationPreferencesResult  "organization preference defaults"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "not a member"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/preferences [get]
func (h *SettingsHandler) GetPreferences(c *gin.Context) {
	orgID, ok := authorizeOrgMember(c, h.memberService, h.presenter)
	if !ok {
		return
	}

	h.respondWithPreferences(c, orgID)
}

// UpdatePreferences handles PATCH /v1/organizations/:id/preferences.
// @Summary      Update organization preference defaults
// @Description  Upserts each key in a flat map. A null or empty-string value clears the option so the next tier applies. Every key is validated against the same schema the user-preference endpoint uses; an unknown key is 400.
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id    path  string  true  "organization ID"
// @Param        body  body  openapi.OrganizationPreferencesUpdateRequest  true  "preference updates"
// @Success      200  {object}  openapi.OrganizationPreferencesResult  "updated preference defaults"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required / invalid preference"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/preferences [patch]
func (h *SettingsHandler) UpdatePreferences(c *gin.Context) {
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

	// A change reaches every member, so write is admin-only even though read is not.
	if err := h.memberService.CheckCanManageOrganization(c.Request.Context(), user.ID, orgID); err != nil {
		h.presenter.Forbidden(c, "access denied")
		return
	}

	var req openapi.OrganizationPreferencesUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request body")
		return
	}

	updates := req.Preferences
	if updates == nil {
		updates = map[string]any{}
	}

	changes, err := h.settingsService.UpdatePreferenceOptions(c.Request.Context(), orgID, user.ID, updates)
	if err != nil {
		if errors.Is(err, auth.ErrValidationError) {
			h.presenter.BadRequest(c, "invalid preference value")
			return
		}
		h.presenter.InternalError(c, "failed to update preferences")
		return
	}

	h.auditPreferenceChanges(c, user.ID, orgID, changes)

	// Enforcement is changed separately from the value, so an administrator can
	// edit a locked setting without the edit silently unlocking it.
	if !h.applyEnforcement(c, orgID, user.ID, req.EnforcedKeys, true) {
		return
	}
	if !h.applyEnforcement(c, orgID, user.ID, req.UnenforcedKeys, false) {
		return
	}

	h.respondWithPreferences(c, orgID)
}

// respondWithPreferences writes the organisation tier in the shape both
// endpoints return: the values it has set, plus the keys it has made binding.
func (h *SettingsHandler) respondWithPreferences(c *gin.Context, orgID string) {
	preferences, err := h.settingsService.GetPreferenceOptions(c.Request.Context(), orgID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get preferences")
		return
	}

	enforced, err := h.settingsService.GetEnforcedPreferenceKeys(c.Request.Context(), orgID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get preferences")
		return
	}

	if enforced == nil {
		enforced = []string{}
	}

	h.presenter.OK(c, openapi.OrganizationPreferencesResult{Preferences: preferences, Enforced: enforced})
}

// applyEnforcement sets or clears the enforced flag on the given keys and audits
// each change. It reports whether the caller may continue; when it answers the
// request with an error it returns false, so a partial result is never written.
func (h *SettingsHandler) applyEnforcement(c *gin.Context, orgID, actorID string, keys []string, enforced bool) bool {
	if len(keys) == 0 {
		return true
	}

	if err := h.settingsService.SetEnforcedPreferences(c.Request.Context(), orgID, keys, enforced); err != nil {
		if errors.Is(err, auth.ErrValidationError) {
			h.presenter.BadRequest(c, err.Error())
		} else {
			h.presenter.InternalError(c, "failed to update preferences")
		}

		return false
	}

	state := "enforced"
	if !enforced {
		state = "default"
	}

	for _, key := range keys {
		h.presenter.AdminAction(c, actorID, "org_preference_enforcement_changed", "organization", orgID, map[string]string{
			"key":       key,
			"new_value": state,
		})
	}

	return true
}

// auditPreferenceChanges writes one activity entry per changed option, so the
// trail names what actually moved rather than a single opaque "settings changed".
func (h *SettingsHandler) auditPreferenceChanges(c *gin.Context, actorID, orgID string, changes map[string]appOrganization.OptionChange) {
	for key, change := range changes {
		oldValue := formatAuditValue(change.Old, change.HadOld)
		newValue := formatAuditValue(change.New, change.IsSet)

		h.presenter.AdminAction(c, actorID, "org_preference_changed", "organization", orgID, map[string]string{
			"key":       key,
			"old_value": oldValue,
			"new_value": newValue,
		})
	}
}

// formatAuditValue renders a preference value for the activity log. present is
// false when the key had no value at that tier, which is different from an empty
// string and is what "inherit" looks like in the trail.
func formatAuditValue(value any, present bool) string {
	if !present {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(encoded)
	}
}

// authorizeOrgMember resolves the organisation id and requires the caller to be
// a member of it. Read is wider than write, so this is the guard for every GET in
// this package; the caller is answered and ok is false when it fails.
//
// It is shared rather than a method on one handler because the settings and
// policy handlers must refuse in exactly the same way — two copies would drift,
// and a guard that drifts is a guard that eventually lets someone in.
func authorizeOrgMember(c *gin.Context, memberService *appOrganization.MemberService, presenter *response.Presenter) (string, bool) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		presenter.Unauthorized(c, "authentication required")
		return "", false
	}

	orgID := c.Param("id")
	if orgID == "" {
		presenter.BadRequest(c, "organization id is required")
		return "", false
	}

	if err := memberService.CheckMembership(c.Request.Context(), user.ID, orgID); err != nil {
		presenter.Forbidden(c, "not a member of this organization")
		return "", false
	}

	return orgID, true
}

// UpdateSettings handles PATCH /v1/organizations/:id/settings.
// @Summary      Update organization settings
// @Description  Updates organization-level settings
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id    path  string  true  "organization ID"
// @Param        body  body  openapi.UpdateOrganizationSettingsRequest  true  "settings updates"
// @Success      200  {object}  openapi.OrganizationSettingsResult  "updated organization settings"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required / invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "settings not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/settings [patch]
func (h *SettingsHandler) UpdateSettings(c *gin.Context) {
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

	// Check membership and permissions.
	if err := h.memberService.CheckCanManageOrganization(c.Request.Context(), user.ID, orgID); err != nil {
		h.presenter.Forbidden(c, "access denied")
		return
	}

	var req organization.UpdateOrganizationSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request body")
		return
	}

	// Capture the current values first: the update mutates the row in place, and this
	// endpoint is what the organisation Preferences tab saves through. Without this the
	// change reached the database but never appeared in the organisation activity log
	// (only the /preferences option endpoint recorded org_preference_changed).
	var before organization.OrganizationSettings
	if current, err := h.settingsService.GetOrCreateSettings(c.Request.Context(), orgID); err == nil && current != nil {
		before = *current
	}

	settings, err := h.settingsService.UpdateSettings(c.Request.Context(), orgID, &req)
	if err != nil {
		if errors.Is(err, organization.ErrSettingsNotFound) {
			h.presenter.NotFound(c, "settings not found")
			return
		}
		if errors.Is(err, organization.ErrInvalidThreshold) {
			h.presenter.BadRequest(c, err.Error())
			return
		}
		if errors.Is(err, organization.ErrInvalidTheme) {
			h.presenter.BadRequest(c, "invalid theme")
			return
		}
		if errors.Is(err, organization.ErrInvalidWeekStart) {
			h.presenter.BadRequest(c, "invalid week start")
			return
		}
		h.presenter.InternalError(c, "failed to update settings")
		return
	}

	for _, change := range settingsPreferenceChanges(&before, settings) {
		h.presenter.AdminAction(c, user.ID, "org_preference_changed", "organization", orgID, map[string]string{
			"key":       change.Key,
			"old_value": change.Old,
			"new_value": change.New,
		})
	}

	h.presenter.OK(c, settings)
}

// preferenceChange is one organisation preference that the settings endpoint
// changed. Keys match the names the preferences API and the activity log use.
type preferenceChange struct {
	Key string
	Old string
	New string
}

// settingsPreferenceChanges reports the presentation preferences that differ
// between two settings snapshots. Only real changes are reported, so saving the
// form without touching a field does not fill the activity log.
func settingsPreferenceChanges(before, after *organization.OrganizationSettings) []preferenceChange {
	if before == nil || after == nil {
		return nil
	}

	candidates := []preferenceChange{
		{Key: "theme", Old: before.Theme, New: after.Theme},
		{Key: "timezone", Old: before.Timezone, New: after.Timezone},
		{Key: "date_format", Old: before.DateFormat, New: after.DateFormat},
		{Key: "week_start", Old: before.WeekStart, New: after.WeekStart},
	}

	changes := make([]preferenceChange, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Old != candidate.New {
			changes = append(changes, candidate)
		}
	}

	return changes
}

// GetThresholds handles GET /v1/organizations/:id/settings/thresholds.
// @Summary      Get organization thresholds
// @Description  Returns organization-level alert thresholds
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.ThresholdsResult  "thresholds"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/settings/thresholds [get]
func (h *SettingsHandler) GetThresholds(c *gin.Context) {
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

	// Check membership - anyone in org can view thresholds.
	if err := h.memberService.CheckMembership(c.Request.Context(), user.ID, orgID); err != nil {
		h.presenter.Forbidden(c, "access denied")
		return
	}

	settings, err := h.settingsService.GetOrCreateSettings(c.Request.Context(), orgID)
	if err != nil {
		if errors.Is(err, organization.ErrNotFound) {
			h.presenter.NotFound(c, "organization not found")
			return
		}
		h.presenter.InternalError(c, "failed to get thresholds")
		return
	}

	h.presenter.OK(c, openapi.ThresholdsResult{
		Thresholds: orgThresholdsToOpenAPI(settings.DefaultThresholds),
	})
}

// UpdateThresholds handles PATCH /v1/organizations/:id/settings/thresholds.
// @Summary      Update organization thresholds
// @Description  Updates organization-level alert thresholds
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id    path  string  true  "organization ID"
// @Param        body  body  openapi.ThresholdUpdateRequest  true  "threshold updates"
// @Success      200  {object}  openapi.ThresholdsResult  "updated thresholds"
// @Failure      400  {object}  openapi.ErrorResponse  "org id required / invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/settings/thresholds [patch]
func (h *SettingsHandler) UpdateThresholds(c *gin.Context) {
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

	// Check membership and permissions.
	if err := h.memberService.CheckCanManageOrganization(c.Request.Context(), user.ID, orgID); err != nil {
		h.presenter.Forbidden(c, "access denied")
		return
	}

	var req organization.UpdateThresholdsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request body")
		return
	}

	settings, err := h.settingsService.UpdateThresholds(c.Request.Context(), orgID, &req)
	if err != nil {
		if errors.Is(err, organization.ErrSettingsNotFound) {
			h.presenter.NotFound(c, "settings not found")
			return
		}
		if errors.Is(err, organization.ErrInvalidThreshold) {
			h.presenter.BadRequest(c, err.Error())
			return
		}
		h.presenter.InternalError(c, "failed to update thresholds")
		return
	}

	h.presenter.OK(c, openapi.ThresholdsResult{
		Thresholds: orgThresholdsToOpenAPI(settings.DefaultThresholds),
	})
}
