// Package logshandler serves the global activity log over HTTP.
package logshandler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	activitylogs "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/logs"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// ActorLookup resolves a user id to a user, so the activity log can name a person.
//
// Rows written before the actor email was recorded carry only the id. Resolving at read time
// keeps those rows readable without a backfill, and stays correct if an address changes.
type ActorLookup interface {
	FindByID(ctx context.Context, id string) (*user.User, error)
}

// Handler serves /v1/logs.
type Handler struct {
	service   *activitylogs.ActivityService
	presenter *response.Presenter
	actors    ActorLookup
}

// NewHandler builds the handler.
func NewHandler(service *activitylogs.ActivityService, presenter *response.Presenter) *Handler {
	return &Handler{service: service, presenter: presenter}
}

// WithActorLookup attaches the resolver used to name an actor when a row carries no email.
func (h *Handler) WithActorLookup(lookup ActorLookup) *Handler {
	h.actors = lookup

	return h
}

type entryJSON struct {
	Metadata map[string]string `json:"metadata,omitempty"`
	ID       string            `json:"id"`
	Action   string            `json:"action"`
	// Message is the human-readable sentence, so a client shows "Deleted user jane" rather
	// than "admin_action". The action stays for filtering.
	Message      string `json:"message,omitempty"`
	Result       string `json:"result"`
	Actor        string `json:"actor,omitempty"`
	ActorType    string `json:"actor_type,omitempty"`
	UserID       string `json:"user_id,omitempty"`
	OrgID        string `json:"org_id,omitempty"`
	ResourceType string `json:"resource_type,omitempty"`
	ResourceID   string `json:"resource_id,omitempty"`
	IPAddress    string `json:"ip_address,omitempty"`
	UserAgent    string `json:"user_agent,omitempty"`
	TraceID      string `json:"trace_id,omitempty"`
	// RiskTier classifies how dangerous the audited operation was, when the writer set it
	// (command execution and other high-risk paths). Empty means "not classified".
	RiskTier string `json:"risk_tier,omitempty"`
	// OldValue/NewValue are the before/after state of a mutated resource, JSON-encoded.
	// They are what makes an entry an explanation rather than a note.
	OldValue  string `json:"old_value,omitempty"`
	NewValue  string `json:"new_value,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

type listJSON struct {
	Scope      string      `json:"scope"`
	Entries    []entryJSON `json:"entries"`
	NextBefore int64       `json:"next_before,omitempty"`
	HasMore    bool        `json:"has_more"`
}

type facetJSON struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type facetsJSON struct {
	Scope   string      `json:"scope"`
	Actions []facetJSON `json:"actions"`
	Results []facetJSON `json:"results"`
}

func toEntryJSON(e audit.Entry) entryJSON {
	actor := e.ActorEmail
	if actor == "" {
		actor = e.UserID
	}

	return entryJSON{
		ID:           e.ID,
		CreatedAt:    e.CreatedAt.UnixMilli(),
		Action:       string(e.Action),
		Message:      e.Message,
		Result:       string(e.Result),
		Actor:        actor,
		ActorType:    e.ActorType,
		UserID:       e.UserID,
		OrgID:        e.OrgID,
		ResourceType: e.ResourceType,
		ResourceID:   e.ResourceID,
		IPAddress:    e.IPAddress,
		UserAgent:    e.UserAgent,
		TraceID:      e.TraceID,
		RiskTier:     e.RiskTier,
		OldValue:     e.OldValue,
		NewValue:     e.NewValue,
		Metadata:     e.Metadata,
	}
}

// scopeFor resolves the requested scope.
//
// Authorisation already happened at the route, per scope: personal needs any member,
// organization needs audit.read in the org, instance needs audit.read.instance. What is left
// is a data question — which slice to read. Personal filters by the caller, organization by
// the org context, instance to deployment-level admin actions. An org scope with no org is a
// bad request, not a permission problem, because the caller simply has no org to scope to.
func (h *Handler) scopeFor(c *gin.Context) (activitylogs.Scope, bool) {
	switch strings.TrimSpace(c.Query("scope")) {
	case "", string(activitylogs.ScopePersonal):
		return activitylogs.ScopePersonal, true
	case string(activitylogs.ScopeInstance):
		return activitylogs.ScopeInstance, true
	case string(activitylogs.ScopeOrganization):
		if middleware.GetOrganizationID(c) == "" {
			h.presenter.BadRequest(c, "organization scope needs an organization context")

			return "", false
		}

		return activitylogs.ScopeOrganization, true
	default:
		h.presenter.BadRequest(c, "scope must be personal, organization or instance")

		return "", false
	}
}

// request builds the service request from the query string and the caller.
func request(c *gin.Context) activitylogs.ListRequest {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", ""))
	before, _ := strconv.ParseInt(c.DefaultQuery("before", ""), 10, 64)

	var userID string
	if user := middleware.GetUserFromContext(c); user != nil {
		userID = user.ID
	}

	return activitylogs.ListRequest{
		OrgID:  middleware.GetOrganizationID(c),
		UserID: userID,
		Limit:  limit,
		Before: before,
		Action: c.Query("action"),
		Result: c.Query("result"),
		Search: c.Query("search"),
	}
}

// window reads the optional from/to bounds, in epoch-millis.
//
// Both are optional and independent: a histogram with only `from` covers from that instant to
// now, which is what a relative range picker sends. An unparsable value is ignored rather
// than rejected, because a bad range should degrade to "the whole log", not fail the read.
func window(c *gin.Context) (time.Time, time.Time) {
	var from, to time.Time

	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		if ms, err := strconv.ParseInt(raw, 10, 64); err == nil && ms > 0 {
			from = time.UnixMilli(ms)
		}
	}

	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		if ms, err := strconv.ParseInt(raw, 10, 64); err == nil && ms > 0 {
			to = time.UnixMilli(ms)
		}
	}

	return from, to
}

// volumeJSON is the histogram wire shape.
type volumeJSON struct {
	Scope   string             `json:"scope"`
	By      string             `json:"by"`
	Series  []string           `json:"series"`
	Buckets []volumeBucketJSON `json:"buckets"`
	Bucket  int64              `json:"bucket_ms"`
	Max     int                `json:"max"`
	Total   int                `json:"total"`
}

type volumeBucketJSON struct {
	Counts map[string]int `json:"counts"`
	Start  int64          `json:"start"`
	End    int64          `json:"end"`
	Total  int            `json:"total"`
}

// List handles GET /v1/logs.
// @Summary      List activity log entries
// @Description  Instance admin only. Returns the caller's own activity (scope=personal) or their current organisation's (scope=organization, needs an org context).
// @Tags         logs
// @Produce      json
// @Param        scope   query  string  false  "personal (default) or organization"
// @Param        limit   query  int     false  "page size, max 200"
// @Param        before  query  int     false  "cursor: return rows older than this epoch-millis"
// @Param        action  query  string  false  "filter by action"
// @Param        result  query  string  false  "filter by result"
// @Param        search  query  string  false  "match action, resource, trace or actor"
// @Success      200  {object}  logshandler.listJSON  "entries"
// @Failure      400  {object}  openapi.ErrorResponse  "bad scope or missing org context"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "instance admin required"
// @Router       /logs [get]
func (h *Handler) List(c *gin.Context) {
	scope, ok := h.scopeFor(c)
	if !ok {
		return
	}

	page, err := h.service.List(c.Request.Context(), scope, request(c))
	if err != nil {
		h.writeError(c, err)

		return
	}

	out := make([]entryJSON, len(page.Entries))
	resolved := map[string]string{}
	for i, e := range page.Entries {
		out[i] = toEntryJSON(e)
		out[i].Actor = h.actorFor(c, e, resolved)
	}

	c.JSON(http.StatusOK, listJSON{
		Entries:    out,
		NextBefore: page.NextBefore,
		HasMore:    page.HasMore,
		Scope:      string(scope),
	})
}

// actorFor names the person behind an entry.
//
// The stored email wins when present. Older rows carry only the id, so the id is resolved
// through the lookup, cached per request: a page of 50 rows by one person costs one query,
// not fifty.
func (h *Handler) actorFor(c *gin.Context, e audit.Entry, cache map[string]string) string {
	if e.ActorEmail != "" {
		return e.ActorEmail
	}

	if e.UserID == "" {
		return ""
	}

	if cached, ok := cache[e.UserID]; ok {
		return cached
	}

	name := e.UserID

	if h.actors != nil {
		if u, err := h.actors.FindByID(c.Request.Context(), e.UserID); err == nil && u != nil && u.Email != "" {
			name = u.Email
		}
	}

	cache[e.UserID] = name

	return name
}

// Facets handles GET /v1/logs/facets.
// @Summary      Activity log facet counts
// @Description  Instance admin only. Action and result counts for the same scope and window as the list, so the filter rail cannot disagree with the table.
// @Tags         logs
// @Produce      json
// @Param        scope  query  string  false  "personal (default) or organization"
// @Success      200  {object}  logshandler.facetsJSON  "counts"
// @Failure      400  {object}  openapi.ErrorResponse  "bad scope or missing org context"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "instance admin required"
// @Router       /logs/facets [get]
func (h *Handler) Facets(c *gin.Context) {
	scope, ok := h.scopeFor(c)
	if !ok {
		return
	}

	facets, err := h.service.Facets(c.Request.Context(), scope, request(c))
	if err != nil {
		h.writeError(c, err)

		return
	}

	c.JSON(http.StatusOK, facetsJSON{
		Actions: toFacetsJSON(facets.Actions),
		Results: toFacetsJSON(facets.Results),
		Scope:   string(scope),
	})
}

func toFacetsJSON(in []audit.FacetCount) []facetJSON {
	out := make([]facetJSON, len(in))
	for i, f := range in {
		out[i] = facetJSON{Value: f.Value, Count: f.Count}
	}

	return out
}

// Volume handles GET /v1/logs/volume.
// @Summary      Activity volume histogram
// @Description  Instance admin only. Buckets the log into a time histogram, split by one dimension (result, action, actor or resource_type). Covers the whole window, not one page.
// @Tags         logs
// @Produce      json
// @Param        scope   query  string  false  "personal (default) or organization"
// @Param        by      query  string  false  "result (default), action, actor or resource_type"
// @Param        from    query  int     false  "window start, epoch-millis"
// @Param        to      query  int     false  "window end, epoch-millis"
// @Param        bucket  query  int     false  "bucket width in ms; omit to size to the window"
// @Param        action  query  string  false  "filter by action"
// @Param        result  query  string  false  "filter by result"
// @Param        search  query  string  false  "match action, resource, trace or actor"
// @Success      200  {object}  logshandler.volumeJSON  "histogram"
// @Failure      400  {object}  openapi.ErrorResponse  "bad scope, dimension or missing org context"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "instance admin required"
// @Router       /logs/volume [get]
func (h *Handler) Volume(c *gin.Context) {
	scope, ok := h.scopeFor(c)
	if !ok {
		return
	}

	from, to := window(c)
	bucketMS, _ := strconv.ParseInt(c.DefaultQuery("bucket", ""), 10, 64)

	// The window is applied to the volume request only. The list endpoint is cursor-paged and
	// has no window, so a stray from/to must not silently narrow it.
	req := activitylogs.VolumeRequest{ListRequest: request(c), By: c.Query("by"), BucketMS: bucketMS}
	req.StartTime = from
	req.EndTime = to

	volume, err := h.service.Volume(c.Request.Context(), scope, req)
	if err != nil {
		h.writeVolumeError(c, err)

		return
	}

	buckets := make([]volumeBucketJSON, len(volume.Buckets))
	for i, b := range volume.Buckets {
		buckets[i] = volumeBucketJSON{Start: b.Start, End: b.End, Counts: b.Counts, Total: b.Total}
	}

	c.JSON(http.StatusOK, volumeJSON{
		Scope:   string(scope),
		By:      byOrDefault(c.Query("by")),
		Bucket:  bucketWidth(volume, bucketMS),
		Series:  volume.Series,
		Buckets: buckets,
		Max:     volume.Max,
		Total:   volume.Total,
	})
}

// writeVolumeError maps a volume failure to a status.
func (h *Handler) writeVolumeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, activitylogs.ErrUnknownVolumeDimension):
		h.presenter.BadRequest(c, err.Error())
	case errors.Is(err, activitylogs.ErrScopeRequiresOrg):
		h.presenter.BadRequest(c, err.Error())
	default:
		h.presenter.InternalError(c, "could not read the activity volume")
	}
}

// byOrDefault names the dimension actually used, so a client can label its legend.
func byOrDefault(by string) string {
	if by == "" {
		return string(audit.VolumeByResult)
	}

	return by
}

// bucketWidth reports the width the aggregation used.
func bucketWidth(v *audit.Volume, requested int64) int64 {
	if requested > 0 {
		return requested
	}
	if len(v.Buckets) > 0 {
		return v.Buckets[0].End - v.Buckets[0].Start
	}

	return 0
}

func (h *Handler) writeError(c *gin.Context, err error) {
	if err == activitylogs.ErrScopeRequiresOrg {
		h.presenter.BadRequest(c, err.Error())

		return
	}

	h.presenter.InternalError(c, "could not read the activity log")
}
