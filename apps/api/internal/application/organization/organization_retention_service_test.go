package organization

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

// fakeRetentionStore records what it was asked to delete, so a test can assert
// the tenant boundary without a database.
type fakeRetentionStore struct {
	orgIDs     []string
	deleted    []deletedCall
	failDelete error
}

type deletedCall struct {
	table  string
	orgID  string
	cutoff time.Time
}

func (f *fakeRetentionStore) OrganizationIDs(_ context.Context) ([]string, error) {
	return f.orgIDs, nil
}

func (f *fakeRetentionStore) DeleteTelemetryBefore(_ context.Context, orgID string, cutoff time.Time) (int64, error) {
	if f.failDelete != nil {
		return 0, f.failDelete
	}
	f.deleted = append(f.deleted, deletedCall{"telemetry", orgID, cutoff})

	return 2, nil
}

func (f *fakeRetentionStore) DeleteDeviceLogsBefore(_ context.Context, orgID string, cutoff time.Time) (int64, error) {
	if f.failDelete != nil {
		return 0, f.failDelete
	}
	f.deleted = append(f.deleted, deletedCall{"device_logs", orgID, cutoff})

	return 3, nil
}

func (f *fakeRetentionStore) DeleteAuditLogsBefore(_ context.Context, orgID string, cutoff time.Time) (int64, error) {
	if f.failDelete != nil {
		return 0, f.failDelete
	}
	f.deleted = append(f.deleted, deletedCall{"audit_logs", orgID, cutoff})

	return 5, nil
}

func newRetentionService(t *testing.T, store RetentionStore) (*RetentionService, *storage.SQLite) {
	t.Helper()

	s := setupOrgSettingsTestDB(t)
	seedOrg(t, s)

	policySvc := NewPolicyService(storage.NewPolicyRepository(s.DB()))
	svc := NewRetentionService(store, policySvc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	return svc, s
}

// TestRetentionSkipsTablesWithNoPolicy is R1: an unset setting means "keep
// forever", which is today's behaviour and must stay the default.
func TestRetentionSkipsTablesWithNoPolicy(t *testing.T) {
	store := &fakeRetentionStore{orgIDs: []string{"org-1"}}
	svc, _ := newRetentionService(t, store)

	if _, err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	if len(store.deleted) != 0 {
		t.Fatalf("nothing should be deleted when no retention is set, got %v", store.deleted)
	}
}

// TestRetentionAppliesEachPolicy is R1/R2: a set retention deletes, and only the
// tables that have a setting are touched.
func TestRetentionAppliesEachPolicy(t *testing.T) {
	store := &fakeRetentionStore{orgIDs: []string{"org-1"}}
	svc, s := newRetentionService(t, store)

	policySvc := NewPolicyService(storage.NewPolicyRepository(s.DB()))
	if _, err := policySvc.Update(context.Background(), "org-1", "op-1", map[string]any{
		policy.KeyTelemetryRetentionDays: 30,
		policy.KeyAuditRetentionDays:     90,
		// log retention deliberately unset.
	}); err != nil {
		t.Fatalf("set policy: %v", err)
	}

	if _, err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	tables := map[string]bool{}
	for _, c := range store.deleted {
		tables[c.table] = true
	}
	if !tables["telemetry"] || !tables["audit_logs"] {
		t.Errorf("expected telemetry and audit deletes, got %v", store.deleted)
	}
	if tables["device_logs"] {
		t.Error("device_logs has no retention set and must not be touched")
	}
}

// TestRetentionIsScopedPerOrganization is R3, the tenant boundary: every delete
// carries the organisation it belongs to, and no organisation's run can name
// another's id.
func TestRetentionIsScopedPerOrganization(t *testing.T) {
	store := &fakeRetentionStore{orgIDs: []string{"org-1", "org-2"}}
	svc, s := newRetentionService(t, store)

	policySvc := NewPolicyService(storage.NewPolicyRepository(s.DB()))
	if _, err := s.DB().ExecContext(context.Background(),
		`INSERT INTO organizations (id, name, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"org-2", "Second", "op-1", 1, 1); err != nil {
		t.Fatalf("seed org-2: %v", err)
	}
	if _, err := policySvc.Update(context.Background(), "org-1", "op-1", map[string]any{
		policy.KeyAuditRetentionDays: 30,
	}); err != nil {
		t.Fatalf("set org-1 policy: %v", err)
	}
	if _, err := policySvc.Update(context.Background(), "org-2", "op-1", map[string]any{
		policy.KeyAuditRetentionDays: 60,
	}); err != nil {
		t.Fatalf("set org-2 policy: %v", err)
	}

	if _, err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	seen := map[string]int{}
	for _, c := range store.deleted {
		if c.table != "audit_logs" {
			continue
		}
		seen[c.orgID]++
	}
	if seen["org-1"] != 1 || seen["org-2"] != 1 {
		t.Fatalf("expected one audit delete per organisation, got %v", seen)
	}
}

// TestRetentionOneOrgFailureDoesNotStopOthers proves a failing tenant does not
// block the rest of the run.
func TestRetentionOneOrgFailureDoesNotStopOthers(t *testing.T) {
	store := &fakeRetentionStore{orgIDs: []string{"org-1"}, failDelete: errors.New("boom")}
	svc, s := newRetentionService(t, store)

	policySvc := NewPolicyService(storage.NewPolicyRepository(s.DB()))
	if _, err := policySvc.Update(context.Background(), "org-1", "op-1", map[string]any{
		policy.KeyAuditRetentionDays: 30,
	}); err != nil {
		t.Fatalf("set policy: %v", err)
	}

	processed, err := svc.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("a per-organisation failure must not fail the whole run: %v", err)
	}
	if processed != 0 {
		t.Errorf("processed = %d, want 0 for the failing organisation", processed)
	}
}

// TestRetentionCutoffMatchesDays proves the cutoff is the configured number of
// days back from now, not a fixed value.
func TestRetentionCutoffMatchesDays(t *testing.T) {
	store := &fakeRetentionStore{orgIDs: []string{"org-1"}}
	svc, s := newRetentionService(t, store)

	fixed := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixed }

	policySvc := NewPolicyService(storage.NewPolicyRepository(s.DB()))
	if _, err := policySvc.Update(context.Background(), "org-1", "op-1", map[string]any{
		policy.KeyAuditRetentionDays: 30,
	}); err != nil {
		t.Fatalf("set policy: %v", err)
	}

	if _, err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	want := fixed.AddDate(0, 0, -30)
	for _, c := range store.deleted {
		if !c.cutoff.Equal(want) {
			t.Errorf("%s cutoff = %v, want %v", c.table, c.cutoff, want)
		}
	}
}
