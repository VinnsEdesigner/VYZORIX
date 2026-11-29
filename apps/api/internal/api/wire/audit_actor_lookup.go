package wire

import (
	"context"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

// auditActorLookup supplies the audit trail with the email of whoever made a change, so
// an entry reads "Suspended jane@acme.io" with the actor named rather than only an id.
type auditActorLookup struct {
	users *storage.UserRepository
}

// NewAuditActorLookup adapts the user repository to the audit logger's lookup.
func NewAuditActorLookup(users *storage.UserRepository) audit.ActorLookup {
	return &auditActorLookup{users: users}
}

// EmailForUser returns the address for a user id.
func (l *auditActorLookup) EmailForUser(ctx context.Context, userID string) (string, error) {
	u, err := l.users.FindByID(ctx, userID)
	if err != nil {
		return "", err
	}

	return u.Email, nil
}
