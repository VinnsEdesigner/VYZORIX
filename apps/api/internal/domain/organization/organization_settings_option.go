package organization

import (
	"context"
	"time"
)

// SettingsOption is one preference value an organisation has explicitly set.
//
// The value is stored JSON-encoded so a string, boolean, integer and string
// list all round-trip without a column per kind. An option the organisation has
// never set has no row at all, which is what makes "inherit" distinguishable
// from "explicitly cleared".
//
// Enforced marks the option binding: it overrides every member's personal value
// rather than acting as a default they may replace.
type SettingsOption struct {
	UpdatedAt      time.Time
	OrganizationID string
	Key            string
	Value          string
	UpdatedBy      string
	Enforced       bool
}

// SettingsOptionRepository stores the organisation tier of the preference
// cascade, one row per option.
type SettingsOptionRepository interface {
	// List returns every option the organisation has set. A missing row is an
	// unset option, so the caller falls through to the system default.
	List(ctx context.Context, orgID string) ([]SettingsOption, error)

	// Apply upserts every key in set and deletes every key in clearKeys in one
	// transaction, so a bulk PATCH cannot half-apply.
	Apply(ctx context.Context, orgID, updatedBy string, set map[string]string, clearKeys []string) error

	// SetEnforced sets or clears the enforced flag on options the organisation
	// has already set. It never creates a row: an enforced value that does not
	// exist is not a policy, and the caller rejects that case before calling.
	SetEnforced(ctx context.Context, orgID string, keys []string, enforced bool) error
}
