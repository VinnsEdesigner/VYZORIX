package organization

import (
	"context"
	"errors"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

func newOptionService(t *testing.T) (*OrganizationSettingsService, *storage.SQLite) {
	t.Helper()
	s := setupOrgSettingsTestDB(t)
	seedOrg(t, s)
	svc := NewOrganizationSettingsService(
		storage.NewOrganizationSettingsRepository(s.DB()),
		storage.NewSettingsOptionRepository(s.DB()),
		nil,
		nil,
	)
	return svc, s
}

// TestUpdatePreferenceOptions_UpsertsAndClears proves the write path: a set key
// is readable back, and a cleared key leaves no option so the cascade inherits
// from the next tier rather than storing a meaningless value.
func TestUpdatePreferenceOptions_UpsertsAndClears(t *testing.T) {
	svc, _ := newOptionService(t)
	ctx := context.Background()

	changes, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{
		"density":  "compact",
		"timezone": "Europe/Berlin",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("got %d changes, want 2", len(changes))
	}
	if c := changes["density"]; !c.IsSet || c.New != "compact" || c.HadOld {
		t.Errorf("density change = %+v, want set from unset", c)
	}

	got, err := svc.GetPreferenceOptions(ctx, "org-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got["density"] != "compact" {
		t.Errorf("density = %v, want compact", got["density"])
	}

	// Clearing sends an empty value; the option must be gone, not stored as "".
	if _, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{"density": ""}); err != nil {
		t.Fatalf("clear: %v", err)
	}

	after, err := svc.GetPreferenceOptions(ctx, "org-1")
	if err != nil {
		t.Fatalf("get after clear: %v", err)
	}
	if _, present := after["density"]; present {
		t.Error("density should be absent after being cleared")
	}
	if after["timezone"] != "Europe/Berlin" {
		t.Errorf("timezone = %v, want it untouched", after["timezone"])
	}
}

// TestUpdatePreferenceOptions_RejectsUnknownKey is S5 on the org tier: an unknown
// key is refused before anything is written, so the two tiers accept exactly the
// same vocabulary.
func TestUpdatePreferenceOptions_RejectsUnknownKey(t *testing.T) {
	svc, _ := newOptionService(t)
	ctx := context.Background()

	_, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{"not_a_setting": "x"})
	if err == nil {
		t.Fatal("expected an unknown key to be rejected")
	}
	if !errors.Is(err, auth.ErrValidationError) {
		t.Fatalf("error %v does not wrap ErrValidationError", err)
	}

	// A rejected write must not have stored the key or any sibling.
	got, err := svc.GetPreferenceOptions(ctx, "org-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("a rejected update wrote %v", got)
	}
}

// TestUpdatePreferenceOptions_RejectsWrongKind proves a value of the wrong kind
// is refused, so a boolean key cannot be given a string.
func TestUpdatePreferenceOptions_RejectsWrongKind(t *testing.T) {
	svc, _ := newOptionService(t)

	_, err := svc.UpdatePreferenceOptions(context.Background(), "org-1", "op-1", map[string]any{
		"reduce_motion": "yes",
	})
	if !errors.Is(err, auth.ErrValidationError) {
		t.Fatalf("error %v does not wrap ErrValidationError", err)
	}
}

// TestOrgPreferenceDefaults_EveryKind proves the org tier returns decoded values,
// not strings, so a boolean or integer default can be inherited.
func TestOrgPreferenceDefaults_EveryKind(t *testing.T) {
	svc, _ := newOptionService(t)
	ctx := context.Background()

	if _, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{
		"reduce_motion":   true,
		"table_page_size": 100,
	}); err != nil {
		t.Fatalf("update: %v", err)
	}

	defaults, err := svc.OrgPreferenceDefaults(ctx, "org-1")
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if defaults["reduce_motion"] != true {
		t.Errorf("reduce_motion = %v (%T), want true", defaults["reduce_motion"], defaults["reduce_motion"])
	}
	if defaults["table_page_size"] != float64(100) {
		t.Errorf("table_page_size = %v (%T), want 100", defaults["table_page_size"], defaults["table_page_size"])
	}
}

// TestLegacyUpdateSettingsMirrorsOptions is the S2 convergence guarantee: saving
// through the old fixed-column endpoint changes what members inherit, because the
// columns are mirrored into the option table the cascade reads.
func TestLegacyUpdateSettingsMirrorsOptions(t *testing.T) {
	svc, _ := newOptionService(t)
	ctx := context.Background()

	theme := "tron"
	tz := "Europe/Stockholm"
	if _, err := svc.UpdateSettings(ctx, "org-1", &organization.UpdateOrganizationSettingsRequest{
		Theme:    &theme,
		Timezone: &tz,
	}); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	options, err := svc.GetPreferenceOptions(ctx, "org-1")
	if err != nil {
		t.Fatalf("get options: %v", err)
	}
	if options["theme"] != "tron" {
		t.Errorf("theme option = %v, want tron", options["theme"])
	}
	if options["timezone"] != "Europe/Stockholm" {
		t.Errorf("timezone option = %v, want Europe/Stockholm", options["timezone"])
	}

	// Clearing a legacy column must clear the option too.
	empty := ""
	if _, err := svc.UpdateSettings(ctx, "org-1", &organization.UpdateOrganizationSettingsRequest{Theme: &empty}); err != nil {
		t.Fatalf("clear theme: %v", err)
	}
	after, err := svc.GetPreferenceOptions(ctx, "org-1")
	if err != nil {
		t.Fatalf("get options after clear: %v", err)
	}
	if _, present := after["theme"]; present {
		t.Error("clearing the legacy theme column should remove the theme option")
	}
}

// TestSetEnforcedPreferences_RequiresValueAndEnforceableKey is E3/E4 at the
// service boundary: an organisation may only lock a key it has set, and only if
// the key is enforceable. Both refusals must leave the option unlocked.
func TestSetEnforcedPreferences_RequiresValueAndEnforceableKey(t *testing.T) {
	svc, _ := newOptionService(t)
	ctx := context.Background()

	// A key with no value cannot be locked.
	if err := svc.SetEnforcedPreferences(ctx, "org-1", []string{"mask_sensitive"}, true); err == nil {
		t.Fatal("expected enforcing an unset key to be refused")
	}

	// A taste key cannot be locked even when it has a value.
	if _, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{"theme": "tron"}); err != nil {
		t.Fatalf("seed theme: %v", err)
	}
	if err := svc.SetEnforcedPreferences(ctx, "org-1", []string{"theme"}, true); err == nil {
		t.Fatal("expected enforcing a taste key to be refused")
	}

	// A policy-shaped key with a value is accepted.
	if _, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{"mask_sensitive": true}); err != nil {
		t.Fatalf("seed mask_sensitive: %v", err)
	}
	if err := svc.SetEnforcedPreferences(ctx, "org-1", []string{"mask_sensitive"}, true); err != nil {
		t.Fatalf("enforcing a valid key failed: %v", err)
	}

	enforced, err := svc.OrgEnforcedPreferences(ctx, "org-1")
	if err != nil {
		t.Fatalf("enforced: %v", err)
	}
	if !enforced["mask_sensitive"] {
		t.Error("mask_sensitive should be enforced")
	}
	if enforced["theme"] {
		t.Error("theme must not be enforceable")
	}
}

// TestSetEnforcedPreferences_ClearingKeepsTheValue is E5: stopping enforcement
// returns the option to a plain default rather than deleting it.
func TestSetEnforcedPreferences_ClearingKeepsTheValue(t *testing.T) {
	svc, _ := newOptionService(t)
	ctx := context.Background()

	if _, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{"mask_sensitive": true}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := svc.SetEnforcedPreferences(ctx, "org-1", []string{"mask_sensitive"}, true); err != nil {
		t.Fatalf("enforce: %v", err)
	}
	if err := svc.SetEnforcedPreferences(ctx, "org-1", []string{"mask_sensitive"}, false); err != nil {
		t.Fatalf("unenforce: %v", err)
	}

	enforced, err := svc.OrgEnforcedPreferences(ctx, "org-1")
	if err != nil {
		t.Fatalf("enforced: %v", err)
	}
	if enforced["mask_sensitive"] {
		t.Error("mask_sensitive should no longer be enforced")
	}

	options, err := svc.GetPreferenceOptions(ctx, "org-1")
	if err != nil {
		t.Fatalf("options: %v", err)
	}
	if options["mask_sensitive"] != true {
		t.Error("clearing enforcement must keep the value")
	}
}

// TestUpdatePreferenceOptions_KeepsEnforcement proves re-setting a locked value
// does not silently unlock it.
func TestUpdatePreferenceOptions_KeepsEnforcement(t *testing.T) {
	svc, _ := newOptionService(t)
	ctx := context.Background()

	if _, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{"mask_sensitive": true}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := svc.SetEnforcedPreferences(ctx, "org-1", []string{"mask_sensitive"}, true); err != nil {
		t.Fatalf("enforce: %v", err)
	}

	// Edit the value while it is locked.
	if _, err := svc.UpdatePreferenceOptions(ctx, "org-1", "op-1", map[string]any{"mask_sensitive": false}); err != nil {
		t.Fatalf("edit: %v", err)
	}

	enforced, err := svc.OrgEnforcedPreferences(ctx, "org-1")
	if err != nil {
		t.Fatalf("enforced: %v", err)
	}
	if !enforced["mask_sensitive"] {
		t.Error("editing a locked value must not unlock it")
	}
}
