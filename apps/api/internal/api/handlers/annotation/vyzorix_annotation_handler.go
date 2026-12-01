// Package annotation provides HTTP handlers for org-scoped annotations.
package annotation

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appannotation "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/annotation"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/annotation"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

func int64Ptr(v int64) *int64 { return &v }

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.Annotation
	_ openapi.AnnotationRequest
	_ openapi.AnnotationListResult
	_ openapi.DeletedResult
	_ openapi.ErrorResponse
)

// Handler processes annotation CRUD requests.
type Handler struct {
	service *appannotation.Service
	audit   *audit.Logger
}

// NewHandler creates a new annotation Handler.
// NewHandler creates a new annotation Handler. auditLogger may be nil.
func NewHandler(service *appannotation.Service, auditLogger *audit.Logger) *Handler {
	return &Handler{service: service, audit: auditLogger}
}

// Service returns the underlying application service (GraphQL wiring).
func (h *Handler) Service() *appannotation.Service { return h.service }

type annotationRequest struct {
	Title     string   `json:"title"`
	Text      string   `json:"text"`
	Source    string   `json:"source"`
	StartTime string   `json:"start_time"`
	EndTime   string   `json:"end_time"`
	Tags      []string `json:"tags"`
}

func (r *annotationRequest) toInput(orgID string) *appannotation.AnnotationInput {
	in := &appannotation.AnnotationInput{
		OrgID:  orgID,
		Title:  r.Title,
		Text:   r.Text,
		Tags:   r.Tags,
		Source: r.Source,
	}
	if t, err := time.Parse(time.RFC3339, r.StartTime); err == nil {
		in.StartTime = t
	}
	if r.EndTime != "" {
		if t, err := time.Parse(time.RFC3339, r.EndTime); err == nil {
			in.EndTime = &t
		}
	}
	return in
}

func annotationJSON(a *annotation.Annotation) openapi.Annotation {
	out := openapi.Annotation{
		ID:        a.ID,
		OrgID:     a.OrgID,
		Title:     a.Title,
		Text:      a.Text,
		Tags:      a.Tags,
		Source:    a.Source,
		CreatedAt: a.CreatedAt.UnixMilli(),
	}
	if !a.StartTime.IsZero() {
		out.StartTime = a.StartTime.UnixMilli()
	}
	if a.EndTime != nil {
		out.EndTime = int64Ptr(a.EndTime.UnixMilli())
	}
	return out
}

// List handles GET /v1/annotations.
// @Summary      List annotations
// @Description  Returns org-scoped annotations, optionally filtered by tag and time range
// @Tags         annotations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        tag                 query   string  false  "filter by tag"
// @Param        limit               query   int     false  "result limit (default 200)"
// @Param        start_time          query   string  false  "RFC3339 lower bound"
// @Param        end_time            query   string  false  "RFC3339 upper bound"
// @Success      200  {object}  openapi.AnnotationListResult  "annotations"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /annotations [get]
func (h *Handler) List(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	f := &annotation.Filter{OrgID: orgID, Limit: 200}
	if tag := c.Query("tag"); tag != "" {
		f.Tag = tag
	}
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = n
		}
	}
	if v := c.Query("start_time"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.StartTime = t
		}
	}
	if v := c.Query("end_time"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.EndTime = t
		}
	}

	items, err := h.service.List(c.Request.Context(), f)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list annotations"))
		return
	}
	result := make([]openapi.Annotation, 0, len(items))
	for _, a := range items {
		result = append(result, annotationJSON(a))
	}
	c.JSON(http.StatusOK, openapi.AnnotationListResult{
		Annotations: result,
	})
}

// Create handles POST /v1/annotations.
// @Summary      Create annotation
// @Description  Creates a new org-scoped annotation
// @Tags         annotations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.AnnotationRequest  true  "annotation definition"
// @Success      201  {object}  openapi.Annotation  "created annotation"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /annotations [post]
func (h *Handler) Create(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req annotationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	a, err := h.service.Create(c.Request.Context(), req.toInput(orgID))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAnnotationCreated, "annotation", a.ID,
		"Created annotation "+a.ID, nil)
	c.JSON(http.StatusCreated, annotationJSON(a))
}

// Get handles GET /v1/annotations/:id.
// @Summary      Get annotation
// @Description  Returns one annotation by ID
// @Tags         annotations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "annotation ID"
// @Success      200  {object}  openapi.Annotation  "annotation"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /annotations/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	a, err := h.service.Get(c.Request.Context(), orgID, c.Param("id"))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, annotationJSON(a))
}

// Update handles PATCH /v1/annotations/:id.
// @Summary      Update annotation
// @Description  Replaces an annotation's mutable fields
// @Tags         annotations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "annotation ID"
// @Param        body  body  openapi.AnnotationRequest  true  "annotation definition"
// @Success      200  {object}  openapi.Annotation  "updated annotation"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input / not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /annotations/{id} [patch]
func (h *Handler) Update(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req annotationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	a, err := h.service.Update(c.Request.Context(), orgID, c.Param("id"), req.toInput(orgID))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAnnotationUpdated, "annotation", a.ID,
		"Updated annotation "+a.ID, nil)
	c.JSON(http.StatusOK, annotationJSON(a))
}

// Delete handles DELETE /v1/annotations/:id.
// @Summary      Delete annotation
// @Description  Removes an annotation
// @Tags         annotations
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "annotation ID"
// @Success      200  {object}  openapi.DeletedResult  "deleted confirmation"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /annotations/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.Delete(c.Request.Context(), orgID, c.Param("id")); err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAnnotationDeleted, "annotation", c.Param("id"),
		"Deleted annotation "+c.Param("id"), nil)
	c.JSON(http.StatusOK, openapi.DeletedResult{Deleted: true})
}

func (h *Handler) writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appannotation.ErrAnnotationNotFound):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "annotation not found"))
	case errors.Is(err, appannotation.ErrInvalidAnnotation):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
	default:
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "annotation operation failed"))
	}
}
