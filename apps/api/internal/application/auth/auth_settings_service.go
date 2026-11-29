package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// ErrValidationError is the sentinel returned when validation fails.
//
// It carries a message because it is used as a %w target across the preference
// schema: an empty Error() renders as "" and every wrapped message then begins
// with a stray ": ". The message is a fallback; callers that build a specific
// error still get their own text.
var ErrValidationError = &ValidationError{Message: "invalid value"}

// ValidationError represents a validation error.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

// ClientSettingsInput represents client settings input from the API.
type ClientSettingsInput struct {
	ServerURL          *string `json:"serverUrl,omitempty"`
	DeviceID           *string `json:"deviceId,omitempty"`
	RequestTimeoutMs   *int    `json:"requestTimeoutMs,omitempty"`
	AutoReconnect      *bool   `json:"autoReconnect,omitempty"`
	StrictHmac         *bool   `json:"strictHmac,omitempty"`
	LogBufferLimit     *int    `json:"logBufferLimit,omitempty"`
	SignalHistoryLimit *int    `json:"signalHistoryLimit,omitempty"`
}

// OrgPreferenceSource supplies an organisation's preference options. Declared
// here as an interface rather than importing application/organization, which
// already imports this package (an import would be a cycle). The organisation
// settings service satisfies it.
type OrgPreferenceSource interface {
	// OrgPreferenceDefaults returns the organisation's explicitly-set options,
	// keyed by preference name. A key the organisation has not set is absent, so
	// the caller falls through to the system default. Values are decoded from
	// their stored JSON form, so a boolean, integer and string list survive
	// exactly as a string does.
	OrgPreferenceDefaults(ctx context.Context, orgID string) (map[string]any, error)

	// OrgEnforcedPreferences returns the subset of keys the organisation has made
	// binding. An enforced key overrides the member's own value, so the cascade
	// consults it above the user tier.
	OrgEnforcedPreferences(ctx context.Context, orgID string) (map[string]bool, error)
}

// ClientSettingsService handles client settings operations.
type ClientSettingsService struct {
	userRepo user.Repository
	orgPrefs OrgPreferenceSource
}

// NewClientSettingsService creates a new ClientSettingsService.
func NewClientSettingsService(repo user.Repository, orgPrefs OrgPreferenceSource) *ClientSettingsService {
	return &ClientSettingsService{userRepo: repo, orgPrefs: orgPrefs}
}

// GetSettings retrieves all settings for a user.
func (s *ClientSettingsService) GetSettings(ctx context.Context, userID string) (*SettingsResponse, error) {
	// Get full user settings in single query.
	settings, err := s.userRepo.GetUserSettings(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &SettingsResponse{
		Notifications: settings.Notifications,
		Client:        &settings.Client,
	}, nil
}

// UpdateClientSettings updates client settings for a user.
func (s *ClientSettingsService) UpdateClientSettings(ctx context.Context, userID string, input *ClientSettingsInput) (*SettingsResponse, error) {
	if err := s.validateClientSettings(input); err != nil {
		return nil, err
	}

	currentSettings, err := s.userRepo.GetUserSettings(ctx, userID)
	if err != nil {
		return nil, err
	}

	s.applyClientSettingsUpdates(&currentSettings.Client, input)

	if err = s.userRepo.UpdateClientSettings(ctx, userID, currentSettings.Client); err != nil {
		return nil, err
	}

	notifications, err := s.userRepo.GetNotifications(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &SettingsResponse{
		Notifications: notifications,
		Client:        &currentSettings.Client,
	}, nil
}

// validateClientSettings validates the client settings input.
func (s *ClientSettingsService) validateClientSettings(input *ClientSettingsInput) error {
	if input.RequestTimeoutMs != nil {
		if *input.RequestTimeoutMs < 500 || *input.RequestTimeoutMs > 60000 {
			return &ValidationError{Message: "requestTimeoutMs must be between 500 and 60000"}
		}
	}
	if input.LogBufferLimit != nil {
		if *input.LogBufferLimit < 50 || *input.LogBufferLimit > 5000 {
			return &ValidationError{Message: "logBufferLimit must be between 50 and 5000"}
		}
	}
	if input.SignalHistoryLimit != nil {
		if *input.SignalHistoryLimit < 30 || *input.SignalHistoryLimit > 2000 {
			return &ValidationError{Message: "signalHistoryLimit must be between 30 and 2000"}
		}
	}
	return s.validateServerURL(input.ServerURL)
}

// validateServerURL validates the server URL format.
func (s *ClientSettingsService) validateServerURL(serverURL *string) error {
	if serverURL == nil || *serverURL == "" {
		return nil
	}
	parsedURL, urlErr := url.Parse(*serverURL)
	if urlErr != nil {
		return &ValidationError{Message: "serverUrl must be a valid HTTP/HTTPS URL"}
	}
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return &ValidationError{Message: "serverUrl must be a valid HTTP/HTTPS URL"}
	}
	if parsedURL.Host == "" {
		return &ValidationError{Message: "serverUrl must have a valid host"}
	}
	return nil
}

// applyClientSettingsUpdates applies input updates to client settings.
func (s *ClientSettingsService) applyClientSettingsUpdates(client *user.ClientSettings, input *ClientSettingsInput) {
	if input.ServerURL != nil {
		client.ServerURL = *input.ServerURL
	}
	if input.DeviceID != nil {
		client.DeviceID = *input.DeviceID
	}
	if input.RequestTimeoutMs != nil {
		client.RequestTimeoutMs = *input.RequestTimeoutMs
	}
	if input.AutoReconnect != nil {
		client.AutoReconnect = *input.AutoReconnect
	}
	if input.StrictHmac != nil {
		client.StrictHmac = *input.StrictHmac
	}
	if input.LogBufferLimit != nil {
		client.LogBufferLimit = *input.LogBufferLimit
	}
	if input.SignalHistoryLimit != nil {
		client.SignalHistoryLimit = *input.SignalHistoryLimit
	}
}

// ResetSettings resets all settings to defaults.
func (s *ClientSettingsService) ResetSettings(ctx context.Context, userID string) (*SettingsResponse, error) {
	err := s.userRepo.ResetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}

	return s.GetSettings(ctx, userID)
}

// SettingsResponse represents the complete settings response.
type SettingsResponse struct {
	Notifications *user.NotificationSettings `json:"notifications"`
	Client        *user.ClientSettings       `json:"client,omitempty"`
	Preferences   map[string]any             `json:"preferences,omitempty"`
}

var defaultPreferences = map[string]any{
	"refresh_interval":    30,
	"notification_filter": "all",
	"language":            "en",
}

// DefaultTheme is the theme applied when neither the user nor the organisation
// has set one. It is kept OUT of defaultPreferences: the merge in
// ResolveTheme treats an absent user theme as "inherit", so defaulting it here
// would make every user look like they had explicitly chosen dark.
const DefaultTheme = "dark"

func (s *ClientSettingsService) GetPreferences(ctx context.Context, userID string) (map[string]any, error) {
	raw, err := s.userRepo.GetPreferencesRaw(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get preferences: %w", err)
	}
	if raw == "" {
		return copyDefaults(), nil
	}
	prefs := make(map[string]any)
	if err := json.Unmarshal([]byte(raw), &prefs); err != nil {
		return copyDefaults(), fmt.Errorf("invalid preferences JSON: %w", err)
	}
	for k, v := range defaultPreferences {
		if _, exists := prefs[k]; !exists {
			prefs[k] = v
		}
	}
	return prefs, nil
}

// copyDefaults returns a fresh copy of defaultPreferences. Returning the shared
// map itself would let a caller's later mutation write into the package-level
// map and leak across requests.
func copyDefaults() map[string]any {
	out := make(map[string]any, len(defaultPreferences))
	for k, v := range defaultPreferences {
		out[k] = v
	}
	return out
}

// PreferenceSource names the tier that supplied a resolved preference.
type PreferenceSource string

const (
	// SourceUser is a value the person set in their own preferences.
	SourceUser PreferenceSource = "user"
	// SourceOrganization is a value the organisation set and the person inherits.
	SourceOrganization PreferenceSource = "organization"
	// SourceSystem is the system default, the bottom of the cascade.
	SourceSystem PreferenceSource = "system"
)

// ResolvedPreference is one effective preference value, the tier it came from,
// and whether the organisation has made it binding.
type ResolvedPreference struct {
	Value    any              `json:"value"`
	Source   PreferenceSource `json:"source"`
	Enforced bool             `json:"enforced,omitempty"`
}

// systemPreferenceDefaults is the bottom tier: the value a key resolves to when
// neither the person nor the organisation has set it. A key absent here and
// unset at both tiers resolves to nothing, which is a valid answer (the client
// applies its own default).
//
// Theme is deliberately the only entry with a value: an absent theme means
// "inherit" for every other key, so defaulting them here would make every user
// look as though they had chosen it.
var systemPreferenceDefaults = map[string]any{
	"theme": DefaultTheme,
}

// ResolvePreferences returns the effective value of every preference key and
// reports which tier supplied each value.
//
// The cascade is, per key, highest precedence first:
//
//	enforced organisation value  >  user value  >  organisation default  >  system default
//
// Resolution is per key, never per row: an organisation can set the timezone
// without clobbering a person's theme. Every value kind the schema allows is
// carried through unchanged, so a boolean or integer organisation default is
// inherited exactly as a string is. An empty orgID (no organisation selected)
// skips the org tiers rather than failing.
//
// It is resolved server-side because a member cannot read the organisation's
// settings through the admin endpoint, so the client cannot merge the tiers.
func (s *ClientSettingsService) ResolvePreferences(ctx context.Context, userID, orgID string) (map[string]ResolvedPreference, error) {
	userPrefs, err := s.GetPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}

	orgDefaults := map[string]any{}
	enforced := map[string]bool{}

	if orgID != "" && s.orgPrefs != nil {
		orgDefaults, err = s.orgPrefs.OrgPreferenceDefaults(ctx, orgID)
		if err != nil {
			return nil, err
		}

		enforced, err = s.orgPrefs.OrgEnforcedPreferences(ctx, orgID)
		if err != nil {
			return nil, err
		}
	}

	resolved := make(map[string]ResolvedPreference, len(preferenceSchema))

	for _, key := range PreferenceKeys() {
		orgValue, hasOrgValue := orgDefaults[key]
		hasOrgValue = hasOrgValue && !clearsPreference(orgValue)

		// An enforced organisation value wins over the member's own choice. This
		// is checked first, so the user tier below cannot shadow it.
		if hasOrgValue && enforced[key] {
			resolved[key] = ResolvedPreference{Value: orgValue, Source: SourceOrganization, Enforced: true}

			continue
		}

		if v, ok := userPrefs[key]; ok && !clearsPreference(v) {
			resolved[key] = ResolvedPreference{Value: v, Source: SourceUser}

			continue
		}

		if hasOrgValue {
			resolved[key] = ResolvedPreference{Value: orgValue, Source: SourceOrganization}

			continue
		}

		if v, ok := systemPreferenceDefaults[key]; ok {
			resolved[key] = ResolvedPreference{Value: v, Source: SourceSystem}
		}
	}

	return resolved, nil
}

// ResolveTheme returns the effective theme id for a user in an organisation.
//
// This is ResolvePreferences narrowed to one key, so the theme can never
// disagree with the rest of the cascade.
func (s *ClientSettingsService) ResolveTheme(ctx context.Context, userID, orgID string) (string, error) {
	resolved, err := s.ResolvePreferences(ctx, userID, orgID)
	if err != nil {
		return "", err
	}

	if theme, ok := resolved["theme"]; ok {
		if id, isString := theme.Value.(string); isString && id != "" {
			return id, nil
		}
	}

	return DefaultTheme, nil
}

func (s *ClientSettingsService) UpdatePreferences(ctx context.Context, userID string, updates map[string]any) (map[string]any, error) {
	// Validate every key and value against the allowlist before persisting.
	// Without this an authenticated caller could store arbitrary keys and values
	// in the user's preferences document. An absent key or an empty string is
	// allowed: it clears the preference so the next tier in the cascade applies.
	if err := ValidatePreferenceUpdate(updates); err != nil {
		return nil, err
	}

	current, err := s.GetPreferences(ctx, userID)
	if err != nil {
		current = make(map[string]any)
	}
	for k, v := range updates {
		// A nil value, or an empty string, clears the key so the next tier in the
		// cascade applies. Storing "" would be indistinguishable from "unset" but
		// would persist a meaningless value.
		if clearsPreference(v) {
			delete(current, k)
		} else {
			current[k] = v
		}
	}
	data, err := json.Marshal(current)
	if err != nil {
		return nil, ErrValidationError
	}
	if err := s.userRepo.SavePreferencesRaw(ctx, userID, string(data)); err != nil {
		return nil, err
	}
	return current, nil
}
