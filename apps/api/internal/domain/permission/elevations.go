package permission

import (
	"context"
	"errors"
)

// ErrElevationNotFound is returned when an elevation id names no row.
var ErrElevationNotFound = errors.New("elevation not found")

// Elevation is a time-boxed grant of one action on one scope to one member.
//
// It is deliberately separate from ResourcePermission: a managed grant is a durable
// assignment, while an elevation is a just-in-time loan that lapses on its own. Keeping
// them in separate stores means an expiring loan can never overwrite, or be mistaken for,
// a durable grant on the same scope.
type Elevation struct {
	ID        string
	OrgID     string
	UserID    string
	Action    Action
	Scope     string
	GrantedBy string
	GrantedAt int64
	ExpiresAt int64
	Reason    string
	RevokedAt int64
	RevokedBy string
	// Delegable lets the grantee pass this same action/scope on to another
	// lower-role member. Only a super admin may set it, and a delegated grant is
	// never itself delegable, so a chain stops after one hop.
	Delegable bool
}

// ElevationRepository persists time-boxed grants.
type ElevationRepository interface {
	CreateElevation(ctx context.Context, e *Elevation) error
	GetElevation(ctx context.Context, id string) (*Elevation, error)
	// ListElevations returns the org's elevations, optionally filtered to one user.
	// An empty userID means every user in the org. It includes expired and revoked
	// rows so an admin can see history; callers decide what is live.
	ListElevations(ctx context.Context, orgID, userID string) ([]*Elevation, error)
	RevokeElevation(ctx context.Context, id, revokedBy string) (bool, error)
}
