package audit

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// volumeTestRepo builds a repository over an in-memory audit_logs table.
func volumeTestRepo(t *testing.T) *Repository {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.Exec(`
CREATE TABLE audit_logs (
id TEXT PRIMARY KEY, user_id TEXT, org_id TEXT, action TEXT NOT NULL,
details TEXT, resource_type TEXT, resource_id TEXT, ip_address TEXT,
user_agent TEXT, metadata TEXT, result TEXT, created_at INTEGER NOT NULL,
trace_id TEXT, risk_tier TEXT, actor_type TEXT, actor_email TEXT,
old_value TEXT, new_value TEXT, message TEXT
)`)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	return NewRepository(db)
}

func seedVolume(t *testing.T, repo *Repository, entries []Entry) {
	t.Helper()

	for i := range entries {
		if err := repo.Log(context.Background(), &entries[i]); err != nil {
			t.Fatalf("log: %v", err)
		}
	}
}

// TestVolumeBucketsByResult proves the aggregation groups into time buckets and splits each
// bucket by the requested series, which is the whole shape a stacked chart needs.
func TestVolumeBucketsByResult(t *testing.T) {
	repo := volumeTestRepo(t)
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	seedVolume(t, repo, []Entry{
		{ID: "a", UserID: "u-1", Action: ActionLoginSuccess, Result: ResultSuccess, CreatedAt: base},
		{ID: "b", UserID: "u-1", Action: ActionLoginFailed, Result: ResultFailure, CreatedAt: base.Add(10 * time.Second)},
		{ID: "c", UserID: "u-1", Action: ActionLoginSuccess, Result: ResultSuccess, CreatedAt: base.Add(2 * time.Minute)},
	})

	got, err := repo.Volume(context.Background(), Query{UserID: "u-1"}, VolumeByResult, 60_000)
	if err != nil {
		t.Fatalf("Volume: %v", err)
	}

	if got.Total != 3 {
		t.Fatalf("Total = %d, want 3", got.Total)
	}
	if len(got.Buckets) != 2 {
		t.Fatalf("buckets = %d, want 2", len(got.Buckets))
	}
	if got.Buckets[0].Counts["success"] != 1 || got.Buckets[0].Counts["failure"] != 1 {
		t.Fatalf("bucket 0 counts = %v", got.Buckets[0].Counts)
	}
	if got.Buckets[1].Counts["success"] != 1 {
		t.Fatalf("bucket 1 counts = %v", got.Buckets[1].Counts)
	}
	if got.Max != 2 {
		t.Fatalf("Max = %d, want 2", got.Max)
	}
	// Largest series first, so the legend is stable and meaningful.
	if len(got.Series) != 2 || got.Series[0] != "success" {
		t.Fatalf("Series = %v, want success first", got.Series)
	}
}

// TestVolumeHonoursScopeAndFilters proves the histogram cannot describe rows the table would
// not show: an org filter and a result filter must both apply.
func TestVolumeHonoursScopeAndFilters(t *testing.T) {
	repo := volumeTestRepo(t)
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	seedVolume(t, repo, []Entry{
		{ID: "a", OrgID: "org-1", Action: ActionLoginSuccess, Result: ResultSuccess, CreatedAt: base},
		{ID: "b", OrgID: "org-1", Action: ActionLoginFailed, Result: ResultFailure, CreatedAt: base},
		{ID: "c", OrgID: "org-2", Action: ActionLoginSuccess, Result: ResultSuccess, CreatedAt: base},
	})

	got, err := repo.Volume(context.Background(), Query{OrgID: "org-1", Result: ResultFailure}, VolumeByResult, 60_000)
	if err != nil {
		t.Fatalf("Volume: %v", err)
	}

	if got.Total != 1 {
		t.Fatalf("Total = %d, want 1 (org-1 failure only)", got.Total)
	}
}

// TestVolumeFillsGaps proves a quiet bucket inside a bounded window is still emitted, so a
// chart does not draw a busy period next to a busy period across a silent gap.
func TestVolumeFillsGaps(t *testing.T) {
	repo := volumeTestRepo(t)
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	seedVolume(t, repo, []Entry{
		{ID: "a", UserID: "u-1", Action: ActionLoginSuccess, Result: ResultSuccess, CreatedAt: base},
		{ID: "b", UserID: "u-1", Action: ActionLoginSuccess, Result: ResultSuccess, CreatedAt: base.Add(4 * time.Minute)},
	})

	got, err := repo.Volume(context.Background(), Query{
		UserID:    "u-1",
		StartTime: base,
		EndTime:   base.Add(5 * time.Minute),
	}, VolumeByResult, 60_000)
	if err != nil {
		t.Fatalf("Volume: %v", err)
	}

	if len(got.Buckets) != 6 {
		t.Fatalf("buckets = %d, want 6 contiguous", len(got.Buckets))
	}
	if got.Buckets[1].Total != 0 {
		t.Fatalf("bucket 1 total = %d, want 0 for the quiet minute", got.Buckets[1].Total)
	}
	if got.Total != 2 {
		t.Fatalf("Total = %d, want 2", got.Total)
	}
}

// TestVolumeUnknownDimensionFallsBack proves an invalid dimension cannot reach the SQL text;
// the repository uses the default instead.
func TestVolumeUnknownDimensionFallsBack(t *testing.T) {
	repo := volumeTestRepo(t)
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	seedVolume(t, repo, []Entry{
		{ID: "a", UserID: "u-1", Action: ActionLoginSuccess, Result: ResultSuccess, CreatedAt: base},
	})

	got, err := repo.Volume(context.Background(), Query{UserID: "u-1"}, VolumeSeriesBy("1=1; DROP TABLE audit_logs"), 60_000)
	if err != nil {
		t.Fatalf("Volume: %v", err)
	}
	if got.Total != 1 {
		t.Fatalf("Total = %d, want 1", got.Total)
	}
	if len(got.Series) != 1 || got.Series[0] != "success" {
		t.Fatalf("Series = %v, want [success] from the default dimension", got.Series)
	}
}
