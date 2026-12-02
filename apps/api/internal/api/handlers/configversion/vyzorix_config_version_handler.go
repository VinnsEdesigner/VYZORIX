// Package configversion provides HTTP handlers for config version history
// and restore.
package configversion

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appconfig "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/configversion"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/configversion"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.ConfigVersion
	_ openapi.ConfigVersionListResult
	_ openapi.ConfigVersionRestoreResult
	_ openapi.ErrorResponse
)

// Handler processes config version list/restore requests.
type Handler struct {
	versionSvc  *appconfig.Service
	settingsSvc *organization.OrganizationSettingsService
	audit       *audit.Logger
}

// NewHandler creates a new config version Handler.
// NewHandler creates a new config version Handler. auditLogger may be nil.
func NewHandler(versionSvc *appconfig.Service, settingsSvc *organization.OrganizationSettingsService, auditLogger *audit.Logger) *Handler {
	return &Handler{versionSvc: versionSvc, settingsSvc: settingsSvc, audit: auditLogger}
}

// Service returns the underlying versioning service (GraphQL wiring).
func (h *Handler) Service() *appconfig.Service { return h.versionSvc }

func versionJSON(v *configversion.ConfigVersion) openapi.ConfigVersion {
	return openapi.ConfigVersion{
		ID:           v.ID,
		OrgID:        v.OrgID,
		ResourceType: string(v.ResourceType),
		Version:      int(v.Version),
		Snapshot:     v.Snapshot,
		ChangedBy:    v.ChangedBy,
		CreatedAt:    v.CreatedAt.UnixMilli(),
	}
}

// List handles GET /v1/config-versions/:resource.
// @Summary      List config versions
// @Description  Returns the version history for a resource type
// @Tags         config-versions
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        resource  path  string  true  "resource type"
// @Param        limit     query int     false  "result limit (default 50)"
// @Success      200  {object}  openapi.ConfigVersionListResult  "versions"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid resource type"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /config-versions/{resource} [get]
func (h *Handler) List(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	resourceType := configversion.ResourceType(c.Param("resource"))
	if !resourceType.Valid() {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid resource type"))
		return
	}
	limit := 50
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	versions, err := h.versionSvc.List(c.Request.Context(), orgID, resourceType, limit)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list config versions"))
		return
	}
	items := make([]openapi.ConfigVersion, 0, len(versions))
	for _, v := range versions {
		items = append(items, versionJSON(v))
	}
	c.JSON(http.StatusOK, openapi.ConfigVersionListResult{
		Versions: items,
	})
}

// Get handles GET /v1/config-versions/:resource/:version.
// @Summary      Get config version
// @Description  Returns one config version snapshot by resource type and version number
// @Tags         config-versions
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        resource  path  string  true  "resource type"
// @Param        version   path  int     true  "version number"
// @Success      200  {object}  openapi.ConfigVersion  "config version"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /config-versions/{resource}/{version} [get]
func (h *Handler) Get(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	resourceType := configversion.ResourceType(c.Param("resource"))
	if !resourceType.Valid() {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid resource type"))
		return
	}
	version, err := strconv.ParseInt(c.Param("version"), 10, 64)
	if err != nil || version <= 0 {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "version must be positive integer"))
		return
	}
	v, err := h.versionSvc.Get(c.Request.Context(), orgID, resourceType, version)
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, versionJSON(v))
}

// Restore handles POST /v1/config-versions/:resource/:version/restore.
// Re-applies the version's snapshot as the live settings.
// @Summary      Restore config version
// @Description  Re-applies the version's snapshot as the live settings
// @Tags         config-versions
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        resource  path  string  true  "resource type"
// @Param        version   path  int     true  "version number"
// @Success      200  {object}  openapi.ConfigVersionRestoreResult  "restore result"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /config-versions/{resource}/{version}/restore [post]
func (h *Handler) Restore(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	resourceType := configversion.ResourceType(c.Param("resource"))
	if !resourceType.Valid() {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid resource type"))
		return
	}
	version, err := strconv.ParseInt(c.Param("version"), 10, 64)
	if err != nil || version <= 0 {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "version must be positive integer"))
		return
	}
	v, err := h.versionSvc.Get(c.Request.Context(), orgID, resourceType, version)
	if err != nil {
		h.writeServiceError(c, err)
		return
	}

	restored, err := h.settingsSvc.RestoreSettings(c.Request.Context(), orgID, v.Snapshot)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "restore failed: "+err.Error()))
		return
	}
	settingsJSON, err := json.Marshal(restored)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to encode restored settings"))
		return
	}
	var settingsMap map[string]any
	if err := json.Unmarshal(settingsJSON, &settingsMap); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to encode restored settings"))
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionConfigVersionRestored, string(resourceType),
		fmt.Sprintf("%s@%d", resourceType, version),
		fmt.Sprintf("Restored %s to version %d", resourceType, version), nil)
	c.JSON(http.StatusOK, openapi.ConfigVersionRestoreResult{
		RestoredToVersion: int(version),
		Settings:          settingsMap,
	})
}

func (h *Handler) writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appconfig.ErrVersionNotFound):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "config version not found"))
	case errors.Is(err, appconfig.ErrInvalidVersion):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
	default:
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "config version operation failed"))
	}
}
