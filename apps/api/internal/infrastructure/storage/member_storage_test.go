package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func memberTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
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
		);`); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	now := time.Now().UnixMilli()
	for _, user := range []struct {
		id    string
		name  string
		email string
		mfa   int
	}{
		{"user-active", "Active User", "active@acme.io", 1},
		{"user-suspended", "Suspended User", "suspended@acme.io", 0},
		{"user-removed", "Removed User", "removed@acme.io", 1},
	} {
		if _, err := db.Exec(`INSERT INTO users (id, name, email, mfa_enabled) VALUES (?, ?, ?, ?)`,
			user.id, user.name, user.email, user.mfa); err != nil {
			t.Fatalf("insert user: %v", err)
		}
	}

	members := []struct {
		id     string
		userID string
		status string
	}{
		{"member-active", "user-active", "active"},
		{"member-suspended", "user-suspended", "suspended"},
		{"member-removed", "user-removed", "removed"},
	}
	for _, member := range members {
		if _, err := db.Exec(`
			INSERT INTO organization_members (id, organization_id, user_id, role, joined_at, status)
			VALUES (?, 'org-a', ?, 'operator', ?, ?)`,
			member.id, member.userID, now, member.status); err != nil {
			t.Fatalf("insert member: %v", err)
		}
	}

	return db
}

func TestFindAllByOrganizationIncludesSuspendedNotRemoved(t *testing.T) {
	storage := NewMemberStorage(memberTestDB(t))

	members, err := storage.FindAllByOrganization(context.Background(), "org-a")
	if err != nil {
		t.Fatalf("find all: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("members = %d, want 2", len(members))
	}

	byID := make(map[string]bool, len(members))
	for _, member := range members {
		byID[member.ID] = true
	}
	if !byID["member-active"] || !byID["member-suspended"] {
		t.Fatalf("members = %+v, want active and suspended", byID)
	}
	if byID["member-removed"] {
		t.Fatal("removed member returned")
	}
}

func TestFindAllByOrganizationPopulatesMFAState(t *testing.T) {
	storage := NewMemberStorage(memberTestDB(t))

	members, err := storage.FindAllByOrganization(context.Background(), "org-a")
	if err != nil {
		t.Fatalf("find all: %v", err)
	}

	byID := make(map[string]bool, len(members))
	for _, member := range members {
		byID[member.ID] = member.MFAEnabled
	}
	if !byID["member-active"] {
		t.Error("active member should report MFA enabled")
	}
	if byID["member-suspended"] {
		t.Error("suspended member should report MFA disabled")
	}
}

func TestFindByOrganizationRemainsActiveOnly(t *testing.T) {
	storage := NewMemberStorage(memberTestDB(t))

	members, err := storage.FindByOrganization(context.Background(), "org-a")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(members) != 1 || members[0].ID != "member-active" {
		t.Fatalf("members = %+v, want only member-active", members)
	}
}
