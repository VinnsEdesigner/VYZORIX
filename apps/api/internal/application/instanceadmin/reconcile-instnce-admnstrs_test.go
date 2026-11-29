package instanceadmin

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage/instancegrant"
)

// fakeUsers is an in-memory user store: enough to prove the reconciler's decisions without a
// database, and it records every write so a test can assert that nothing was touched.
type fakeUsers struct {
	byEmail map[string]*user.User
	byID    map[string]*user.User
	// enabled models disabled_at IS NULL; nil means every account is enabled.
	enabled map[string]bool
	writes  []struct {
		ID   string
		Role permission.InstanceRole
	}
}

func newFakeUsers(users ...*user.User) *fakeUsers {
	f := &fakeUsers{byEmail: map[string]*user.User{}, byID: map[string]*user.User{}}
	for _, u := range users {
		// A normal account is verified and enabled; a test that wants an ineligible one sets
		// the field back to false explicitly.
		u.EmailVerified = true
		f.byEmail[u.Email] = u
		f.byID[u.ID] = u
	}

	return f
}

func (f *fakeUsers) FindByEmail(_ context.Context, email string) (*user.User, error) {
	if u, ok := f.byEmail[email]; ok {
		return u, nil
	}

	return nil, user.ErrNotFound
}

func (f *fakeUsers) FindByID(_ context.Context, id string) (*user.User, error) {
	if u, ok := f.byID[id]; ok {
		return u, nil
	}

	return nil, user.ErrNotFound
}

func (f *fakeUsers) CountInstanceAdmins(ctx context.Context) (int, error) {
	admins, err := f.ListInstanceAdmins(ctx)

	return len(admins), err
}

func (f *fakeUsers) ListInstanceAdmins(_ context.Context) ([]*user.User, error) {
	var out []*user.User

	for _, u := range f.byID {
		if u.InstanceRole != permission.InstanceAdmin {
			continue
		}
		if f.enabled != nil && !f.enabled[u.ID] {
			continue
		}

		out = append(out, u)
	}

	return out, nil
}

func (f *fakeUsers) UpdateInstanceRole(_ context.Context, id string, role permission.InstanceRole) error {
	u, ok := f.byID[id]
	if !ok {
		return user.ErrNotFound
	}

	u.InstanceRole = role
	f.writes = append(f.writes, struct {
		ID   string
		Role permission.InstanceRole
	}{id, role})

	return nil
}

type fakeAuditor struct{ calls int }

func (a *fakeAuditor) AdminAction(context.Context, string, string, string, string, string, map[string]string) {
	a.calls++
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestSplitIdentitiesNormalises(t *testing.T) {
	got := splitIdentities(" Alice@Example.com , bob@x.io,,alice@example.com ")

	if len(got) != 2 || got[0] != "alice@example.com" || got[1] != "bob@x.io" {
		t.Fatalf("splitIdentities = %v, want two normalised entries", got)
	}
}

// T10: an empty setting must be a no-op, so an existing deployment is untouched.
func TestRunEmptyConfigIsNoOp(t *testing.T) {
	users := newFakeUsers(&user.User{ID: "u1", Email: "a@x.io", InstanceRole: permission.InstanceNone})
	auditor := &fakeAuditor{}

	res, err := New(users, auditor, discardLogger(), "").Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(res.Granted) != 0 || len(users.writes) != 0 || auditor.calls != 0 {
		t.Fatalf("empty config wrote something: res=%+v writes=%d", res, len(users.writes))
	}
}

// T8: one valid identity is granted; an unknown one is skipped rather than failing the boot.
func TestRunGrantsValidAndSkipsUnknown(t *testing.T) {
	users := newFakeUsers(&user.User{ID: "u1", Email: "a@x.io", InstanceRole: permission.InstanceNone})
	auditor := &fakeAuditor{}

	res, err := New(users, auditor, discardLogger(), "a@x.io,ghost@nowhere.io").Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(res.Granted) != 1 || res.Granted[0] != "a@x.io" {
		t.Fatalf("Granted = %v, want [a@x.io]", res.Granted)
	}
	if len(res.Unknown) != 1 || res.Unknown[0] != "ghost@nowhere.io" {
		t.Fatalf("Unknown = %v, want the ghost address", res.Unknown)
	}
	if users.byID["u1"].InstanceRole != permission.InstanceAdmin {
		t.Fatalf("user not promoted")
	}
	if auditor.calls != 1 {
		t.Fatalf("audit calls = %d, want 1 for the one grant", auditor.calls)
	}
}

// T9: applying the same list twice changes nothing the second time (invariant I6).
func TestRunIsIdempotent(t *testing.T) {
	users := newFakeUsers(&user.User{ID: "u1", Email: "a@x.io", InstanceRole: permission.InstanceNone})
	auditor := &fakeAuditor{}
	r := New(users, auditor, discardLogger(), "a@x.io")

	if _, err := r.Run(context.Background()); err != nil {
		t.Fatalf("first Run: %v", err)
	}

	res, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if len(res.Granted) != 0 {
		t.Fatalf("second run granted again: %v", res.Granted)
	}
	if len(res.AlreadyAdmin) != 1 {
		t.Fatalf("AlreadyAdmin = %v, want the identity", res.AlreadyAdmin)
	}
	if len(users.writes) != 1 {
		t.Fatalf("writes = %d, want exactly 1 across both runs", len(users.writes))
	}
	if auditor.calls != 1 {
		t.Fatalf("audit calls = %d, want 1 (no spam on the second run)", auditor.calls)
	}
}

// Converging: a holder who is not configured loses authority.
func TestRunRevokesUnlistedHolders(t *testing.T) {
	users := newFakeUsers(
		&user.User{ID: "u1", Email: "keep@x.io", InstanceRole: permission.InstanceAdmin},
		&user.User{ID: "u2", Email: "drop@x.io", InstanceRole: permission.InstanceAdmin},
	)
	auditor := &fakeAuditor{}

	res, err := New(users, auditor, discardLogger(), "keep@x.io").Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(res.Revoked) != 1 || res.Revoked[0] != "drop@x.io" {
		t.Fatalf("Revoked = %v, want [drop@x.io]", res.Revoked)
	}
	if users.byID["u2"].InstanceRole != permission.InstanceNone {
		t.Fatalf("unlisted holder kept authority")
	}
	if users.byID["u1"].InstanceRole != permission.InstanceAdmin {
		t.Fatalf("configured holder lost authority")
	}
	if auditor.calls != 1 {
		t.Fatalf("audit calls = %d, want 1 for the revocation", auditor.calls)
	}
}

// The security requirement: a configured address is a name, not proof. An unverified account
// has not demonstrated it owns the address, so it must never be promoted — otherwise whoever
// registered the name (not the owner) is handed the deployment.
func TestRunNeverPromotesUnverifiedAccount(t *testing.T) {
	attacker := &user.User{ID: "u-attacker", Email: "admin@corp.test", InstanceRole: permission.InstanceNone}
	users := newFakeUsers(attacker)
	attacker.EmailVerified = false // registered the address, never proved it

	res, err := New(users, nil, discardLogger(), "admin@corp.test").Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if users.byID["u-attacker"].InstanceRole != permission.InstanceNone {
		t.Fatalf("an unverified account was granted instance authority")
	}
	if len(res.KeptUnverified) != 1 || res.KeptUnverified[0] != "admin@corp.test" {
		t.Fatalf("KeptUnverified = %v, want the address reported", res.KeptUnverified)
	}
	if len(res.Granted) != 0 {
		t.Fatalf("Granted = %v, want nothing", res.Granted)
	}
}

// A disabled account must not be promoted either: it cannot sign in, so granting it authority
// would create an admin that does not exist in practice.
func TestRunNeverPromotesDisabledAccount(t *testing.T) {
	u := &user.User{ID: "u-off", Email: "off@corp.test", InstanceRole: permission.InstanceNone, Disabled: true}
	users := newFakeUsers(u)
	u.EmailVerified = true

	res, err := New(users, nil, discardLogger(), "off@corp.test").Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if users.byID["u-off"].InstanceRole != permission.InstanceNone {
		t.Fatalf("a disabled account was granted instance authority")
	}
	if len(res.KeptUnverified) != 1 {
		t.Fatalf("KeptUnverified = %v, want the account reported", res.KeptUnverified)
	}
}

// The whole point of the eligibility gate in a converging reconcile: an ineligible entry must
// not cause the working admin to be revoked. The attacker's row must be ignored entirely.
func TestRunIneligibleIdentityDoesNotRevokeExistingAdmin(t *testing.T) {
	owner := &user.User{ID: "u-owner", Email: "owner@corp.test", InstanceRole: permission.InstanceAdmin}
	squatter := &user.User{ID: "u-squatter", Email: "squat@corp.test", InstanceRole: permission.InstanceNone}
	users := newFakeUsers(owner, squatter)
	squatter.EmailVerified = false

	if _, err := New(users, nil, discardLogger(), "squat@corp.test").Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if users.byID["u-owner"].InstanceRole != permission.InstanceAdmin {
		t.Fatalf("the working admin was revoked because an ineligible identity was configured")
	}
	if users.byID["u-squatter"].InstanceRole != permission.InstanceNone {
		t.Fatalf("the ineligible account gained authority")
	}
}

// Post-condition: a deployment is never left without an administrator.
func TestRunLeavesAnAdminInPlace(t *testing.T) {
	users := newFakeUsers(&user.User{ID: "u1", Email: "a@x.io", InstanceRole: permission.InstanceAdmin})

	if _, err := New(users, nil, discardLogger(), "a@x.io").Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	count, err := users.CountInstanceAdmins(context.Background())
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if count < 1 {
		t.Fatalf("admins = %d after reconcile, want at least 1", count)
	}
}

// A list that matches no account must change nothing: an empty or entirely wrong config is
// "not configured", never "remove every admin".
func TestRunWithNoMatchingIdentityChangesNothing(t *testing.T) {
	users := newFakeUsers(
		&user.User{ID: "u1", Email: "only@x.io", InstanceRole: permission.InstanceAdmin},
	)

	res, err := New(users, nil, discardLogger(), "typo@nowhere.io").Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(users.writes) != 0 {
		t.Fatalf("writes = %d, want 0 when nothing resolves", len(users.writes))
	}
	if len(res.Unknown) != 1 {
		t.Fatalf("Unknown = %v, want the typo reported", res.Unknown)
	}
	if users.byID["u1"].InstanceRole != permission.InstanceAdmin {
		t.Fatalf("an admin was revoked because the config was wrong")
	}
}

// An id is accepted as well as an email, so a deployment can be configured unambiguously.
func TestRunResolvesByID(t *testing.T) {
	users := newFakeUsers(&user.User{ID: "u1", Email: "a@x.io", InstanceRole: permission.InstanceNone})

	if _, err := New(users, nil, discardLogger(), "u1").Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if users.byID["u1"].InstanceRole != permission.InstanceAdmin {
		t.Fatalf("id-based identity was not promoted")
	}
}

// A repository failure is surfaced, so the caller can log it. It is not swallowed into a
// silent success.
func TestRunSurfacesRepositoryErrors(t *testing.T) {
	users := &failingUsers{}
	_, err := New(users, nil, discardLogger(), "a@x.io").Run(context.Background())

	if err == nil {
		t.Fatal("expected an error from the repository")
	}
}

type failingUsers struct{}

func (f *failingUsers) FindByEmail(context.Context, string) (*user.User, error) {
	return nil, errors.New("db down")
}

func (f *failingUsers) FindByID(context.Context, string) (*user.User, error) {
	return nil, errors.New("db down")
}

func (f *failingUsers) UpdateInstanceRole(context.Context, string, permission.InstanceRole) error {
	return errors.New("db down")
}

func (f *failingUsers) ListInstanceAdmins(context.Context) ([]*user.User, error) {
	return nil, errors.New("db down")
}

func (f *failingUsers) CountInstanceAdmins(context.Context) (int, error) {
	return 0, errors.New("db down")
}

// fakeGrants records grant rows the reconciler writes.
type fakeGrants struct {
	created []*instancegrant.Grant
	revoked []string
}

func (f *fakeGrants) Create(_ context.Context, g *instancegrant.Grant) error {
	f.created = append(f.created, g)

	return nil
}

func (f *fakeGrants) RevokeLiveForUser(_ context.Context, userID string, _ permission.InstanceRole, _ string, _ time.Time) error {
	f.revoked = append(f.revoked, userID)

	return nil
}

// A bootstrap grant must leave a grant row as well as updating the column, or the grant table
// would silently disagree with the effective role and "who granted this" would be unanswerable.
func TestRunRecordsBootstrapGrantRow(t *testing.T) {
	users := newFakeUsers(&user.User{ID: "u1", Email: "a@x.io", InstanceRole: permission.InstanceNone})
	grants := &fakeGrants{}

	if _, err := New(users, nil, discardLogger(), "a@x.io").WithGrants(grants).Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(grants.created) != 1 {
		t.Fatalf("grant rows = %d, want 1", len(grants.created))
	}
	if grants.created[0].Source != instancegrant.SourceBootstrap {
		t.Fatalf("source = %q, want bootstrap", grants.created[0].Source)
	}
	if grants.created[0].ExpiresAt != nil {
		t.Fatal("a bootstrap grant is permanent and must have no expiry")
	}
	if grants.created[0].Role != permission.InstanceAdmin {
		t.Fatalf("role = %q", grants.created[0].Role)
	}
}

// A bootstrap revocation must end the grant row too, or EffectiveRole would keep reporting an
// authority the reconciler just removed.
func TestRunRevokesBootstrapGrantRow(t *testing.T) {
	users := newFakeUsers(
		&user.User{ID: "u1", Email: "keep@x.io", InstanceRole: permission.InstanceAdmin},
		&user.User{ID: "u2", Email: "drop@x.io", InstanceRole: permission.InstanceAdmin},
	)
	grants := &fakeGrants{}

	if _, err := New(users, nil, discardLogger(), "keep@x.io").WithGrants(grants).Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(grants.revoked) != 1 || grants.revoked[0] != "u2" {
		t.Fatalf("revoked = %v, want [u2]", grants.revoked)
	}
}

// No grant store wired: the reconciler must still work, just without the extra rows.
func TestRunWithoutGrantStoreStillWorks(t *testing.T) {
	users := newFakeUsers(&user.User{ID: "u1", Email: "a@x.io", InstanceRole: permission.InstanceNone})

	if _, err := New(users, nil, discardLogger(), "a@x.io").Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if users.byID["u1"].InstanceRole != permission.InstanceAdmin {
		t.Fatal("the column must still be updated")
	}
}
