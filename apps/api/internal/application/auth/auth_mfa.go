// SPDX-License-Identifier: Apache-2.0
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/shared"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/mfa"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// mfaChallengeTTL is how long a login MFA challenge stays valid.
const mfaChallengeTTL = 5 * time.Minute

// NeedsMFAEnrollment reports whether a user must still enrol MFA: policy requires
// it and they have not yet enabled it.
func NeedsMFAEnrollment(aUser *userdomain.User) bool {
	if aUser == nil {
		return false
	}

	return aUser.MFARequired && !aUser.HasMFA()
}

// issueMFAChallenge creates a short-lived login challenge and returns its raw
// token (only the hash is persisted) and expiry.
func (s *AuthService) issueMFAChallenge(ctx context.Context, userID string) (string, time.Time, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", time.Time{}, err
	}

	token := hex.EncodeToString(tokenBytes)
	expiresAt := time.Now().UTC().Add(mfaChallengeTTL)

	challenge := &mfa.Challenge{
		ID:        shared.GenerateID(),
		UserID:    userID,
		TokenHash: hashTokenSha256(token),
		ExpiresAt: expiresAt,
		CreatedAt: time.Now().UTC(),
	}

	if err := s.mfaRepo.CreateChallenge(ctx, challenge); err != nil {
		return "", time.Time{}, err
	}

	return token, expiresAt, nil
}
