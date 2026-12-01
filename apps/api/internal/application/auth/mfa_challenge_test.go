package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/mfa"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// mfaLoginUserRepo answers only FindByEmail; any other call panics, which is
// what the test wants if LoginWithDevice starts needing more before the MFA gate.
type mfaLoginUserRepo struct {
	user.Repository
	byEmail map[string]*user.User
}

func (r *mfaLoginUserRepo) FindByEmail(_ context.Context, email string) (*user.User, error) {
	if u, ok := r.byEmail[email]; ok {
		return u, nil
	}

	return nil, user.ErrNotFound
}

type acceptAllHasher struct{}

func (acceptAllHasher) Hash(password string) (string, error) { return password, nil }
func (acceptAllHasher) Verify(_, _ string) error            { return nil }

// mfaChallengeSink records created challenges; the embedded nil interface traps
// any other repository call.
type mfaChallengeSink struct {
	mfa.Repository
	created []*mfa.Challenge
}

func (s *mfaChallengeSink) CreateChallenge(_ context.Context, c *mfa.Challenge) error {
	s.created = append(s.created, c)

	return nil
}

func TestLoginWithDeviceAttachesMFAChallenge(t *testing.T) {
	const email = "mfa@example.test"

	repo := &mfaLoginUserRepo{byEmail: map[string]*user.User{
		email: {
			ID:            "user-1",
			Email:         email,
			PasswordHash:  "hash",
			EmailVerified: true,
			MFAEnabled:    true,
			MFASecret:     "JBSWY3DPEHPK3PXP",
		},
	}}
	challenges := &mfaChallengeSink{}
	svc := NewAuthService(repo, nil, nil, nil, acceptAllHasher{}, time.Hour)
	svc.SetMFARepository(challenges)

	resp, sess, err := svc.LoginWithDevice(context.Background(),
		&dto.LoginRequest{Email: email, Password: "secret"},
		&DeviceInfo{}, SessionMeta{})

	if !errors.Is(err, application.ErrMFARequired) {
		t.Fatalf("err = %v, want ErrMFARequired", err)
	}
	if sess != nil {
		t.Fatal("no session may be created before the second factor")
	}
	if resp == nil {
		t.Fatal("response is nil")
	}
	if resp.MFAChallengeToken == "" {
		t.Fatal("response carries no challenge token; the client cannot complete the login")
	}
	if resp.MFAChallengeExpiresAt == 0 {
		t.Fatal("response carries no challenge expiry")
	}
	if len(challenges.created) != 1 {
		t.Fatalf("created %d challenges, want 1", len(challenges.created))
	}
	if challenges.created[0].TokenHash == resp.MFAChallengeToken {
		t.Fatal("the raw challenge token must not be stored; only its hash")
	}
}
