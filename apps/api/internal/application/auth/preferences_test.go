package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	_ "github.com/mattn/go-sqlite3"
)

func setupPrefsTestDB(t *testing.T) (*storage.UserRepository, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	// The columns the real schema has and SavePreferencesRaw writes. A fixture that
	// omits updated_at/created_at passes only until the insert supplies them.
	_, err = db.Exec(`CREATE TABLE user_settings (user_id TEXT PRIMARY KEY, risk_warn INTEGER DEFAULT 70, risk_crit INTEGER DEFAULT 85, thermal_warn INTEGER DEFAULT 45, thermal_crit INTEGER DEFAULT 50, buffer_warn INTEGER DEFAULT 30, buffer_crit INTEGER DEFAULT 15, preferences TEXT DEFAULT '{}', updated_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL DEFAULT 0)`)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	repo := storage.NewUserRepository(db)
	return repo, db
}

func TestGetPreferences_NoData_ReturnsDefaults(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	svc := NewClientSettingsService(repo, nil)
	ctx := context.Background()

	prefs, err := svc.GetPreferences(ctx, "op-nonexistent")
	if err != nil {
		t.Fatalf("expected nil error for missing operator, got: %v", err)
	}
	// The theme is deliberately NOT defaulted here: an absent theme means
	// "inherit", so the cascade can fall through to the org or system default.
	// Defaulting it would make every user look like they chose dark.
	if _, exists := prefs["theme"]; exists {
		t.Errorf("theme must be absent when unset, got %v", prefs["theme"])
	}
	if prefs["language"] != "en" {
		t.Errorf("expected default language 'en', got %v", prefs["language"])
	}
}

// fakeOrgPrefs is a stub OrgPreferenceSource for the cascade tests. It returns
// the same map for every organisation, which is enough to exercise precedence.
type fakeOrgPrefs struct {
	err      error
	defaults map[string]any
	enforced map[string]bool
}

func (f fakeOrgPrefs) OrgPreferenceDefaults(_ context.Context, _ string) (map[string]any, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.defaults == nil {
		return map[string]any{}, nil
	}
	return f.defaults, nil
}

func (f fakeOrgPrefs) OrgEnforcedPreferences(_ context.Context, _ string) (map[string]bool, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.enforced == nil {
		return map[string]bool{}, nil
	}
	return f.enforced, nil
}

func TestResolveTheme_Cascade(t *testing.T) {
	tests := []struct {
		org     OrgPreferenceSource
		name    string
		userSet string // "" = leave unset
		orgID   string
		want    string
	}{
		{name: "user wins over org", userSet: "light", orgID: "org-1", org: fakeOrgPrefs{defaults: map[string]any{"theme": "tron"}}, want: "light"},
		{name: "org used when user unset", orgID: "org-1", org: fakeOrgPrefs{defaults: map[string]any{"theme": "tron"}}, want: "tron"},
		{name: "system default when both unset", orgID: "org-1", org: fakeOrgPrefs{}, want: DefaultTheme},
		{name: "no org selected falls to default", want: DefaultTheme},
		{name: "no org source falls to default", orgID: "org-1", want: DefaultTheme},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo, db := setupPrefsTestDB(t)
			defer db.Close()
			svc := NewClientSettingsService(repo, tc.org)
			ctx := context.Background()

			if tc.userSet != "" {
				if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"theme": tc.userSet}); err != nil {
					t.Fatalf("seed user theme: %v", err)
				}
			}

			got, err := svc.ResolveTheme(ctx, "op-1", tc.orgID)
			if err != nil {
				t.Fatalf("ResolveTheme: %v", err)
			}
			if got != tc.want {
				t.Errorf("ResolveTheme = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveTheme_ClearingUserThemeFallsThroughToOrg(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	svc := NewClientSettingsService(repo, fakeOrgPrefs{defaults: map[string]any{"theme": "burgundy"}})
	ctx := context.Background()

	// Set then clear: an empty string must delete the key, not store "".
	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"theme": "light"}); err != nil {
		t.Fatalf("set: %v", err)
	}
	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"theme": ""}); err != nil {
		t.Fatalf("clear: %v", err)
	}

	got, err := svc.ResolveTheme(ctx, "op-1", "org-1")
	if err != nil {
		t.Fatalf("ResolveTheme: %v", err)
	}
	if got != "burgundy" {
		t.Errorf("after clearing the user theme, expected the org default, got %q", got)
	}
}

func TestUpdatePreferences_ThenGet(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	svc := NewClientSettingsService(repo, nil)
	ctx := context.Background()

	updates := map[string]any{
		"theme":            "light",
		"refresh_interval": 60,
	}
	_, err := svc.UpdatePreferences(ctx, "op-1", updates)
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	prefs, err := svc.GetPreferences(ctx, "op-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if prefs["theme"] != "light" {
		t.Errorf("expected theme 'light', got %v", prefs["theme"])
	}
	if prefs["refresh_interval"] != float64(60) {
		t.Errorf("expected refresh_interval float64(60), got %v (%T)", prefs["refresh_interval"], prefs["refresh_interval"])
	}
	if prefs["language"] != "en" {
		t.Errorf("expected default language 'en' to be merged in, got %v", prefs["language"])
	}
}

// TestUpdatePreferences_RejectsUnknownKey is the allowlist guarantee: a key
// outside preferenceSchema is refused rather than persisted, so an
// authenticated caller cannot grow the stored document with arbitrary keys.
func TestUpdatePreferences_RejectsUnknownKey(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	svc := NewClientSettingsService(repo, nil)
	ctx := context.Background()

	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"custom_key": "custom_value"}); err == nil {
		t.Fatal("expected an unknown key to be rejected")
	} else if !errors.Is(err, ErrValidationError) {
		t.Fatalf("error %v does not wrap ErrValidationError", err)
	}
}

// TestUpdatePreferences_ClearsKey proves an empty value unsets an allowed key so
// the next tier in the cascade applies.
func TestUpdatePreferences_ClearsKey(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	svc := NewClientSettingsService(repo, nil)
	ctx := context.Background()

	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"theme": "tron"}); err != nil {
		t.Fatalf("set theme: %v", err)
	}
	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"theme": ""}); err != nil {
		t.Fatalf("clear theme: %v", err)
	}

	raw, _ := repo.GetPreferencesRaw(ctx, "op-1")
	if raw == "" {
		t.Fatal("expected raw preferences to be saved")
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, exists := stored["theme"]; exists {
		t.Error("theme should be absent in stored JSON after an empty update")
	}
}

// TestResolvePreferences_Cascade covers the general resolver: a user value wins,
// an unset user value inherits the organisation default, and the resolved value
// names the tier that supplied it.
func TestResolvePreferences_Cascade(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	ctx := context.Background()

	org := fakeOrgPrefs{defaults: map[string]any{
		"theme":       "tron",
		"timezone":    "Europe/Berlin",
		"date_format": "DD/MM/YYYY",
		"week_start":  "monday",
	}}
	svc := NewClientSettingsService(repo, org)

	// The user sets only the theme; everything else must inherit.
	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"theme": "light"}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, err := svc.ResolvePreferences(ctx, "op-1", "org-1")
	if err != nil {
		t.Fatalf("ResolvePreferences: %v", err)
	}

	want := map[string]struct {
		value  any
		source PreferenceSource
	}{
		"theme":       {"light", SourceUser},
		"timezone":    {"Europe/Berlin", SourceOrganization},
		"date_format": {"DD/MM/YYYY", SourceOrganization},
		"week_start":  {"monday", SourceOrganization},
	}
	for k, w := range want {
		r, ok := got[k]
		if !ok {
			t.Errorf("%s missing from resolved set", k)

			continue
		}
		if r.Value != w.value {
			t.Errorf("%s = %v, want %v", k, r.Value, w.value)
		}
		if r.Source != w.source {
			t.Errorf("%s source = %q, want %q", k, r.Source, w.source)
		}
	}
}

// TestResolvePreferences_CarriesEveryValueKind is the C2 guarantee: a boolean,
// an integer and a string list set at the organisation tier are inherited
// exactly as a string is. The old resolver only carried strings, so these would
// have been stored and silently dropped.
func TestResolvePreferences_CarriesEveryValueKind(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	ctx := context.Background()

	org := fakeOrgPrefs{defaults: map[string]any{
		"reduce_motion":     true,
		"table_page_size":   float64(50), // JSON numbers decode as float64
		"step_up_actions":   []any{"api-keys", "sessions"},
		"always_show_focus": false,
	}}
	svc := NewClientSettingsService(repo, org)

	got, err := svc.ResolvePreferences(ctx, "op-1", "org-1")
	if err != nil {
		t.Fatalf("ResolvePreferences: %v", err)
	}

	if r := got["reduce_motion"]; r.Value != true || r.Source != SourceOrganization {
		t.Errorf("reduce_motion = %+v, want true from organization", r)
	}
	if r := got["table_page_size"]; r.Value != float64(50) || r.Source != SourceOrganization {
		t.Errorf("table_page_size = %+v, want 50 from organization", r)
	}
	if r := got["step_up_actions"]; r.Source != SourceOrganization {
		t.Errorf("step_up_actions source = %q, want organization", r.Source)
	} else if list, ok := r.Value.([]any); !ok || len(list) != 2 {
		t.Errorf("step_up_actions = %v, want a two-element list", r.Value)
	}
	// A false boolean is a real value, not "unset": it must be inherited, not skipped.
	if r := got["always_show_focus"]; r.Value != false || r.Source != SourceOrganization {
		t.Errorf("always_show_focus = %+v, want false from organization", r)
	}
}

// TestResolvePreferences_EmptyOrgSkipsTier is C5: a user with no organisation
// still resolves their own values and the system default rather than failing.
func TestResolvePreferences_EmptyOrgSkipsTier(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	ctx := context.Background()

	svc := NewClientSettingsService(repo, fakeOrgPrefs{err: errors.New("must not be called")})
	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"density": "compact"}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, err := svc.ResolvePreferences(ctx, "op-1", "")
	if err != nil {
		t.Fatalf("ResolvePreferences: %v", err)
	}
	if r := got["density"]; r.Value != "compact" || r.Source != SourceUser {
		t.Errorf("density = %+v, want compact from user", r)
	}
	if r := got["theme"]; r.Value != DefaultTheme || r.Source != SourceSystem {
		t.Errorf("theme = %+v, want %q from system", r, DefaultTheme)
	}
}

// TestResolvePreferences_DefaultsWhenNothingSet is the empty case: neither tier
// sets anything, so only the theme carries a value (the system default) and every
// other key is absent rather than invented.
func TestResolvePreferences_DefaultsWhenNothingSet(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()

	svc := NewClientSettingsService(repo, fakeOrgPrefs{})
	got, err := svc.ResolvePreferences(context.Background(), "op-1", "org-1")
	if err != nil {
		t.Fatalf("ResolvePreferences: %v", err)
	}

	theme, ok := got["theme"]
	if !ok || theme.Value != DefaultTheme || theme.Source != SourceSystem {
		t.Errorf("theme = %+v, want %q from system", theme, DefaultTheme)
	}
	for _, k := range []string{"timezone", "date_format", "week_start", "density"} {
		if _, present := got[k]; present {
			t.Errorf("%s should be absent when neither tier sets it, got %+v", k, got[k])
		}
	}
}

// TestResolvePreferences_EnforcedBeatsUser is the E2 guarantee: an enforced
// organisation value overrides the member's own choice, and says so.
func TestResolvePreferences_EnforcedBeatsUser(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	ctx := context.Background()

	org := fakeOrgPrefs{
		defaults: map[string]any{"mask_sensitive": true},
		enforced: map[string]bool{"mask_sensitive": true},
	}
	svc := NewClientSettingsService(repo, org)

	// The member explicitly opted out; the organisation's lock wins anyway.
	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"mask_sensitive": false}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, err := svc.ResolvePreferences(ctx, "op-1", "org-1")
	if err != nil {
		t.Fatalf("ResolvePreferences: %v", err)
	}

	r := got["mask_sensitive"]
	if r.Value != true {
		t.Errorf("mask_sensitive = %v, want the enforced true", r.Value)
	}
	if !r.Enforced {
		t.Error("mask_sensitive should report enforced=true")
	}
	if r.Source != SourceOrganization {
		t.Errorf("source = %q, want organization", r.Source)
	}
}

// TestResolvePreferences_UnenforcedIsOverridable is the E5 guarantee: the same
// value without the flag is a default the member may replace.
func TestResolvePreferences_UnenforcedIsOverridable(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	ctx := context.Background()

	org := fakeOrgPrefs{defaults: map[string]any{"mask_sensitive": true}}
	svc := NewClientSettingsService(repo, org)

	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"mask_sensitive": false}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, err := svc.ResolvePreferences(ctx, "op-1", "org-1")
	if err != nil {
		t.Fatalf("ResolvePreferences: %v", err)
	}

	r := got["mask_sensitive"]
	if r.Value != false {
		t.Errorf("mask_sensitive = %v, want the member's false", r.Value)
	}
	if r.Enforced {
		t.Error("an unenforced default must not report enforced")
	}
	if r.Source != SourceUser {
		t.Errorf("source = %q, want user", r.Source)
	}
}

// TestResolvePreferences_EnforcedWithNoValueIsIgnored guards the "lock on
// nothing" case: a flag with no value must not resolve to anything.
func TestResolvePreferences_EnforcedWithNoValueIsIgnored(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	ctx := context.Background()

	org := fakeOrgPrefs{enforced: map[string]bool{"mask_sensitive": true}}
	svc := NewClientSettingsService(repo, org)

	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"mask_sensitive": true}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, err := svc.ResolvePreferences(ctx, "op-1", "org-1")
	if err != nil {
		t.Fatalf("ResolvePreferences: %v", err)
	}

	// The member's own value applies; the empty lock does not fabricate one.
	r := got["mask_sensitive"]
	if r.Source != SourceUser || r.Value != true || r.Enforced {
		t.Errorf("mask_sensitive = %+v, want the user's true, not enforced", r)
	}
}

// TestResolvePreferences_EnforcedOtherKeyDoesNotLeak proves enforcement is per
// key: locking one setting must not lock the one next to it.
func TestResolvePreferences_EnforcedOtherKeyDoesNotLeak(t *testing.T) {
	repo, db := setupPrefsTestDB(t)
	defer db.Close()
	ctx := context.Background()

	org := fakeOrgPrefs{
		defaults: map[string]any{"mask_sensitive": true, "idle_timeout_minutes": float64(15)},
		enforced: map[string]bool{"mask_sensitive": true},
	}
	svc := NewClientSettingsService(repo, org)

	if _, err := svc.UpdatePreferences(ctx, "op-1", map[string]any{"idle_timeout_minutes": 60}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, err := svc.ResolvePreferences(ctx, "op-1", "org-1")
	if err != nil {
		t.Fatalf("ResolvePreferences: %v", err)
	}

	if r := got["idle_timeout_minutes"]; r.Source != SourceUser || r.Enforced {
		t.Errorf("idle_timeout_minutes = %+v, want the user's value, not enforced", r)
	}
}
