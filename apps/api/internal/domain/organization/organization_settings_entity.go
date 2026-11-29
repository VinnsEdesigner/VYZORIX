package organization

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// generateID generates a unique ID with a prefix.
func generateID(prefix string) string {
	bytes := make([]byte, 8)
	rand.Read(bytes)
	return prefix + hex.EncodeToString(bytes)
}

// OrganizationSettings represents settings for an organization.
type OrganizationSettings struct {
	CreatedAt         time.Time   `json:"createdAt"`
	UpdatedAt         time.Time   `json:"updatedAt"`
	DefaultThresholds *Thresholds `json:"defaultThresholds,omitempty"`
	ID                string      `json:"id"`
	OrganizationID    string      `json:"organizationId"`
	Timezone          string      `json:"timezone"`
	DateFormat        string      `json:"dateFormat"`
	// Theme is the organisation's default UI theme id. Members without a
	// personal override inherit it; an empty value falls through to the
	// system default. The settings handler validates it against the allowlist.
	Theme string `json:"theme"`
	// WeekStart is the organisation's default first day of the week
	// (monday|sunday|saturday). Members without a personal override inherit
	// it; an empty value falls through to the system default.
	WeekStart            string `json:"weekStart"`
	AlertCooldownMinutes int    `json:"alertCooldownMinutes"`
}

// Thresholds represents threshold values for alerts.
type Thresholds struct {
	RiskWarn    int `json:"riskWarn"`
	RiskCrit    int `json:"riskCrit"`
	ThermalWarn int `json:"thermalWarn"`
	ThermalCrit int `json:"thermalCrit"`
	BufferWarn  int `json:"bufferWarn"`
	BufferCrit  int `json:"bufferCrit"`
}

// DefaultThresholds returns default threshold values.
func DefaultThresholds() *Thresholds {
	return &Thresholds{
		RiskWarn:    70,
		RiskCrit:    90,
		ThermalWarn: 75,
		ThermalCrit: 85,
		BufferWarn:  30,
		BufferCrit:  10,
	}
}

// NewOrganizationSettings creates a new OrganizationSettings with defaults.
func NewOrganizationSettings(organizationID string) *OrganizationSettings {
	now := time.Now()
	return &OrganizationSettings{
		ID:                   generateID("org_set_"),
		OrganizationID:       organizationID,
		Timezone:             "UTC",
		DateFormat:           "YYYY-MM-DD",
		AlertCooldownMinutes: 15,
		Theme:                "",
		WeekStart:            "",
		DefaultThresholds:    DefaultThresholds(),
		CreatedAt:            now,
		UpdatedAt:            now,
	}
}

// LegacyPreferenceColumns maps the fixed preference columns on the old
// organization_settings table to the option key each becomes.
//
// It is the one definition both the migration (which copies the columns) and the
// legacy PATCH (which mirrors them into the option table) read, so the two
// cannot disagree about which columns are preference options.
//
// alert_cooldown_minutes and default_thresholds are absent deliberately: they are
// alerting configuration, not preference keys, so they are outside the cascade.
var LegacyPreferenceColumns = []struct {
	Column string
	Key    string
}{
	{"theme", "theme"},
	{"timezone", "timezone"},
	{"date_format", "date_format"},
	{"week_start", "week_start"},
}

// LegacyOption returns the value of one of the legacy preference columns by its
// option key, or "" when it is unset. It exists only for the migration path: the
// cascade reads the option table, and the legacy PATCH mirrors its columns into
// it so the two cannot disagree.
func (s *OrganizationSettings) LegacyOption(key string) string {
	switch key {
	case "theme":
		return s.Theme
	case "timezone":
		return s.Timezone
	case "date_format":
		return s.DateFormat
	case "week_start":
		return s.WeekStart
	default:
		return ""
	}
}

// IsValid validates the organization settings.
func (s *OrganizationSettings) IsValid() bool {
	return s.OrganizationID != ""
}

// UpdateThresholds updates the default thresholds.
func (s *OrganizationSettings) UpdateThresholds(t *Thresholds) error {
	if err := t.Validate(); err != nil {
		return err
	}
	s.DefaultThresholds = t
	s.UpdatedAt = time.Now()
	return nil
}

// Validate validates the thresholds.
func (t *Thresholds) Validate() error {
	if t.RiskWarn <= 0 || t.RiskCrit <= 0 {
		return ErrInvalidThreshold
	}
	if t.ThermalWarn <= 0 || t.ThermalCrit <= 0 {
		return ErrInvalidThreshold
	}
	if t.BufferWarn <= 0 || t.BufferCrit <= 0 {
		return ErrInvalidThreshold
	}
	// Ensure warn values are less than crit values.
	if t.RiskWarn >= t.RiskCrit {
		return ErrInvalidThreshold
	}
	if t.ThermalWarn >= t.ThermalCrit {
		return ErrInvalidThreshold
	}
	if t.BufferCrit >= t.BufferWarn {
		return ErrInvalidThreshold
	}
	return nil
}

// UpdateOrganizationSettingsRequest represents a request to update organization settings.
type UpdateOrganizationSettingsRequest struct {
	Timezone             *string     `json:"timezone,omitempty"`
	DateFormat           *string     `json:"dateFormat,omitempty"`
	AlertCooldownMinutes *int        `json:"alertCooldownMinutes,omitempty"`
	DefaultThresholds    *Thresholds `json:"defaultThresholds,omitempty"`
	Theme                *string     `json:"theme,omitempty"`
	WeekStart            *string     `json:"weekStart,omitempty"`
}

// UpdateThresholdsRequest represents a request to update only thresholds.
type UpdateThresholdsRequest struct {
	RiskWarn    *int `json:"riskWarn,omitempty"`
	RiskCrit    *int `json:"riskCrit,omitempty"`
	ThermalWarn *int `json:"thermalWarn,omitempty"`
	ThermalCrit *int `json:"thermalCrit,omitempty"`
	BufferWarn  *int `json:"bufferWarn,omitempty"`
	BufferCrit  *int `json:"bufferCrit,omitempty"`
}

// ToThresholds converts to Thresholds.
func (r *UpdateThresholdsRequest) ToThresholds() *Thresholds {
	if r == nil {
		return nil
	}
	t := &Thresholds{}
	if r.RiskWarn != nil {
		t.RiskWarn = *r.RiskWarn
	}
	if r.RiskCrit != nil {
		t.RiskCrit = *r.RiskCrit
	}
	if r.ThermalWarn != nil {
		t.ThermalWarn = *r.ThermalWarn
	}
	if r.ThermalCrit != nil {
		t.ThermalCrit = *r.ThermalCrit
	}
	if r.BufferWarn != nil {
		t.BufferWarn = *r.BufferWarn
	}
	if r.BufferCrit != nil {
		t.BufferCrit = *r.BufferCrit
	}
	return t
}

// ValidWeekStarts is the allowlist for the organisation's week start. Kept in
// the domain so the handler, the service and the resolver agree on it.
var ValidWeekStarts = []string{"monday", "sunday", "saturday"}

// IsValidWeekStart reports whether id is an allowed week start. The empty string
// is NOT valid: callers use "" to mean "inherit", and validate that separately.
func IsValidWeekStart(id string) bool {
	for _, v := range ValidWeekStarts {
		if v == id {
			return true
		}
	}
	return false
}
