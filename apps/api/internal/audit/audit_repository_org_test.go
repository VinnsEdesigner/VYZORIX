package audit

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func auditTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.Exec(`
		CREATE TABLE audit_logs (
			id TEXT PRIMARY KEY,
			org_id TEXT,
			user_id TEXT,
			action TEXT NOT NULL,
			details TEXT,
			resource_type TEXT,
			resource_id TEXT,
			ip_address TEXT,
			user_agent TEXT,
			metadata TEXT,
			result TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			trace_id TEXT,
			risk_tier TEXT,
			actor_type TEXT,
			actor_email TEXT,
			old_value TEXT,
			new_value TEXT,
			message TEXT
		)`)
	if err != nil {
		t.Fatalf("create audit_logs: %v", err)
	}
	return db
}

func logAuditEntry(t *testing.T, repo *Repository, entry Entry) {
	t.Helper()
	if entry.ID == "" {
		entry.ID = "entry-" + entry.OrgID + "-" + entry.Action.String() + "-" + time.Now().Format("150405.000000000")
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if entry.Result == "" {
		entry.Result = ResultSuccess
	}
	if err := repo.Log(context.Background(), &entry); err != nil {
		t.Fatalf("log audit entry: %v", err)
	}
}

func TestAuditRepositoryScopesReadsToOrganization(t *testing.T) {
	repo := NewRepository(auditTestDB(t))

	logAuditEntry(t, repo, Entry{
		OrgID:      "org-a",
		ActorEmail: "a@acme.io",
		Action:     ActionMemberRoleChanged,
		Result:     ResultSuccess,
	})
	logAuditEntry(t, repo, Entry{
		OrgID:      "org-b",
		ActorEmail: "b@acme.io",
		Action:     ActionMemberRoleChanged,
		Result:     ResultSuccess,
	})
	logAuditEntry(t, repo, Entry{
		ActorEmail: "legacy@acme.io",
		Action:     ActionMemberRoleChanged,
		Result:     ResultSuccess,
	})

	entries, err := repo.List(context.Background(), Query{OrgID: "org-a"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 1 || entries[0].OrgID != "org-a" {
		t.Fatalf("org-a entries = %+v, want one org-a row", entries)
	}

	total, err := repo.Count(context.Background(), Query{OrgID: "org-a"})
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if total != 1 {
		t.Fatalf("org-a count = %d, want 1", total)
	}
}

func TestAuditRepositoryListReturnsEveryColumn(t *testing.T) {
	repo := NewRepository(auditTestDB(t))
	now := time.Now().Truncate(time.Millisecond)

	logAuditEntry(t, repo, Entry{
		ID:           "entry-1",
		OrgID:        "org-a",
		UserID:       "user-1",
		ActorEmail:   "admin@acme.io",
		ActorType:    "user",
		Action:       ActionMemberRoleChanged,
		ResourceType: "member",
		ResourceID:   "member-1",
		IPAddress:    "203.0.113.7",
		UserAgent:    "test-agent",
		Result:       ResultSuccess,
		TraceID:      "trace-1",
		RiskTier:     "high",
		OldValue:     `{"role":"operator"}`,
		NewValue:     `{"role":"admin"}`,
		Metadata:     map[string]string{"target_email": "sam@acme.io"},
		CreatedAt:    now,
	})

	entries, err := repo.List(context.Background(), Query{OrgID: "org-a"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.ActorEmail != "admin@acme.io" || entry.ActorType != "user" {
		t.Errorf("actor = %q/%q", entry.ActorEmail, entry.ActorType)
	}
	if entry.TraceID != "trace-1" || entry.RiskTier != "high" {
		t.Errorf("trace/risk = %q/%q", entry.TraceID, entry.RiskTier)
	}
	if entry.OldValue != `{"role":"operator"}` || entry.NewValue != `{"role":"admin"}` {
		t.Errorf("old/new = %q/%q", entry.OldValue, entry.NewValue)
	}
	if entry.Metadata["target_email"] != "sam@acme.io" {
		t.Errorf("metadata = %+v", entry.Metadata)
	}
	if entry.CreatedAt.UnixMilli() != now.UnixMilli() {
		t.Errorf("created at = %v, want %v", entry.CreatedAt, now)
	}
}

func TestAuditRepositoryCountMirrorsSearchFilter(t *testing.T) {
	repo := NewRepository(auditTestDB(t))

	logAuditEntry(t, repo, Entry{OrgID: "org-a", ActorEmail: "sam@acme.io", Action: ActionMemberRoleChanged})
	logAuditEntry(t, repo, Entry{OrgID: "org-a", ActorEmail: "nina@acme.io", Action: ActionMemberRoleChanged})

	entries, err := repo.List(context.Background(), Query{OrgID: "org-a", Search: "sam@"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	total, err := repo.Count(context.Background(), Query{OrgID: "org-a", Search: "sam@"})
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if len(entries) != 1 || total != 1 {
		t.Fatalf("search entries/count = %d/%d, want 1/1", len(entries), total)
	}
}

func TestAuditRepositoryActionFilter(t *testing.T) {
	repo := NewRepository(auditTestDB(t))

	logAuditEntry(t, repo, Entry{OrgID: "org-a", Action: ActionMemberRoleChanged})
	logAuditEntry(t, repo, Entry{OrgID: "org-a", Action: ActionInvitationCreated})

	entries, err := repo.List(context.Background(), Query{OrgID: "org-a", Action: ActionInvitationCreated})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 1 || entries[0].Action != ActionInvitationCreated {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestSeparateStoreAddsOrgIDToExistingSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.db")

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_, err = db.Exec(`CREATE TABLE audit_logs (id TEXT PRIMARY KEY, user_id TEXT, action TEXT NOT NULL, resource_type TEXT, resource_id TEXT, ip_address TEXT, user_agent TEXT, result TEXT NOT NULL, metadata TEXT, created_at INTEGER NOT NULL, trace_id TEXT, risk_tier TEXT, actor_type TEXT, actor_email TEXT, old_value TEXT, new_value TEXT)`)
	if err != nil {
		t.Fatalf("create legacy schema: %v", err)
	}
	_ = db.Close()

	repo, err := NewSeparateDBAuditRepository(SeparateDBConfig{Path: path})
	if err != nil {
		t.Fatalf("open separate store: %v", err)
	}
	defer func() { _ = repo.Close() }()

	entry := &Entry{
		ID:        "entry-1",
		OrgID:     "org-a",
		Action:    ActionMemberRoleChanged,
		Result:    ResultSuccess,
		CreatedAt: time.Now(),
	}
	if err := repo.Log(context.Background(), entry); err != nil {
		t.Fatalf("log: %v", err)
	}

	var orgID string
	if err := repo.GetDB().QueryRow(`SELECT org_id FROM audit_logs WHERE id = ?`, "entry-1").Scan(&orgID); err != nil {
		t.Fatalf("select org_id: %v", err)
	}
	if orgID != "org-a" {
		t.Fatalf("org_id = %q, want org-a", orgID)
	}
}

func (a Action) String() string { return string(a) }
