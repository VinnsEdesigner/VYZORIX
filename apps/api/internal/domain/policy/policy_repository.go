package policy

import (
	"context"
	"time"
)

// Setting is one policy value an organisation has explicitly set.
//
// The value is stored JSON-encoded so a boolean, integer and list round-trip
// without a column per kind. A policy the organisation has never set has no row
// at all, which is what makes "not configured" distinguishable from "explicitly
// set to the default value".
type Setting struct {
	UpdatedAt      time.Time
	OrganizationID string
	Key            string
	Value          string
	UpdatedBy      string
}

// Repository stores the organisation-level policies, one row per key.
type Repository interface {
	// List returns every policy the organisation has set. A missing key is
	// "not configured", so the caller falls back to the schema default.
	List(ctx context.Context, orgID string) ([]Setting, error)

	// Apply upserts every key in set and deletes every key in clearKeys in one
	// transaction, so a bulk PATCH cannot half-apply.
	Apply(ctx context.Context, orgID, updatedBy string, set map[string]string, clearKeys []string) error
}
