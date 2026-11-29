package organization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	configversionapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/configversion"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/configversion"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/theme"
)

// OrganizationSettingsService handles organization settings operations.
type OrganizationSettingsService struct {
	settingsRepo organization.OrganizationSettingsRepository
	optionRepo   organization.SettingsOptionRepository
	orgRepo      organization.OrganizationRepository
	memberRepo   organization.MemberRepository
	versionSvc   *configversionapp.Service
}

// SetVersionService wires the config versioning service for snapshot-on-write.
func (s *OrganizationSettingsService) SetVersionService(v *configversionapp.Service) {
	s.versionSvc = v
}

// NewOrganizationSettingsService creates a new OrganizationSettingsService.
func NewOrganizationSettingsService(
	settingsRepo organization.OrganizationSettingsRepository,
	optionRepo organization.SettingsOptionRepository,
	orgRepo organization.OrganizationRepository,
	memberRepo organization.MemberRepository,
) *OrganizationSettingsService {
	return &OrganizationSettingsService{
		settingsRepo: settingsRepo,
		optionRepo:   optionRepo,
		orgRepo:      orgRepo,
		memberRepo:   memberRepo,
	}
}

// SettingsRepo returns the settings repository for use by other services.
func (s *OrganizationSettingsService) SettingsRepo() organization.OrganizationSettingsRepository {
	return s.settingsRepo
}

// OrgPreferenceDefaults returns the organisation's explicitly-set preference
// options, keyed by preference name. A key the organisation has not set is
// absent, so the resolver falls through to the system default rather than
// treating an empty value as a deliberate choice.
//
// Values are decoded from their stored JSON form, so a boolean, integer or
// string list is inherited exactly as a string is. A value that no longer
// decodes is skipped rather than failing the whole cascade.
func (s *OrganizationSettingsService) OrgPreferenceDefaults(ctx context.Context, orgID string) (map[string]any, error) {
	if orgID == "" || s.optionRepo == nil {
		return map[string]any{}, nil
	}

	options, err := s.optionRepo.List(ctx, orgID)
	if err != nil {
		return nil, err
	}

	defaults := make(map[string]any, len(options))

	for _, option := range options {
		if !auth.IsKnownPreferenceKey(option.Key) {
			continue
		}

		var value any
		if err := json.Unmarshal([]byte(option.Value), &value); err != nil {
			slog.Warn("skipping undecodable organisation setting",
				"org_id", orgID, "key", option.Key, "error", err)

			continue
		}

		defaults[option.Key] = value
	}

	return defaults, nil
}

// GetPreferenceOptions returns the organisation's explicit preference values as
// a flat map — only what it has set, never system defaults. This is the
// organisation tier a member inherits and an administrator edits.
func (s *OrganizationSettingsService) GetPreferenceOptions(ctx context.Context, orgID string) (map[string]any, error) {
	return s.OrgPreferenceDefaults(ctx, orgID)
}

// OrgEnforcedPreferences returns the keys the organisation has made binding.
//
// A key appears here only when it both has a value and carries the enforced
// flag: an enforced flag on an unset option would be a lock on nothing, and the
// cascade ignores it.
func (s *OrganizationSettingsService) OrgEnforcedPreferences(ctx context.Context, orgID string) (map[string]bool, error) {
	if orgID == "" || s.optionRepo == nil {
		return map[string]bool{}, nil
	}

	options, err := s.optionRepo.List(ctx, orgID)
	if err != nil {
		return nil, err
	}

	enforced := make(map[string]bool, len(options))

	for _, option := range options {
		if !option.Enforced || !auth.IsKnownPreferenceKey(option.Key) {
			continue
		}

		enforced[option.Key] = true
	}

	return enforced, nil
}

// GetEnforcedPreferenceKeys returns the enforced keys as a sorted list, so the
// API response and the console render deterministically.
func (s *OrganizationSettingsService) GetEnforcedPreferenceKeys(ctx context.Context, orgID string) ([]string, error) {
	enforced, err := s.OrgEnforcedPreferences(ctx, orgID)
	if err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(enforced))
	for key := range enforced {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys, nil
}

// SetEnforcedPreferences marks the given keys enforced or returns them to plain
// defaults.
//
// A key must be enforceable (auth.IsEnforceablePreferenceKey) and must already
// have a value: enforcing a key the organisation has not set would lock nothing,
// and clearing the flag keeps the value so the option stays a default. The
// caller audits the result.
func (s *OrganizationSettingsService) SetEnforcedPreferences(ctx context.Context, orgID string, keys []string, enforced bool) error {
	if len(keys) == 0 {
		return nil
	}

	if enforced {
		current, err := s.OrgPreferenceDefaults(ctx, orgID)
		if err != nil {
			return err
		}

		for _, key := range keys {
			if !auth.IsEnforceablePreferenceKey(key) {
				return fmt.Errorf("preference %q cannot be enforced: %w", key, auth.ErrValidationError)
			}
			if _, ok := current[key]; !ok {
				return fmt.Errorf("preference %q has no value to enforce: %w", key, auth.ErrValidationError)
			}
		}
	}

	return s.optionRepo.SetEnforced(ctx, orgID, keys, enforced)
}

// UpdatePreferenceOptions validates a flat map against the shared preference
// schema, then upserts the set keys and deletes the cleared ones. It returns the
// option's previous value for each changed key so the caller can audit what
// actually moved.
//
// An unknown key is rejected before anything is written, so the two tiers accept
// exactly the same vocabulary. A nil or empty-string value clears the option so
// the next tier applies, rather than storing a meaningless value.
func (s *OrganizationSettingsService) UpdatePreferenceOptions(ctx context.Context, orgID, updatedBy string, updates map[string]any) (map[string]OptionChange, error) {
	if err := auth.ValidatePreferenceUpdate(updates); err != nil {
		return nil, err
	}

	current, err := s.OrgPreferenceDefaults(ctx, orgID)
	if err != nil {
		return nil, err
	}

	setValues := make(map[string]string, len(updates))

	var clearKeys []string

	changes := make(map[string]OptionChange, len(updates))

	for key, value := range updates {
		oldValue, hadOld := current[key]

		if auth.ClearsPreference(value) {
			if !hadOld {
				continue
			}

			clearKeys = append(clearKeys, key)
			changes[key] = OptionChange{Old: oldValue, HadOld: true}

			continue
		}

		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}

		setValues[key] = string(encoded)
		changes[key] = OptionChange{New: value, Old: oldValue, HadOld: hadOld, IsSet: true}
	}

	if len(setValues) == 0 && len(clearKeys) == 0 {
		return changes, nil
	}

	if err := s.optionRepo.Apply(ctx, orgID, updatedBy, setValues, clearKeys); err != nil {
		return nil, err
	}

	return changes, nil
}

// OptionChange is one preference option's before/after, so the caller can name
// what moved in the activity log instead of recording an opaque "settings changed".
type OptionChange struct {
	Old    any
	New    any
	HadOld bool
	IsSet  bool
}

// CreateSettings creates organization settings with defaults for a new organization.
func (s *OrganizationSettingsService) CreateSettings(ctx context.Context, orgID string) (*organization.OrganizationSettings, error) {
	// Verify organization exists.
	org, err := s.orgRepo.FindByID(ctx, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrNotFound) {
			return nil, organization.ErrNotFound
		}
		return nil, err
	}

	if org.IsDeleted() {
		return nil, organization.ErrNotFound
	}

	// Check if settings already exist.
	existing, err := s.settingsRepo.FindByOrganizationID(ctx, orgID)
	if err != nil && !errors.Is(err, organization.ErrSettingsNotFound) {
		return nil, err
	}
	if existing != nil {
		return existing, nil // Already exists, return it.
	}

	// Create new settings with defaults.
	settings := organization.NewOrganizationSettings(orgID)

	if err := s.settingsRepo.Create(ctx, settings); err != nil {
		return nil, err
	}

	return settings, nil
}

// GetSettings retrieves organization settings.
func (s *OrganizationSettingsService) GetSettings(ctx context.Context, orgID string) (*organization.OrganizationSettings, error) {
	settings, err := s.settingsRepo.FindByOrganizationID(ctx, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrSettingsNotFound) {
			return nil, organization.ErrSettingsNotFound
		}
		return nil, err
	}

	return settings, nil
}

// GetOrCreateSettings retrieves settings, creating them with defaults if they don't exist.
func (s *OrganizationSettingsService) GetOrCreateSettings(ctx context.Context, orgID string) (*organization.OrganizationSettings, error) {
	settings, err := s.settingsRepo.FindByOrganizationID(ctx, orgID)
	if err != nil && !errors.Is(err, organization.ErrSettingsNotFound) {
		return nil, err
	}

	if settings != nil {
		return settings, nil
	}

	// Create with defaults.
	return s.CreateSettings(ctx, orgID)
}

// UpdateSettings updates organization settings.
func (s *OrganizationSettingsService) UpdateSettings(ctx context.Context, orgID string, req *organization.UpdateOrganizationSettingsRequest) (*organization.OrganizationSettings, error) {
	settings, err := s.settingsRepo.FindByOrganizationID(ctx, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrSettingsNotFound) {
			return nil, organization.ErrSettingsNotFound
		}
		return nil, err
	}

	// Apply updates.
	if req.Timezone != nil {
		settings.Timezone = *req.Timezone
	}
	if req.DateFormat != nil {
		settings.DateFormat = *req.DateFormat
	}
	if req.AlertCooldownMinutes != nil {
		settings.AlertCooldownMinutes = *req.AlertCooldownMinutes
	}
	if req.DefaultThresholds != nil {
		if err := settings.UpdateThresholds(req.DefaultThresholds); err != nil {
			return nil, err
		}
	}
	// Validate the org theme against the allowlist; an empty value clears it.
	// Validate the week start against the allowlist; an empty value clears it.
	if req.WeekStart != nil {
		if *req.WeekStart != "" && !organization.IsValidWeekStart(*req.WeekStart) {
			return nil, organization.ErrInvalidWeekStart
		}
		settings.WeekStart = *req.WeekStart
	}

	if req.Theme != nil {
		if !theme.IsValid(*req.Theme) {
			return nil, organization.ErrInvalidTheme
		}
		settings.Theme = *req.Theme
	}

	if err := s.settingsRepo.Update(ctx, settings); err != nil {
		return nil, err
	}
	s.syncOptionsFromSettings(ctx, settings, "operator")
	s.snapshot(ctx, settings, "operator")
	return settings, nil
}

// syncOptionsFromSettings mirrors the legacy preference columns into the option
// table, which is the single source the cascade reads.
//
// The legacy PATCH /settings endpoint still accepts theme, timezone, date_format
// and week_start. Without this, saving through it would look successful and
// change nothing that members inherit. A column cleared here clears the option
// too, so "unset" still means inherit.
func (s *OrganizationSettingsService) syncOptionsFromSettings(ctx context.Context, settings *organization.OrganizationSettings, updatedBy string) {
	if s.optionRepo == nil {
		return
	}

	setValues := make(map[string]string, len(organization.LegacyPreferenceColumns))
	clearKeys := make([]string, 0, len(organization.LegacyPreferenceColumns))

	for _, col := range organization.LegacyPreferenceColumns {
		value := settings.LegacyOption(col.Key)
		if value == "" {
			clearKeys = append(clearKeys, col.Key)

			continue
		}

		encoded, err := json.Marshal(value)
		if err != nil {
			continue
		}

		setValues[col.Key] = string(encoded)
	}

	if err := s.optionRepo.Apply(ctx, settings.OrganizationID, updatedBy, setValues, clearKeys); err != nil {
		slog.Error("mirroring settings into option table failed",
			"org_id", settings.OrganizationID, "error", err)
	}
}

// snapshot captures the current settings as a new config version.
func (s *OrganizationSettingsService) snapshot(ctx context.Context, settings *organization.OrganizationSettings, changedBy string) {
	if s.versionSvc == nil {
		return
	}
	doc := map[string]interface{}{
		"OrganizationID":       settings.OrganizationID,
		"Timezone":             settings.Timezone,
		"DateFormat":           settings.DateFormat,
		"AlertCooldownMinutes": settings.AlertCooldownMinutes,
		"DefaultThresholds":    settings.DefaultThresholds,
		"Theme":                settings.Theme,
		"WeekStart":            settings.WeekStart,
		"UpdatedAt":            settings.UpdatedAt.UnixMilli(),
	}
	if _, err := s.versionSvc.Snapshot(ctx, settings.OrganizationID, configversion.ResourceTypeSettings, doc, changedBy); err != nil {
		slog.Error("config version snapshot failed", "org_id", settings.OrganizationID, "error", err)
	}
}

// RestoreSettings re-applies a snapshot from config versions to live settings.
// The snapshot is the JSON body of an OrganizationSettings.
func (s *OrganizationSettingsService) RestoreSettings(ctx context.Context, orgID, snapshot string) (*organization.OrganizationSettings, error) {
	settings, err := s.settingsRepo.FindByOrganizationID(ctx, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrSettingsNotFound) {
			return nil, organization.ErrSettingsNotFound
		}
		return nil, err
	}

	var doc struct {
		DefaultThresholds    map[string]interface{} `json:"DefaultThresholds"`
		Timezone             string                 `json:"Timezone"`
		DateFormat           string                 `json:"DateFormat"`
		AlertCooldownMinutes int                    `json:"AlertCooldownMinutes"`
	}
	if err := json.Unmarshal([]byte(snapshot), &doc); err != nil {
		return nil, err
	}

	settings.Timezone = doc.Timezone
	settings.DateFormat = doc.DateFormat
	settings.AlertCooldownMinutes = doc.AlertCooldownMinutes
	if doc.DefaultThresholds != nil {
		raw, err := json.Marshal(doc.DefaultThresholds)
		if err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &settings.DefaultThresholds)
	}
	settings.UpdatedAt = time.Now()

	if err := s.settingsRepo.Update(ctx, settings); err != nil {
		return nil, err
	}
	s.snapshot(ctx, settings, "operator")
	return settings, nil
}

// UpdateThresholds updates only the thresholds.
func (s *OrganizationSettingsService) UpdateThresholds(ctx context.Context, orgID string, req *organization.UpdateThresholdsRequest) (*organization.OrganizationSettings, error) {
	settings, err := s.settingsRepo.FindByOrganizationID(ctx, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrSettingsNotFound) {
			return nil, organization.ErrSettingsNotFound
		}
		return nil, err
	}

	// Merge with existing thresholds.
	thresholds := settings.DefaultThresholds
	if thresholds == nil {
		thresholds = organization.DefaultThresholds()
	}

	// Apply updates from request.
	if req.RiskWarn != nil {
		thresholds.RiskWarn = *req.RiskWarn
	}
	if req.RiskCrit != nil {
		thresholds.RiskCrit = *req.RiskCrit
	}
	if req.ThermalWarn != nil {
		thresholds.ThermalWarn = *req.ThermalWarn
	}
	if req.ThermalCrit != nil {
		thresholds.ThermalCrit = *req.ThermalCrit
	}
	if req.BufferWarn != nil {
		thresholds.BufferWarn = *req.BufferWarn
	}
	if req.BufferCrit != nil {
		thresholds.BufferCrit = *req.BufferCrit
	}

	// Validate the merged thresholds.
	if err := thresholds.Validate(); err != nil {
		return nil, err
	}

	settings.DefaultThresholds = thresholds

	if err := s.settingsRepo.Update(ctx, settings); err != nil {
		return nil, err
	}
	s.snapshotThresholds(ctx, settings, "operator")
	return settings, nil
}

// snapshotThresholds captures threshold state as its own resource type.
func (s *OrganizationSettingsService) snapshotThresholds(ctx context.Context, settings *organization.OrganizationSettings, changedBy string) {
	if s.versionSvc == nil {
		return
	}
	if _, err := s.versionSvc.Snapshot(ctx, settings.OrganizationID, configversion.ResourceTypeThresholds, settings.DefaultThresholds, changedBy); err != nil {
		slog.Error("config version threshold snapshot failed", "org_id", settings.OrganizationID, "error", err)
	}
}

// DeleteSettings deletes organization settings.
func (s *OrganizationSettingsService) DeleteSettings(ctx context.Context, orgID string) error {
	err := s.settingsRepo.DeleteByOrganizationID(ctx, orgID)
	if err != nil && !errors.Is(err, organization.ErrSettingsNotFound) {
		return err
	}
	return nil
}
