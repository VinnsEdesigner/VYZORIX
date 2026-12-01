// Package audit provides audit logging functionality for security events.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// Action represents the type of security event being logged.
//
//nolint:gosec // G101 false positive: these are audit-action identifiers, not hardcoded credentials.
type Action string

const (
	ActionLoginSuccess           Action = "login_success"
	ActionLoginFailed            Action = "login_failed"
	ActionLogout                 Action = "logout"
	ActionRegister               Action = "register"
	ActionPasswordChange         Action = "password_change"
	ActionPasswordReset          Action = "password_reset"
	ActionEmailVerify            Action = "email_verify"
	ActionMFAEnabled             Action = "mfa_enabled"
	ActionMFADisabled            Action = "mfa_disabled"
	ActionMFALogin               Action = "mfa_login"
	ActionSessionRevoked         Action = "session_revoked"
	ActionAccountLocked          Action = "account_locked"
	ActionAccountUnlocked        Action = "account_unlocked"
	ActionCSRFFailure            Action = "csrf_failure"
	ActionSigningFailure         Action = "signing_failure"
	ActionRateLimitExceeded      Action = "rate_limit_exceeded"
	ActionAPIClientCreated       Action = "api_client_created"
	ActionAPIClientRevoked       Action = "api_client_revoked"
	ActionAPIClientSecretRotated Action = "api_client_secret_rotated" //nolint:gosec // G101 false positive: audit action identifier, not a secret
	ActionSigningKeyRotated      Action = "signing_key_rotated"
	ActionAdminAction            Action = "admin_action"
	// Updates-specific audit actions.
	ActionUpdatePushed      Action = "update_pushed"
	ActionUpdateCancelled   Action = "update_cancelled"
	ActionUpdateSyncStarted Action = "update_sync_started"
	ActionUpdateSyncFailed  Action = "update_sync_failed"
	// Settings-specific audit actions.
	ActionSettingsChanged      Action = "settings_changed"
	ActionWebhookTest          Action = "webhook_test"
	ActionWebhookSecretRotated Action = "webhook_secret_rotated"
	// MFA-specific audit actions.
	ActionMFAVerifyAttempt Action = "mfa_verify_attempt"
	ActionMFAVerifySuccess Action = "mfa_verify_success"
	ActionMFAVerifyFailed  Action = "mfa_verify_failed"
	// Service account lifecycle audit actions.
	ActionServiceAccountCreated      Action = "service_account_created"
	ActionServiceAccountUpdated      Action = "service_account_updated"
	ActionServiceAccountDeleted      Action = "service_account_deleted"
	ActionServiceAccountTokenCreated Action = "service_account_token_created"
	ActionServiceAccountTokenRotated Action = "service_account_token_rotated"
	ActionServiceAccountTokenRenamed Action = "service_account_token_renamed"
	ActionServiceAccountTokenRevoked Action = "service_account_token_revoked"
	// API key-specific audit actions.
	ActionAPIKeyCreated Action = "api_key_created"
	ActionAPIKeyUpdated Action = "api_key_updated"
	ActionAPIKeyRevoked Action = "api_key_revoked"
	ActionAPIKeyDeleted Action = "api_key_deleted"
	ActionAPIKeyRotated Action = "api_key_rotated" //nolint:gosec // G101 false positive: audit action identifier, not a secret
	ActionAPIKeyFailed  Action = "api_key_failed"
	// Command execution audit actions (Phase 2 risk/audit).
	ActionCommandExecuted Action = "command_executed"
	// Terminal session audit actions. Opening a shell is the most privileged
	// operation the platform exposes, so every session open, close and denial
	// is recorded independently of command execution.
	ActionPTYSessionOpened Action = "pty_session_opened"
	ActionPTYSessionClosed Action = "pty_session_closed"

	// Deploy audit actions. A deploy writes the signed config a device runs, so every
	// step that changes what a device will do is recorded: the deploy itself, a
	// rollback, a device reporting a version applied, a deploy credential being minted or
	// revoked, and an app secret being set or removed. The secret's VALUE is never
	// recorded — only that one was set, for which app and key.
	ActionDeploySucceeded     Action = "deploy_succeeded"
	ActionDeployFailed        Action = "deploy_failed"
	ActionDeployRolledBack    Action = "deploy_rolled_back"
	ActionDeployApplied       Action = "deploy_applied"
	ActionDeployCredentialNew Action = "deploy_credential_minted"
	ActionDeployCredentialOff Action = "deploy_credential_revoked"
	ActionDeploySecretSet     Action = "deploy_secret_set"
	ActionDeploySecretUnset   Action = "deploy_secret_unset"

	// Alerting, annotations, contact points and configuration history. These are the
	// administrative surfaces that previously wrote nothing at all, so a change to who
	// gets paged, or a restore of an older config, left no trace.
	ActionAlertRuleCreated      Action = "alert_rule_created"
	ActionAlertRuleUpdated      Action = "alert_rule_updated"
	ActionAlertRuleDeleted      Action = "alert_rule_deleted"
	ActionAnnotationCreated     Action = "annotation_created"
	ActionAnnotationUpdated     Action = "annotation_updated"
	ActionAnnotationDeleted     Action = "annotation_deleted"
	ActionContactPointCreated   Action = "contact_point_created"
	ActionContactPointUpdated   Action = "contact_point_updated"
	ActionContactPointDeleted   Action = "contact_point_deleted"
	ActionContactPointTested    Action = "contact_point_tested"
	ActionConfigVersionRestored Action = "config_version_restored"

	// GitOps provisioning. A connection holds git credentials and a repository decides
	// what a device runs, so creating, editing or deleting either is auditable.
	ActionProvisioningConnectionCreated Action = "provisioning_connection_created"
	ActionProvisioningConnectionUpdated Action = "provisioning_connection_updated"
	ActionProvisioningConnectionDeleted Action = "provisioning_connection_deleted"
	ActionProvisioningRepositoryCreated Action = "provisioning_repository_created"
	ActionProvisioningRepositoryUpdated Action = "provisioning_repository_updated"
	ActionProvisioningRepositoryDeleted Action = "provisioning_repository_deleted"
	ActionProvisioningSyncStarted       Action = "provisioning_sync_started"
	ActionProvisioningEventsDismissed   Action = "provisioning_events_dismissed"
)

// Result represents the outcome of an action.
type Result string

const (
	ResultSuccess Result = "success"
	ResultFailure Result = "failure"
	ResultBlocked Result = "blocked"
	ResultPending Result = "pending"
)

// ActorType classifies who performed an audited action.
const (
	// ActorTypeUser is a person acting through the console.
	ActorTypeUser = "user"
	// ActorTypeAPIKey is a machine acting with an API key.
	ActorTypeAPIKey = "api_key"
	// ActorTypeSystem is the platform itself, with no person behind it.
	ActorTypeSystem = "system"
)

// Entry represents a single audit log entry.
type Entry struct {
	CreatedAt time.Time         `json:"created_at"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	ID        string            `json:"id"`
	UserID    string            `json:"user_id,omitempty"`
	// OrgID is the organisation the action was taken in. Empty for actions with no org
	// context (a personal sign-in), and for rows written before the column existed — which is
	// why an org-scoped read never invents one.
	OrgID  string `json:"org_id,omitempty"`
	Action Action `json:"action"`
	// Message is the human-readable sentence for this entry: "Deleted user jane@acme.io",
	// not "admin_action". An identifier is for machines to filter on; a person reading the
	// log needs to know what actually happened, and the two are stored separately so a
	// filter never has to parse prose.
	Message      string `json:"message,omitempty"`
	ResourceType string `json:"resource_type,omitempty"`
	ResourceID   string `json:"resource_id,omitempty"`
	IPAddress    string `json:"ip_address,omitempty"`
	UserAgent    string `json:"user_agent,omitempty"`
	Result       Result `json:"result"`
	// TraceID correlates this audit entry with request logs. Populated from the.
	// tracing middleware so a security event can be joined to its access log.
	TraceID string `json:"trace_id,omitempty"`
	// RiskTier records the risk classification of the audited operation, when.
	// applicable (e.g. command execution). Empty for non-risky events.
	RiskTier string `json:"risk_tier,omitempty"`
	// ActorType classifies the actor: "user", "api_key", or "system".
	ActorType string `json:"actor_type,omitempty"`
	// ActorEmail is the user's email, when available, for human-readable.
	// audit queries (the UserID is an opaque ID).
	ActorEmail string `json:"actor_email,omitempty"`
	// OldValue/NewValue capture the before/after state of a mutated resource.
	// for change-tracking compliance (e.g. settings updates, command state.
	// transitions). JSON-encoded strings; empty when not applicable.
	OldValue string `json:"old_value,omitempty"`
	NewValue string `json:"new_value,omitempty"`
}

// Repository handles audit log persistence.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a new audit repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Log writes an audit entry to the database.
func (r *Repository) Log(ctx context.Context, entry *Entry) error {
	metadataJSON := ""

	if entry.Metadata != nil {
		data, err := json.Marshal(entry.Metadata)
		if err != nil {
			return err
		}

		metadataJSON = string(data)
	}

	query := `
		                INSERT INTO audit_logs (id, user_id, org_id, action, message, resource_type, resource_id, ip_address, user_agent, metadata, result, created_at, trace_id, risk_tier, actor_type, actor_email, old_value, new_value)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := r.db.ExecContext(ctx, query,
		entry.ID,
		nullableString(entry.UserID),
		nullableString(entry.OrgID),
		string(entry.Action),
		nullableString(entry.Message),
		nullableString(entry.ResourceType),
		nullableString(entry.ResourceID),
		nullableString(entry.IPAddress),
		nullableString(entry.UserAgent),
		nullableString(metadataJSON),
		string(entry.Result),
		entry.CreatedAt.UnixMilli(),
		nullableString(entry.TraceID),
		nullableString(entry.RiskTier),
		nullableString(entry.ActorType),
		nullableString(entry.ActorEmail),
		nullableString(entry.OldValue),
		nullableString(entry.NewValue),
	)

	return err
}

// Query filters for searching audit logs.
type Query struct {
	StartTime time.Time
	EndTime   time.Time
	UserID    string
	// OrgID scopes a read to one organisation. An empty OrgID does not mean "all orgs":
	// callers set exactly one of UserID or OrgID, and neither would leak every tenant.
	OrgID string
	// InstanceOnly narrows a read to deployment-level admin actions: rows with no
	// organisation whose action is the generic admin bucket. It is what keeps the
	// instance scope from ever returning a tenant's entry, and it cannot be widened by
	// the other filters.
	InstanceOnly bool
	Action       Action
	ResourceType string
	ResourceID   string
	IPAddress    string
	Result       Result
	// Search matches action, resource and trace fields, case-insensitively.
	Search string
	// Before is a cursor: only rows older than this epoch-millis are returned, so paging stays
	// stable while new entries arrive.
	Before int64
	Limit  int
	Offset int
}

// List retrieves audit entries matching the query.
func (r *Repository) List(ctx context.Context, q Query) ([]Entry, error) {
	if q.Limit <= 0 {
		q.Limit = 100
	}

	if q.Limit > 1000 {
		q.Limit = 1000
	}

	query := `
		                SELECT id, user_id, org_id, action, message, resource_type, resource_id, ip_address, user_agent, metadata, result, created_at, trace_id, risk_tier, actor_type, actor_email, old_value, new_value
		FROM audit_logs WHERE 1=1
	`
	args := []any{}
	if q.InstanceOnly {
		query += "  AND (org_id IS NULL OR org_id = '') AND action = 'admin_action'"
	}

	if q.UserID != "" {
		query += " AND user_id = ?"

		args = append(args, q.UserID)
	}

	if q.OrgID != "" {
		query += " AND org_id = ?"

		args = append(args, q.OrgID)
	}

	if q.Action != "" {
		query += " AND action = ?"

		args = append(args, string(q.Action))
	}

	if q.ResourceType != "" {
		query += " AND resource_type = ?"

		args = append(args, q.ResourceType)
	}

	if q.ResourceID != "" {
		query += " AND resource_id = ?"

		args = append(args, q.ResourceID)
	}

	if q.IPAddress != "" {
		query += " AND ip_address = ?"

		args = append(args, q.IPAddress)
	}

	if q.Result != "" {
		query += " AND result = ?"

		args = append(args, string(q.Result))
	}

	if !q.StartTime.IsZero() {
		query += " AND created_at >= ?"

		args = append(args, q.StartTime.UnixMilli())
	}

	if !q.EndTime.IsZero() {
		query += " AND created_at <= ?"

		args = append(args, q.EndTime.UnixMilli())
	}

	if q.Search != "" {
		// LIKE with escaped wildcards: a search for "50%" must not become a match-all.
		like := "%" + escapeLike(q.Search) + "%"
		query += " AND (action LIKE ? ESCAPE '\\' OR resource_type LIKE ? ESCAPE '\\'" +
			" OR resource_id LIKE ? ESCAPE '\\' OR trace_id LIKE ? ESCAPE '\\'" +
			" OR actor_email LIKE ? ESCAPE '\\')"
		args = append(args, like, like, like, like, like)
	}

	if q.Before > 0 {
		query += " AND created_at < ?"

		args = append(args, q.Before)
	}

	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"

	args = append(args, q.Limit, q.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	var entries []Entry

	for rows.Next() {
		var e Entry

		var userID, orgID, message, resourceType, resourceID, ipAddress, userAgent, metadataJSON sql.NullString
		var traceID, riskTier, actorType, actorEmail, oldValue, newValue sql.NullString

		var action, result string

		var createdAt int64

		err := rows.Scan(&e.ID, &userID, &orgID, &action, &message, &resourceType, &resourceID, &ipAddress, &userAgent, &metadataJSON, &result, &createdAt, &traceID, &riskTier, &actorType, &actorEmail, &oldValue, &newValue)
		if err != nil {
			return nil, err
		}

		e.UserID = userID.String
		e.OrgID = orgID.String
		e.Action = Action(action)
		e.Message = message.String
		e.ResourceType = resourceType.String
		e.ResourceID = resourceID.String
		e.IPAddress = ipAddress.String
		e.UserAgent = userAgent.String
		e.Result = Result(result)
		e.CreatedAt = time.UnixMilli(createdAt)
		e.TraceID = traceID.String
		e.RiskTier = riskTier.String
		e.ActorType = actorType.String
		e.ActorEmail = actorEmail.String
		e.OldValue = oldValue.String
		e.NewValue = newValue.String

		if metadataJSON.Valid && metadataJSON.String != "" {
			_ = json.Unmarshal([]byte(metadataJSON.String), &e.Metadata)
		}

		entries = append(entries, e)
	}

	return entries, rows.Err()
}

// Count returns the total number of entries matching the query.
func (r *Repository) Count(ctx context.Context, q Query) (int, error) {
	query := `SELECT COUNT(*) FROM audit_logs WHERE 1=1`
	args := []any{}
	if q.InstanceOnly {
		query += "  AND (org_id IS NULL OR org_id = '') AND action = 'admin_action'"
	}

	if q.UserID != "" {
		query += " AND user_id = ?"

		args = append(args, q.UserID)
	}

	if q.OrgID != "" {
		query += " AND org_id = ?"

		args = append(args, q.OrgID)
	}

	if q.Action != "" {
		query += " AND action = ?"

		args = append(args, string(q.Action))
	}

	if q.Result != "" {
		query += " AND result = ?"

		args = append(args, string(q.Result))
	}

	if !q.StartTime.IsZero() {
		query += " AND created_at >= ?"

		args = append(args, q.StartTime.UnixMilli())
	}

	if !q.EndTime.IsZero() {
		query += " AND created_at <= ?"

		args = append(args, q.EndTime.UnixMilli())
	}

	if q.Search != "" {
		like := "%" + escapeLike(q.Search) + "%"
		query += " AND (action LIKE ? ESCAPE '\\' OR resource_type LIKE ? ESCAPE '\\'" +
			" OR resource_id LIKE ? ESCAPE '\\' OR trace_id LIKE ? ESCAPE '\\'" +
			" OR actor_email LIKE ? ESCAPE '\\')"
		args = append(args, like, like, like, like, like)
	}

	var count int
	err := r.db.QueryRowContext(ctx, query, args...).Scan(&count)

	return count, err
}

// Cleanup removes old audit entries beyond the retention period.
func (r *Repository) Cleanup(ctx context.Context, retentionDays int) (int, error) {
	cutoff := time.Now().AddDate(0, 0, -retentionDays).UnixMilli()

	result, err := r.db.ExecContext(ctx, "DELETE FROM audit_logs WHERE created_at < ?", cutoff)
	if err != nil {
		return 0, err
	}

	n, _ := result.RowsAffected()

	return int(n), nil
}

func nullableString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}

	return sql.NullString{String: s, Valid: true}
}

// escapeLike neutralises LIKE wildcards so a search term is matched literally.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

	return r.Replace(s)
}

// FacetCount is one bucket of a facet, e.g. {"login_success", 12}.
type FacetCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Facets is the grouped counts the filter rail renders, computed in one pass so the rail
// cannot disagree with the table it filters.
type Facets struct {
	Actions []FacetCount `json:"actions"`
	Results []FacetCount `json:"results"`
}

// Facets returns counts by action and by result for the same scope and window as List.
func (r *Repository) Facets(ctx context.Context, q Query) (*Facets, error) {
	out := &Facets{}

	for _, f := range []struct {
		dest   *[]FacetCount
		column string
	}{
		{column: "action", dest: &out.Actions},
		{column: "result", dest: &out.Results},
	} {
		counts, err := r.facetColumn(ctx, q, f.column)
		if err != nil {
			return nil, err
		}
		*f.dest = counts
	}

	return out, nil
}

// facetColumn counts one column's distinct values for the scope and window.
func (r *Repository) facetColumn(ctx context.Context, q Query, column string) ([]FacetCount, error) {
	query := "SELECT " + column + ", COUNT(*) FROM audit_logs WHERE 1=1"
	args := []any{}
	if q.InstanceOnly {
		query += "  AND (org_id IS NULL OR org_id = '') AND action = 'admin_action'"
	}

	if q.UserID != "" {
		query += " AND user_id = ?"
		args = append(args, q.UserID)
	}
	if q.OrgID != "" {
		query += " AND org_id = ?"
		args = append(args, q.OrgID)
	}
	if !q.StartTime.IsZero() {
		query += " AND created_at >= ?"
		args = append(args, q.StartTime.UnixMilli())
	}
	if !q.EndTime.IsZero() {
		query += " AND created_at <= ?"
		args = append(args, q.EndTime.UnixMilli())
	}
	query += " GROUP BY " + column + " ORDER BY COUNT(*) DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []FacetCount
	for rows.Next() {
		var value sql.NullString
		var count int
		if scanErr := rows.Scan(&value, &count); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, FacetCount{Value: value.String, Count: count})
	}

	return out, rows.Err()
}

// Volume is the activity volume histogram.
//
// Each bucket is a time slice carrying a count per series, so a stacked chart needs one
// request. Series is keyed by the dimension the caller asked for, so one type serves every
// breakdown.
type Volume struct {
	// Buckets are ordered oldest-first.
	Buckets []VolumeBucket `json:"buckets"`
	// Series lists every distinct series key, largest first, so a legend does not reorder.
	Series []string `json:"series"`
	// Max is the largest single-bucket total, used as a fixed y-ceiling.
	Max int `json:"max"`
	// Total is the number of entries in the whole window.
	Total int `json:"total"`
}

// VolumeBucket is one time slice with a count per series.
//
// Fields are ordered for alignment: the map (one pointer word) first, then the
// 8-byte scalars, then the int.
type VolumeBucket struct {
	Counts map[string]int `json:"counts"`
	Start  int64          `json:"start"`
	End    int64          `json:"end"`
	Total  int            `json:"total"`
}

// VolumeSeriesBy is which column the volume histogram splits its series by.
type VolumeSeriesBy string

const (
	// VolumeByResult splits by outcome (success/failure/blocked/pending).
	VolumeByResult VolumeSeriesBy = "result"
	// VolumeByAction splits by audit action.
	VolumeByAction VolumeSeriesBy = "action"
	// VolumeByActor splits by actor.
	VolumeByActor VolumeSeriesBy = "actor"
	// VolumeByResource splits by resource type.
	VolumeByResource VolumeSeriesBy = "resource_type"
)

// volumeColumns maps a series dimension to its SQL expression.
//
// The set is closed because the column name reaches SQL: an unknown value is rejected rather
// than passed on.
var volumeColumns = map[VolumeSeriesBy]string{
	VolumeByResult:   "result",
	VolumeByAction:   "action",
	VolumeByActor:    "COALESCE(NULLIF(actor_email, ''), NULLIF(user_id, ''), 'unknown')",
	VolumeByResource: "COALESCE(NULLIF(resource_type, ''), 'unknown')",
}

// IsValid reports whether the dimension is one the histogram can split by.
func (v VolumeSeriesBy) IsValid() bool {
	_, ok := volumeColumns[v]

	return ok
}

// defaultVolumeSeries is used when a caller does not name a dimension.
const defaultVolumeSeries = VolumeByResult

// volumeWhere builds the WHERE clause for a volume aggregation.
//
// It reuses the List filters so the histogram and the table cannot disagree. The cursor and
// paging are ignored: a histogram describes the whole window, not one page.
func volumeWhere(q Query) (string, []any) {
	where := " WHERE 1=1"
	args := []any{}
	if q.InstanceOnly {
		where += "  AND (org_id IS NULL OR org_id = '') AND action = 'admin_action'"
	}

	if q.UserID != "" {
		where += " AND user_id = ?"
		args = append(args, q.UserID)
	}

	if q.OrgID != "" {
		where += " AND org_id = ?"
		args = append(args, q.OrgID)
	}

	if q.Action != "" {
		where += " AND action = ?"
		args = append(args, string(q.Action))
	}

	if q.ResourceType != "" {
		where += " AND resource_type = ?"
		args = append(args, q.ResourceType)
	}

	if q.Result != "" {
		where += " AND result = ?"
		args = append(args, string(q.Result))
	}

	if !q.StartTime.IsZero() {
		where += " AND created_at >= ?"
		args = append(args, q.StartTime.UnixMilli())
	}

	if !q.EndTime.IsZero() {
		where += " AND created_at <= ?"
		args = append(args, q.EndTime.UnixMilli())
	}

	if q.Search != "" {
		like := "%" + escapeLike(q.Search) + "%"
		where += " AND (action LIKE ? ESCAPE '\\' OR resource_type LIKE ? ESCAPE '\\'" +
			" OR resource_id LIKE ? ESCAPE '\\' OR trace_id LIKE ? ESCAPE '\\'" +
			" OR actor_email LIKE ? ESCAPE '\\')"
		args = append(args, like, like, like, like, like)
	}

	return where, args
}

// Volume aggregates entries into time buckets split by a series dimension.
//
// bucketMS is the bucket width in milliseconds.
func (r *Repository) Volume(ctx context.Context, q Query, by VolumeSeriesBy, bucketMS int64) (*Volume, error) {
	column, ok := volumeColumns[by]
	if !ok {
		column = volumeColumns[defaultVolumeSeries]
	}

	if bucketMS <= 0 {
		bucketMS = defaultVolumeBucketMS
	}

	where, args := volumeWhere(q)

	// created_at is epoch-millis, so integer division floors each row onto its bucket.
	query := "SELECT (created_at / ?) * ? AS bucket_start, " + column + " AS series, COUNT(*)" +
		" FROM audit_logs" + where +
		" GROUP BY bucket_start, series ORDER BY bucket_start ASC"

	queryArgs := append([]any{bucketMS, bucketMS}, args...)

	rows, err := r.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	byStart := map[int64]*VolumeBucket{}
	seriesSeen := map[string]struct{}{}
	out := &Volume{}
	total := 0

	for rows.Next() {
		var start int64
		var series sql.NullString
		var count int

		if scanErr := rows.Scan(&start, &series, &count); scanErr != nil {
			return nil, scanErr
		}

		bucket, ok := byStart[start]
		if !ok {
			bucket = &VolumeBucket{Start: start, End: start + bucketMS, Counts: map[string]int{}}
			byStart[start] = bucket
		}

		key := series.String
		if key == "" {
			key = "unknown"
		}

		bucket.Counts[key] += count
		bucket.Total += count
		total += count
		seriesSeen[key] = struct{}{}

		if bucket.Total > out.Max {
			out.Max = bucket.Total
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	out.Total = total

	// GROUP BY returns only buckets that have rows; fill the gaps so a quiet period is not
	// drawn adjacent to a busy one.
	if q.StartTime.IsZero() || q.EndTime.IsZero() || len(byStart) == 0 {
		out.Buckets = sortedBuckets(byStart)
		finishVolume(out, seriesSeen)

		return out, nil
	}

	first := q.StartTime.UnixMilli() / bucketMS * bucketMS
	last := q.EndTime.UnixMilli() / bucketMS * bucketMS

	for start := first; start <= last; start += bucketMS {
		if _, ok := byStart[start]; !ok {
			byStart[start] = &VolumeBucket{Start: start, End: start + bucketMS, Counts: map[string]int{}}
		}
	}

	out.Buckets = sortedBuckets(byStart)
	finishVolume(out, seriesSeen)

	return out, nil
}

// defaultVolumeBucketMS is one minute.
const defaultVolumeBucketMS int64 = 60_000

// sortedBuckets orders buckets oldest-first for plotting.
func sortedBuckets(in map[int64]*VolumeBucket) []VolumeBucket {
	starts := make([]int64, 0, len(in))
	for start := range in {
		starts = append(starts, start)
	}

	sort.Slice(starts, func(i, j int) bool { return starts[i] < starts[j] })

	out := make([]VolumeBucket, 0, len(starts))
	for _, start := range starts {
		out = append(out, *in[start])
	}

	return out
}

// finishVolume sets the series list, largest total first, with ties broken on the key so the
// order is deterministic.
func finishVolume(out *Volume, seen map[string]struct{}) {
	totals := map[string]int{}
	for _, bucket := range out.Buckets {
		for key, count := range bucket.Counts {
			totals[key] += count
		}
	}

	series := make([]string, 0, len(seen))
	for key := range seen {
		series = append(series, key)
	}

	sort.Slice(series, func(i, j int) bool {
		if totals[series[i]] != totals[series[j]] {
			return totals[series[i]] > totals[series[j]]
		}

		return series[i] < series[j]
	})

	out.Series = series
}
