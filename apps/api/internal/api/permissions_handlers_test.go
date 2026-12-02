package api

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
	_ "github.com/mattn/go-sqlite3"
)

func permissionTestContext(t *testing.T, method, target, orgID, pathID string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(method, target, nil)
	ctx.Params = gin.Params{{Key: "id", Value: pathID}}
	if orgID != "" {
		ctx.Set(middleware.ContextKeyOrganizationID, orgID)
	}
	return ctx, recorder
}

func TestPermissionCatalogHandlerShape(t *testing.T) {
	server := &Server{}
	ctx, recorder := permissionTestContext(t, http.MethodGet, "/v1/organizations/org-a/permissions/catalog", "org-a", "org-a")

	server.permissionCatalogHandler(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	var result openapi.PermissionCatalogResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Roles) != 4 || result.Roles[0] != "viewer" || result.Roles[3] != "super_admin" {
		t.Fatalf("roles = %v", result.Roles)
	}
	if len(result.Actions) == 0 || len(result.ActionSets) == 0 || len(result.RoleDefaults) != 4 {
		t.Fatalf("catalog is incomplete: actions=%d sets=%d roles=%d",
			len(result.Actions), len(result.ActionSets), len(result.RoleDefaults))
	}
	if len(result.AuditActions) != 9 {
		t.Fatalf("audit actions = %v, want 9", result.AuditActions)
	}

	for _, action := range result.Actions {
		if action.Action == "instance.write" || action.Action == "account.read" {
			t.Fatalf("non-org action %q leaked into the catalog", action.Action)
		}
		if action.Scope == "" || action.Access == "" {
			t.Fatalf("incomplete action %+v", action)
		}
	}
}

func TestPermissionCatalogHandlerRejectsOrgMismatch(t *testing.T) {
	server := &Server{}
	ctx, recorder := permissionTestContext(t, http.MethodGet, "/v1/organizations/org-a/permissions/catalog", "org-b", "org-a")

	server.permissionCatalogHandler(ctx)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func auditHandlerTestServer(t *testing.T) (*Server, *audit.Repository) {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`
		CREATE TABLE audit_logs (
			id TEXT PRIMARY KEY, org_id TEXT, user_id TEXT, action TEXT NOT NULL, details TEXT,
			resource_type TEXT, resource_id TEXT, ip_address TEXT, user_agent TEXT,
			metadata TEXT, result TEXT NOT NULL, created_at INTEGER NOT NULL,
			trace_id TEXT, risk_tier TEXT, actor_type TEXT, actor_email TEXT,
			old_value TEXT, new_value TEXT, message TEXT
		)`); err != nil {
		t.Fatalf("create audit_logs: %v", err)
	}

	repo := audit.NewRepository(db)
	logger := audit.NewLogger(repo, slog.Default(), audit.DefaultLoggerConfig(), &audit.NoOpAuditRepo{})
	t.Cleanup(func() { _ = logger.Shutdown(context.Background()) })

	return &Server{AuditLogger: logger}, repo
}

func logAccessEntry(t *testing.T, repo *audit.Repository, entry audit.Entry) {
	t.Helper()
	if entry.ID == "" {
		entry.ID = "entry-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if entry.Result == "" {
		entry.Result = audit.ResultSuccess
	}
	if err := repo.Log(context.Background(), &entry); err != nil {
		t.Fatalf("log: %v", err)
	}
}

func TestAccessAuditHandlerScopesAndPaginates(t *testing.T) {
	server, repo := auditHandlerTestServer(t)
	logAccessEntry(t, repo, audit.Entry{
		OrgID: "org-a", ActorEmail: "a@acme.io", Action: audit.ActionMemberRoleChanged,
		ResourceType: "member", ResourceID: "member-1", OldValue: `{"role":"operator"}`, NewValue: `{"role":"admin"}`,
	})
	logAccessEntry(t, repo, audit.Entry{
		OrgID: "org-a", ActorEmail: "b@acme.io", Action: audit.ActionMemberInvited,
	})
	logAccessEntry(t, repo, audit.Entry{
		OrgID: "org-b", ActorEmail: "c@acme.io", Action: audit.ActionMemberRoleChanged,
	})

	ctx, recorder := permissionTestContext(t, http.MethodGet,
		"/v1/organizations/org-a/audit?page=1&limit=1", "org-a", "org-a")
	server.accessAuditHandler(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result openapi.AccessAuditListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Total != 2 || len(result.Entries) != 1 || result.TotalPages != 2 {
		t.Fatalf("result = %+v, want total 2, one entry, 2 pages", result)
	}
	if result.Entries[0].CreatedAt == 0 {
		t.Fatal("created_at not set")
	}
}

func TestAccessAuditHandlerFiltersActionAndSearch(t *testing.T) {
	server, repo := auditHandlerTestServer(t)
	logAccessEntry(t, repo, audit.Entry{OrgID: "org-a", ActorEmail: "sam@acme.io", Action: audit.ActionMemberRoleChanged})
	logAccessEntry(t, repo, audit.Entry{OrgID: "org-a", ActorEmail: "nina@acme.io", Action: audit.ActionMemberInvited})

	ctx, recorder := permissionTestContext(t, http.MethodGet,
		"/v1/organizations/org-a/audit?action=member_invited&q=nina", "org-a", "org-a")
	server.accessAuditHandler(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result openapi.AccessAuditListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Total != 1 || result.Entries[0].Action != string(audit.ActionMemberInvited) {
		t.Fatalf("result = %+v", result)
	}
}

func TestAccessAuditHandlerRejectsUnknownAction(t *testing.T) {
	server, _ := auditHandlerTestServer(t)
	ctx, recorder := permissionTestContext(t, http.MethodGet,
		"/v1/organizations/org-a/audit?action=login_success", "org-a", "org-a")
	server.accessAuditHandler(ctx)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestAccessAuditHandlerWithoutStoreReturns503(t *testing.T) {
	server := &Server{}
	ctx, recorder := permissionTestContext(t, http.MethodGet,
		"/v1/organizations/org-a/audit", "org-a", "org-a")
	server.accessAuditHandler(ctx)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
}

func TestAccessAuditExportEscapesFormulas(t *testing.T) {
	server, repo := auditHandlerTestServer(t)
	logAccessEntry(t, repo, audit.Entry{
		OrgID: "org-a", ActorEmail: "=cmd@acme.io", Action: audit.ActionMemberRoleChanged,
		OldValue: "@SUM(1+1)", NewValue: "-2+3",
	})

	ctx, recorder := permissionTestContext(t, http.MethodGet,
		"/v1/organizations/org-a/audit/export", "org-a", "org-a")
	server.accessAuditExportHandler(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("content type = %q", recorder.Header().Get("Content-Type"))
	}
	rows, err := csv.NewReader(strings.NewReader(recorder.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want header + one row", len(rows))
	}

	header := rows[0]
	row := rows[1]
	byColumn := make(map[string]string, len(header))
	for i, name := range header {
		byColumn[name] = row[i]
	}
	if !strings.HasPrefix(byColumn["actor_email"], "'") {
		t.Errorf("actor_email not escaped: %q", byColumn["actor_email"])
	}
	if !strings.HasPrefix(byColumn["old_value"], "'") {
		t.Errorf("old_value not escaped: %q", byColumn["old_value"])
	}
	if !strings.HasPrefix(byColumn["new_value"], "'") {
		t.Errorf("new_value not escaped: %q", byColumn["new_value"])
	}
}
