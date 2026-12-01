package organization

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	organizationDomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	_ "github.com/mattn/go-sqlite3"
)

type accessAuditHarness struct {
	db          *sql.DB
	auditRepo   *audit.Repository
	memberSvc   *MemberService
	inviteSvc   *InvitationService
	memberStore *storage.MemberStorage
	inviteStore *storage.InvitationStorage
	orgStore    *storage.OrganizationStorage
}

func newAccessAuditHarness(t *testing.T) *accessAuditHarness {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// One connection: an in-memory DB is per-connection, and the async audit writer
	// runs on a separate goroutine, so all writers/readers must share the same conn.
	db.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`
		CREATE TABLE users (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			email TEXT NOT NULL DEFAULT '',
			avatar_url TEXT NOT NULL DEFAULT '',
			last_login_at INTEGER,
			mfa_enabled INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE organizations (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			created_by TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			deleted_at INTEGER,
			is_active INTEGER NOT NULL DEFAULT 1,
			max_members INTEGER NOT NULL DEFAULT 100
		);
		CREATE TABLE organization_members (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL,
			invited_by TEXT,
			joined_at INTEGER NOT NULL,
			removed_at INTEGER,
			status TEXT NOT NULL,
			suspended_at INTEGER
		);
		CREATE TABLE invitations (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			email TEXT NOT NULL,
			role TEXT NOT NULL,
			status TEXT NOT NULL,
			token TEXT NOT NULL,
			inviter_notes TEXT,
			invitee_notes TEXT,
			invited_by TEXT,
			invited_at INTEGER,
			responded_at INTEGER,
			responder_id TEXT,
			expires_at INTEGER
		);
		CREATE TABLE audit_logs (
			id TEXT PRIMARY KEY, org_id TEXT, user_id TEXT, action TEXT NOT NULL, details TEXT,
			resource_type TEXT, resource_id TEXT, ip_address TEXT, user_agent TEXT,
			metadata TEXT, result TEXT NOT NULL, created_at INTEGER NOT NULL,
			trace_id TEXT, risk_tier TEXT, actor_type TEXT, actor_email TEXT,
			old_value TEXT, new_value TEXT, message TEXT
		);`); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	now := time.Now().UnixMilli()
	for _, user := range []struct {
		id    string
		name  string
		email string
	}{
		{"user-super", "Super Admin", "super@acme.io"},
		{"user-target", "Target User", "target@acme.io"},
		{"user-invitee", "Invitee User", "invitee@acme.io"},
	} {
		if _, err := db.Exec(`INSERT INTO users (id, name, email) VALUES (?, ?, ?)`,
			user.id, user.name, user.email); err != nil {
			t.Fatalf("insert user: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO organizations (id, name, created_by, created_at, updated_at, max_members) VALUES ('org-a', 'Acme', 'user-super', ?, ?, 100)`, now, now); err != nil {
		t.Fatalf("insert org: %v", err)
	}
	for _, member := range []struct {
		id     string
		userID string
		role   string
		status string
	}{
		{"member-super", "user-super", "super_admin", "active"},
		{"member-target", "user-target", "operator", "active"},
	} {
		if _, err := db.Exec(`INSERT INTO organization_members (id, organization_id, user_id, role, joined_at, status) VALUES (?, 'org-a', ?, ?, ?, ?)`,
			member.id, member.userID, member.role, now, member.status); err != nil {
			t.Fatalf("insert member: %v", err)
		}
	}

	auditRepo := audit.NewRepository(db)
	auditLogger := audit.NewLogger(auditRepo, slog.Default(), audit.DefaultLoggerConfig(), &audit.NoOpAuditRepo{})
	t.Cleanup(func() { _ = auditLogger.Shutdown(context.Background()) })

	memberStore := storage.NewMemberStorage(db)
	orgStore := storage.NewOrganizationStorage(db)
	inviteStore := storage.NewInvitationStorage(db)

	memberSvc := NewMemberService(memberStore, orgStore, nil, slog.Default())
	memberSvc.SetAuditLogger(auditLogger)

	inviteSvc := NewInvitationService(inviteStore, orgStore, memberStore, nil, storage.NewTxManager(db), nil, nil, slog.Default(), "")
	inviteSvc.SetAuditLogger(auditLogger)

	return &accessAuditHarness{
		db:          db,
		auditRepo:   auditRepo,
		memberSvc:   memberSvc,
		inviteSvc:   inviteSvc,
		memberStore: memberStore,
		inviteStore: inviteStore,
		orgStore:    orgStore,
	}
}

func (h *accessAuditHarness) waitFor(t *testing.T, orgID string, action audit.Action) audit.Entry {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		entries, err := h.auditRepo.List(context.Background(), audit.Query{OrgID: orgID, Action: action})
		if err != nil {
			t.Fatalf("list audit: %v", err)
		}
		if len(entries) > 0 {
			return entries[0]
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("audit action %s was not written for org %s", action, orgID)
	return audit.Entry{}
}

func TestMemberServiceWritesAccessAuditEvents(t *testing.T) {
	h := newAccessAuditHarness(t)
	ctx := context.Background()

	if _, err := h.memberSvc.UpdateMemberRole(ctx, "org-a", "member-target", "user-super", organizationDomain.RoleAdmin); err != nil {
		t.Fatalf("update role: %v", err)
	}
	entry := h.waitFor(t, "org-a", audit.ActionMemberRoleChanged)
	if entry.ActorEmail != "super@acme.io" || entry.ActorType != "user" {
		t.Errorf("actor = %q/%q", entry.ActorEmail, entry.ActorType)
	}
	if !strings.Contains(entry.OldValue, "operator") || !strings.Contains(entry.NewValue, "admin") {
		t.Errorf("old/new = %q/%q", entry.OldValue, entry.NewValue)
	}
	if entry.Metadata["target_email"] != "target@acme.io" {
		t.Errorf("metadata = %+v", entry.Metadata)
	}

	if err := h.memberSvc.SuspendMember(ctx, "org-a", "member-target", "user-super", ""); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	suspended := h.waitFor(t, "org-a", audit.ActionMemberSuspended)
	if !strings.Contains(suspended.OldValue, "active") || !strings.Contains(suspended.NewValue, "suspended") {
		t.Errorf("suspend old/new = %q/%q", suspended.OldValue, suspended.NewValue)
	}

	if err := h.memberSvc.ReinstateMember(ctx, "org-a", "member-target", "user-super", ""); err != nil {
		t.Fatalf("reinstate: %v", err)
	}
	reinstated := h.waitFor(t, "org-a", audit.ActionMemberReinstated)
	if !strings.Contains(reinstated.OldValue, "suspended") || !strings.Contains(reinstated.NewValue, "active") {
		t.Errorf("reinstate old/new = %q/%q", reinstated.OldValue, reinstated.NewValue)
	}

	if err := h.memberSvc.RemoveMember(ctx, "org-a", "member-target", "user-super", ""); err != nil {
		t.Fatalf("remove: %v", err)
	}
	removed := h.waitFor(t, "org-a", audit.ActionMemberRemoved)
	if !strings.Contains(removed.NewValue, "removed") {
		t.Errorf("remove new = %q", removed.NewValue)
	}
}

func TestInvitationServiceWritesAccessAuditEvents(t *testing.T) {
	h := newAccessAuditHarness(t)
	ctx := context.Background()

	inv, err := h.inviteSvc.CreateInvitation(ctx, "org-a", "user-super", "invitee@acme.io", organizationDomain.RoleViewer, "")
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	created := h.waitFor(t, "org-a", audit.ActionInvitationCreated)
	if created.ResourceID != inv.ID || created.Metadata["email"] != "invitee@acme.io" {
		t.Errorf("created = %+v", created)
	}

	if _, err := h.inviteSvc.AcceptInvitation(ctx, inv.Token, "user-invitee", "invitee@acme.io", ""); err != nil {
		t.Fatalf("accept invitation: %v", err)
	}
	accepted := h.waitFor(t, "org-a", audit.ActionInvitationAccepted)
	if accepted.ResourceID != inv.ID || !strings.Contains(accepted.NewValue, "approved") {
		t.Errorf("accepted = %+v", accepted)
	}

	rejectedInv, err := h.inviteSvc.CreateInvitation(ctx, "org-a", "user-super", "reject@acme.io", organizationDomain.RoleViewer, "")
	if err != nil {
		t.Fatalf("create second invitation: %v", err)
	}
	if _, err := h.db.Exec(`INSERT INTO users (id, name, email) VALUES ('user-reject', 'Reject User', 'reject@acme.io')`); err != nil {
		t.Fatalf("insert reject user: %v", err)
	}
	if err := h.inviteSvc.RejectInvitation(ctx, rejectedInv.Token, "user-reject", "reject@acme.io", ""); err != nil {
		t.Fatalf("reject invitation: %v", err)
	}
	rejected := h.waitFor(t, "org-a", audit.ActionInvitationRejected)
	if rejected.ResourceID != rejectedInv.ID || !strings.Contains(rejected.NewValue, "rejected") {
		t.Errorf("rejected = %+v", rejected)
	}

	cancelInv, err := h.inviteSvc.CreateInvitation(ctx, "org-a", "user-super", "cancel@acme.io", organizationDomain.RoleViewer, "")
	if err != nil {
		t.Fatalf("create third invitation: %v", err)
	}
	if err := h.inviteSvc.CancelInvitation(ctx, "org-a", cancelInv.ID, "user-super", "super@acme.io"); err != nil {
		t.Fatalf("cancel invitation: %v", err)
	}
	revoked := h.waitFor(t, "org-a", audit.ActionInvitationRevoked)
	if revoked.ResourceID != cancelInv.ID || !strings.Contains(revoked.NewValue, "revoked") {
		t.Errorf("revoked = %+v", revoked)
	}
}
