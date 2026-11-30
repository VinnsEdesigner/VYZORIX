package user

import "time"

// MFAStatusDetail is the durable MFA state read independently of the full user
// row, so status reads do not need to load memberships or client settings.
type MFAStatusDetail struct {
	EnrolledAt           *time.Time
	LastVerifiedAt       *time.Time
	BackupCodesRemaining int
	Enabled              bool
}
