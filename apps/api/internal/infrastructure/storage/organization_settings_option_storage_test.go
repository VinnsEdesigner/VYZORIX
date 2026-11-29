package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

func openOptionTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	for _, m := range migrations {
		applyTx(t, db, m)
	}

	return db
}

// TestSettingsOptionApplyRoundTrip proves the upsert/delete pair a bulk PATCH
// issues lands as one answer: a set key is readable, a re-set key overwrites
// rather than duplicating, and a cleared key leaves no row so the cascade falls
// through.
func TestSettingsOptionApplyRoundTrip(t *testing.T) {
	db := openOptionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewSettingsOptionRepository(db)

	if err := repo.Apply(ctx, "org-1", "user-1", map[string]string{
		"theme":        `"tron"`,
		"density":      `"compact"`,
		"live_updates": `true`,
	}, nil); err != nil {
		t.Fatalf("apply: %v", err)
	}

	options, err := repo.List(ctx, "org-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(options) != 3 {
		t.Fatalf("got %d options, want 3", len(options))
	}

	byKey := make(map[string]organization.SettingsOption, len(options))
	for _, o := range options {
		byKey[o.Key] = o
	}
	if byKey["theme"].Value != `"tron"` {
		t.Errorf("theme value = %q, want %q", byKey["theme"].Value, `"tron"`)
	}
	if byKey["theme"].UpdatedBy != "user-1" {
		t.Errorf("updated_by = %q, want user-1", byKey["theme"].UpdatedBy)
	}

	// Overwrite one key and clear another in the same transaction.
	if err := repo.Apply(ctx, "org-1", "user-2", map[string]string{"theme": `"light"`}, []string{"density"}); err != nil {
		t.Fatalf("apply update: %v", err)
	}

	after, err := repo.List(ctx, "org-1")
	if err != nil {
		t.Fatalf("list after update: %v", err)
	}
	afterByKey := make(map[string]organization.SettingsOption, len(after))
	for _, o := range after {
		afterByKey[o.Key] = o
	}
	if afterByKey["theme"].Value != `"light"` {
		t.Errorf("theme after update = %q, want %q", afterByKey["theme"].Value, `"light"`)
	}
	if afterByKey["theme"].UpdatedBy != "user-2" {
		t.Errorf("updated_by after update = %q, want user-2", afterByKey["theme"].UpdatedBy)
	}
	if _, present := afterByKey["density"]; present {
		t.Error("density should have been deleted")
	}
}

// TestSettingsOptionIsScopedPerOrganisation proves one organisation's options do
// not leak into another's — the cascade resolves per organisation.
func TestSettingsOptionIsScopedPerOrganisation(t *testing.T) {
	db := openOptionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewSettingsOptionRepository(db)

	if err := repo.Apply(ctx, "org-1", "user-1", map[string]string{"theme": `"tron"`}, nil); err != nil {
		t.Fatalf("apply org-1: %v", err)
	}
	if err := repo.Apply(ctx, "org-2", "user-1", map[string]string{"theme": `"light"`}, nil); err != nil {
		t.Fatalf("apply org-2: %v", err)
	}

	org1, err := repo.List(ctx, "org-1")
	if err != nil {
		t.Fatalf("list org-1: %v", err)
	}
	if len(org1) != 1 || org1[0].Value != `"tron"` {
		t.Fatalf("org-1 options = %+v, want only tron", org1)
	}
}

// TestMigrationBackfillsLegacyColumns is the S2 guarantee: the fixed columns on
// an existing organization_settings row are copied into the option table once,
// so a deployed database keeps the defaults its members were already inheriting.
func TestMigrationBackfillsLegacyColumns(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	// Apply every migration before 106, seed a legacy row, then apply 106, which
	// creates the option table and backfills it.
	var target Migration

	for _, m := range migrations {
		if m.Version == 106 {
			target = m

			break
		}
		applyTx(t, db, m)
	}
	if target.Apply == nil {
		t.Fatal("migration 106 not found")
	}

	now := time.Now().Unix()
	if _, err := db.Exec(
		`INSERT INTO organizations (id, name, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"org-1", "Org One", "user-1", now, now,
	); err != nil {
		t.Fatalf("seed org: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO organization_settings (id, organization_id, timezone, date_format, alert_cooldown_minutes, theme, week_start, default_thresholds, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"settings-1", "org-1", "Europe/Berlin", "DD/MM/YYYY", 15, "tron", "monday", "{}", now, now,
	); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	applyTx(t, db, target)

	repo := NewSettingsOptionRepository(db)
	options, err := repo.List(context.Background(), "org-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	got := make(map[string]string, len(options))
	for _, o := range options {
		got[o.Key] = o.Value
	}

	want := map[string]string{
		"theme":       `"tron"`,
		"timezone":    `"Europe/Berlin"`,
		"date_format": `"DD/MM/YYYY"`,
		"week_start":  `"monday"`,
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s backfilled as %q, want %q", key, got[key], value)
		}
	}
}
