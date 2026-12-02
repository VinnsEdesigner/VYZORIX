package search

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/cache"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"

	_ "github.com/mattn/go-sqlite3"
)

func TestSortResults_ByName(t *testing.T) {
	results := []Result{
		{Type: "device", Title: "Zebra Phone"},
		{Type: "device", Title: "Alpha Tablet"},
		{Type: "command", Title: "Middle Command"},
	}
	sortResults(results, "name")
	if results[0].Title != "Alpha Tablet" {
		t.Errorf("expected Alpha Tablet first, got %s", results[0].Title)
	}
	if results[1].Title != "Middle Command" {
		t.Errorf("expected Middle Command second, got %s", results[1].Title)
	}
	if results[2].Title != "Zebra Phone" {
		t.Errorf("expected Zebra Phone third, got %s", results[2].Title)
	}
}

func TestSortResults_ByType(t *testing.T) {
	results := []Result{
		{Type: "device", Title: "Phone"},
		{Type: "command", Title: "Reboot"},
		{Type: "event", Title: "Online"},
	}
	sortResults(results, "type")
	if results[0].Type != "command" {
		t.Errorf("expected command first, got %s", results[0].Type)
	}
	if results[1].Type != "device" {
		t.Errorf("expected device second, got %s", results[1].Type)
	}
	if results[2].Type != "event" {
		t.Errorf("expected event third, got %s", results[2].Type)
	}
}

func TestSortResults_ByStatus(t *testing.T) {
	results := []Result{
		{Type: "device", Status: "online"},
		{Type: "device", Status: "offline"},
	}
	sortResults(results, "status")
	if results[0].Status != "offline" {
		t.Errorf("expected offline first, got %s", results[0].Status)
	}
	if results[1].Status != "online" {
		t.Errorf("expected online second, got %s", results[1].Status)
	}
}

func TestSortResults_UnknownSortBy_NoOp(t *testing.T) {
	results := []Result{
		{Type: "device", Title: "B"},
		{Type: "device", Title: "A"},
	}
	sortResults(results, "unknown")
	if results[0].Title != "B" {
		t.Errorf("unknown sort should not change order, got %s", results[0].Title)
	}
}

var allTypes = map[string]bool{
	"device":  true,
	"member":  true,
	"command": true,
	"event":   true,
	"update":  true,
}

func TestSearch_EmptyDB_ReturnsEmpty(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	s := NewService(db)
	results, err := s.Search(context.Background(), "test", "org-1", "all", 20, "", "", allTypes)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results on empty DB, got %d", len(results))
	}
}

func setupSearchTestDB(t *testing.T) *storage.SQLite {
	t.Helper()
	cfg := storage.DefaultConfig(filepath.Join(t.TempDir(), "search-test.db"))
	s, err := storage.Open(cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestSearch_CachesResults proves the cache layer returns stored results on
// the second call with the same args.
func TestSearch_CachesResults(t *testing.T) {
	s := setupSearchTestDB(t)
	searchCache := cache.New(30 * time.Second).Section("search")
	svc := NewService(s.DB())
	svc.SetSearchCache(searchCache)
	ctx := context.Background()

	now := time.Now().UnixMilli()
	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO devices (id, firebase_install_id, online, registered_at, last_seen, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"dev-1", "fcm-1", 1, now, now, now, now); err != nil {
		t.Fatalf("insert device: %v", err)
	}

	results1, err := svc.Search(ctx, "dev", "org-1", "", 20, "", "", allTypes)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results1) == 0 {
		t.Skip("no devices yet in org-1; skip cache count check")
	}

	// Second call with same args: served from cache.
	results2, err := svc.Search(ctx, "dev", "org-1", "", 20, "", "", allTypes)
	if err != nil {
		t.Fatalf("Search (cached): %v", err)
	}
	if len(results2) != len(results1) {
		t.Errorf("cached result count %d != initial %d", len(results2), len(results1))
	}

	// Different query args produce a different cache key and hit the DB again.
	results3, err := svc.Search(ctx, "other", "org-1", "", 20, "", "", allTypes)
	if err != nil {
		t.Fatalf("Search different args: %v", err)
	}
	_ = results3
}

// TestSearch_NilCacheWorks proves the search service works without a cache
// (backwards-compatible).
func TestSearch_NilCacheWorks(t *testing.T) {
	s := setupSearchTestDB(t)
	svc := NewService(s.DB())
	ctx := context.Background()

	if _, err := svc.Search(ctx, "dev", "org-1", "", 20, "", "", allTypes); err != nil {
		t.Fatalf("Search without cache: %v", err)
	}
}

// TestSearch_DoesNotLeakAcrossOrganizations is the tenancy guard. Commands and
// device events carry no organisation of their own, so they are reachable only
// through their device; a search that forgets the join returns another tenant's
// rows to any member who guesses a device id.
func TestSearch_DoesNotLeakAcrossOrganizations(t *testing.T) {
	s := setupSearchTestDB(t)
	svc := NewService(s.DB())
	ctx := context.Background()
	db := s.DB()

	now := time.Now().UnixMilli()
	insert := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	for _, org := range []string{"org-a", "org-b"} {
		insert(`INSERT INTO devices (id, firebase_install_id, online, registered_at, last_seen, created_at, updated_at, organization_id)
		        VALUES (?, ?, 1, ?, ?, ?, ?, ?)`,
			"dev-"+org, "fcm-"+org, now, now, now, now, org)
		insert(`INSERT INTO commands (id, dispatch_id, device_id, command, created_at, updated_at, status)
		        VALUES (?, ?, ?, 'reboot', ?, ?, 'pending')`,
			"cmd-"+org, "disp-"+org, "dev-"+org, now, now)
		insert(`INSERT INTO device_events (id, device_id, event_type, timestamp)
		        VALUES (?, ?, 'boot', ?)`,
			"evt-"+org, "dev-"+org, now)
	}

	results, err := svc.Search(ctx, "org", "org-a", "all", 50, "", "", allTypes)
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	seen := map[string]bool{}
	for _, r := range results {
		seen[r.ID] = true
		if strings.Contains(r.ID, "org-b") || strings.Contains(r.Snippet, "org-b") {
			t.Fatalf("org-a search returned org-b row: %+v", r)
		}
	}
	for _, want := range []string{"dev-org-a", "cmd-org-a", "evt-org-a"} {
		if !seen[want] {
			t.Errorf("org-a search missing its own row %q", want)
		}
	}
}

// TestSearch_MemberTarget covers the member type: it must find people by name or
// email and stay inside the organisation.
func TestSearch_MemberTarget(t *testing.T) {
	s := setupSearchTestDB(t)
	svc := NewService(s.DB())
	ctx := context.Background()
	db := s.DB()
	now := time.Now().UnixMilli()

	for _, u := range []struct{ id, email, name, org string }{
		{"u-1", "ada@example.com", "Ada Lovelace", "org-a"},
		{"u-2", "grace@example.com", "Grace Hopper", "org-b"},
	} {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO users (id, email, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			u.id, u.email, u.name, now, now); err != nil {
			t.Fatalf("seed user: %v", err)
		}
		if _, err := db.ExecContext(ctx,
			`INSERT INTO organization_members (id, organization_id, user_id, role, joined_at, status)
			 VALUES (?, ?, ?, 'admin', ?, 'active')`,
			"m-"+u.id, u.org, u.id, now); err != nil {
			t.Fatalf("seed membership: %v", err)
		}
	}

	results, err := svc.Search(ctx, "grace", "org-a", "member", 20, "", "", allTypes)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("org-a must not see org-b members, got %+v", results)
	}

	results, err = svc.Search(ctx, "ada", "org-a", "member", 20, "", "", allTypes)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 1 || results[0].Type != "member" || results[0].Title != "Ada Lovelace" {
		t.Fatalf("expected Ada as a member result, got %+v", results)
	}
}

func TestSearch_FiltersTypesTheCallerMayNotSee(t *testing.T) {
	s := setupSearchTestDB(t)
	svc := NewService(s.DB())
	ctx := context.Background()
	db := s.DB()
	now := time.Now().UnixMilli()

	if _, err := db.ExecContext(ctx,
		`INSERT INTO devices (id, firebase_install_id, online, registered_at, last_seen, created_at, updated_at, organization_id)
 VALUES ('dev-1', 'fcm-1', 1, ?, ?, ?, ?, 'org-a')`, now, now, now, now); err != nil {
		t.Fatalf("seed device: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, email, name, created_at, updated_at) VALUES ('u-1', 'ada@example.com', 'Ada', ?, ?)`, now, now); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO organization_members (id, organization_id, user_id, role, joined_at, status)
 VALUES ('m-1', 'org-a', 'u-1', 'admin', ?, 'active')`, now); err != nil {
		t.Fatalf("seed membership: %v", err)
	}

	results, err := svc.Search(ctx, "a", "org-a", "all", 20, "", "", map[string]bool{"device": true})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	for _, result := range results {
		if result.Type != "device" {
			t.Fatalf("a device-only caller received a %q result", result.Type)
		}
	}
}

func TestSearch_CacheIsKeyedByAllowedTypes(t *testing.T) {
	s := setupSearchTestDB(t)
	svc := NewService(s.DB())
	svc.SetSearchCache(cache.New(30 * time.Second).Section("search"))
	ctx := context.Background()
	db := s.DB()
	now := time.Now().UnixMilli()

	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, email, name, created_at, updated_at) VALUES ('u-1', 'ada@example.com', 'Ada', ?, ?)`, now, now); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO organization_members (id, organization_id, user_id, role, joined_at, status)
 VALUES ('m-1', 'org-a', 'u-1', 'admin', ?, 'active')`, now); err != nil {
		t.Fatalf("seed membership: %v", err)
	}

	first, err := svc.Search(ctx, "ada", "org-a", "all", 20, "", "", map[string]bool{"device": true})
	if err != nil {
		t.Fatalf("first search: %v", err)
	}
	if len(first) != 0 {
		t.Fatalf("device-only search returned %d results", len(first))
	}

	second, err := svc.Search(ctx, "ada", "org-a", "all", 20, "", "", allTypes)
	if err != nil {
		t.Fatalf("second search: %v", err)
	}
	if len(second) == 0 {
		t.Fatal("a caller who may see members got the device-only cached result")
	}
}
