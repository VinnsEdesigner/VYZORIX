package api

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

const (
	accessAuditDefaultLimit = 50
	accessAuditMaxLimit     = 200
	accessAuditMaxExport    = 10000
	accessAuditDefaultRange = 30 * 24 * time.Hour
)

var errInvalidAuditQuery = errors.New("invalid audit query")

// accessAuditHandler handles GET /v1/organizations/:id/audit.
// @Summary      List organization access audit
// @Description  Returns access-change audit entries for the organization, newest first.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id        path   string  true   "organization ID"
// @Param        page      query  int     false  "page number"
// @Param        limit     query  int     false  "page size (max 200)"
// @Param        action    query  string  false  "access action"
// @Param        actor_id  query  string  false  "actor user ID"
// @Param        result    query  string  false  "success, failure, blocked or pending"
// @Param        from      query  int     false  "start time, epoch millis"
// @Param        to        query  int     false  "end time, epoch millis"
// @Param        q         query  string  false  "actor email or resource ID search"
// @Success      200  {object}  openapi.AccessAuditListResult  "audit entries"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid query"
// @Failure      403  {object}  openapi.ErrorResponse  "organization mismatch"
// @Failure      503  {object}  openapi.ErrorResponse  "audit store is not configured"
// @Router       /organizations/{id}/audit [get]
func (s *Server) accessAuditHandler(c *gin.Context) {
	orgID, ok := s.accessAuditOrg(c)
	if !ok {
		return
	}
	if s.AuditLogger == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "audit store is not configured")
		return
	}

	query, page, limit, err := parseAccessAuditQuery(c)
	if err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, err.Error())
		return
	}
	query.OrgID = orgID
	query.Limit = limit
	query.Offset = (page - 1) * limit

	entries, err := s.AuditLogger.List(c.Request.Context(), query)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read audit entries")
		return
	}
	total, err := s.AuditLogger.Count(c.Request.Context(), query)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to count audit entries")
		return
	}

	out := make([]openapi.AccessAuditEntry, 0, len(entries))
	for i := range entries {
		entry := &entries[i]
		out = append(out, openapi.AccessAuditEntry{
			ID:           entry.ID,
			Message:      entry.Message,
			CreatedAt:    entry.CreatedAt.UnixMilli(),
			ActorID:      entry.UserID,
			ActorEmail:   entry.ActorEmail,
			ActorType:    entry.ActorType,
			Action:       string(entry.Action),
			ResourceType: entry.ResourceType,
			ResourceID:   entry.ResourceID,
			Result:       string(entry.Result),
			IPAddress:    entry.IPAddress,
			OldValue:     entry.OldValue,
			NewValue:     entry.NewValue,
			Metadata:     entry.Metadata,
		})
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	c.JSON(http.StatusOK, openapi.AccessAuditListResult{
		Entries:    out,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	})
}

// accessAuditExportHandler handles GET /v1/organizations/:id/audit/export.
// @Summary      Export organization access audit
// @Description  Exports the filtered access audit as CSV.
// @Tags         permissions
// @Produce      text/csv
// @Param        id        path   string  true   "organization ID"
// @Param        action    query  string  false  "access action"
// @Param        actor_id  query  string  false  "actor user ID"
// @Param        result    query  string  false  "success, failure, blocked or pending"
// @Param        from      query  int     false  "start time, epoch millis"
// @Param        to        query  int     false  "end time, epoch millis"
// @Param        q         query  string  false  "actor email or resource ID search"
// @Success      200  {string}  string  "CSV export"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid query or too many rows"
// @Failure      403  {object}  openapi.ErrorResponse  "organization mismatch"
// @Failure      503  {object}  openapi.ErrorResponse  "audit store is not configured"
// @Router       /organizations/{id}/audit/export [get]
func (s *Server) accessAuditExportHandler(c *gin.Context) {
	orgID, ok := s.accessAuditOrg(c)
	if !ok {
		return
	}
	if s.AuditLogger == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "audit store is not configured")
		return
	}

	query, _, _, err := parseAccessAuditQuery(c)
	if err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, err.Error())
		return
	}
	query.OrgID = orgID
	query.Limit = 1000

	total, err := s.AuditLogger.Count(c.Request.Context(), query)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to count audit entries")
		return
	}
	if total > accessAuditMaxExport {
		responses.RespondStructured(c, http.StatusBadRequest,
			fmt.Sprintf("audit export is limited to %d rows; narrow the date range", accessAuditMaxExport))
		return
	}

	entries := make([]audit.Entry, 0, total)
	for offset := 0; offset < total; offset += query.Limit {
		query.Offset = offset
		batch, err := s.AuditLogger.List(c.Request.Context(), query)
		if err != nil {
			responses.RespondStructured(c, http.StatusInternalServerError, "failed to read audit entries")
			return
		}
		entries = append(entries, batch...)
		if len(batch) == 0 {
			break
		}
	}

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="vyzorix-access-audit-%s-%s.csv"`,
		safeFilename(orgID), time.Now().UTC().Format("2006-01-02")))

	writer := csv.NewWriter(c.Writer)
	_ = writer.Write([]string{
		"when", "actor_email", "actor_id", "actor_type", "action", "resource_type",
		"resource_id", "result", "ip_address", "old_value", "new_value", "metadata_json",
	})
	for i := range entries {
		entry := &entries[i]
		metadataJSON := ""
		if len(entry.Metadata) > 0 {
			if encoded, err := json.Marshal(entry.Metadata); err == nil {
				metadataJSON = string(encoded)
			}
		}
		_ = writer.Write([]string{
			csvCell(entry.CreatedAt.UTC().Format(time.RFC3339)),
			csvCell(entry.ActorEmail),
			csvCell(entry.UserID),
			csvCell(entry.ActorType),
			csvCell(string(entry.Action)),
			csvCell(entry.ResourceType),
			csvCell(entry.ResourceID),
			csvCell(string(entry.Result)),
			csvCell(entry.IPAddress),
			csvCell(entry.OldValue),
			csvCell(entry.NewValue),
			csvCell(metadataJSON),
		})
	}
	writer.Flush()
}

func (s *Server) accessAuditOrg(c *gin.Context) (string, bool) {
	orgID := c.Param("id")
	if orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id is required")
		return "", false
	}
	if resolved := middleware.GetOrganizationID(c); resolved != "" && resolved != orgID {
		responses.RespondStructured(c, http.StatusForbidden, "organization does not match the authenticated credential")
		return "", false
	}
	return orgID, true
}

func parseAccessAuditQuery(c *gin.Context) (audit.Query, int, int, error) {
	var query audit.Query

	page, err := parseNonNegativeInt(c.Query("page"), 1)
	if err != nil || page < 1 {
		return query, 0, 0, fmt.Errorf("%w: page must be a positive integer", errInvalidAuditQuery)
	}
	limit, err := parseNonNegativeInt(c.Query("limit"), accessAuditDefaultLimit)
	if err != nil {
		return query, 0, 0, fmt.Errorf("%w: limit must be an integer", errInvalidAuditQuery)
	}
	if limit < 1 {
		return query, 0, 0, fmt.Errorf("%w: limit must be positive", errInvalidAuditQuery)
	}
	if limit > accessAuditMaxLimit {
		limit = accessAuditMaxLimit
	}

	action := strings.TrimSpace(c.Query("action"))
	if action != "" && !audit.IsAccessAction(action) {
		return query, 0, 0, fmt.Errorf("%w: unknown audit action", errInvalidAuditQuery)
	}
	query.Action = audit.Action(action)

	result := strings.TrimSpace(c.Query("result"))
	switch audit.Result(result) {
	case "", audit.ResultSuccess, audit.ResultFailure, audit.ResultBlocked, audit.ResultPending:
		query.Result = audit.Result(result)
	default:
		return query, 0, 0, fmt.Errorf("%w: unknown audit result", errInvalidAuditQuery)
	}

	from, err := parseEpochMillis(c.Query("from"))
	if err != nil {
		return query, 0, 0, fmt.Errorf("%w: from must be epoch millis", errInvalidAuditQuery)
	}
	to, err := parseEpochMillis(c.Query("to"))
	if err != nil {
		return query, 0, 0, fmt.Errorf("%w: to must be epoch millis", errInvalidAuditQuery)
	}
	now := time.Now()
	if from.IsZero() && to.IsZero() {
		from = now.Add(-accessAuditDefaultRange)
		to = now
	} else if from.IsZero() {
		from = to.Add(-accessAuditDefaultRange)
	} else if to.IsZero() {
		to = now
	}
	if from.After(to) {
		return query, 0, 0, fmt.Errorf("%w: from must not be after to", errInvalidAuditQuery)
	}
	query.StartTime = from
	query.EndTime = to
	query.UserID = strings.TrimSpace(c.Query("actor_id"))
	query.Search = strings.TrimSpace(c.Query("q"))

	return query, page, limit, nil
}

func parseNonNegativeInt(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	return value, nil
}

func parseEpochMillis(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.UnixMilli(value), nil
}

func csvCell(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

func safeFilename(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "organization"
	}
	return b.String()
}
