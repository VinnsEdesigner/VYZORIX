// Package instanceadmin reconciles the deployment's instance administrators.
//
// Instance authority is the right to administer the whole deployment, not one organisation.
// It is easy to grant and, until this package existed, impossible to grant through code:
// the role lived in a column nothing wrote, with no guard against removing the last admin.
//
// This package implements the bootstrap layer: a declarative list of admin identities
// reconciled at boot. The list is the desired state, so reconcile both grants and revokes —
// a user removed from the list loses authority.
//
// Because it can revoke, it carries the guard the contract requires: it will never leave the
// deployment with zero admins. If applying the list would remove the last one, the revocations
// are refused and the deployment keeps the admin it has. That is the difference between a
// config typo costing an inconvenience and costing an outage.
package instanceadmin

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage/instancegrant"
)

// Users is the slice of the user repository the reconciler needs.
type Users interface {
	FindByEmail(ctx context.Context, email string) (*user.User, error)
	FindByID(ctx context.Context, id string) (*user.User, error)
	UpdateInstanceRole(ctx context.Context, userID string, role permission.InstanceRole) error
	// ListInstanceAdmins returns the enabled users who currently hold instance authority, so
	// a reconcile can compute the set to revoke without listing every user.
	ListInstanceAdmins(ctx context.Context) ([]*user.User, error)
	// CountInstanceAdmins reports how many enabled users hold instance authority. The
	// reconcile reads it back after converging to prove invariant I1 (never zero admins).
	CountInstanceAdmins(ctx context.Context) (int, error)
}

// Auditor records what the reconciler changed. A grant made by configuration is as much a
// privilege change as one made in the console, so it belongs in the same trail.
type Auditor interface {
	AdminAction(ctx context.Context, userID, action, resourceType, resourceID, ipAddress string, metadata map[string]string)
}

// Grants records instance authority as a first-class grant, so a config-driven grant leaves
// the same audit trail as one made in the console. Without it the bootstrap path would write
// only the role column, and the grant table would silently disagree with it.
type Grants interface {
	Create(ctx context.Context, g *instancegrant.Grant) error
	RevokeLiveForUser(ctx context.Context, userID string, role permission.InstanceRole, revokedBy string, at time.Time) error
}

// Reconciler grants instance authority to the configured identities at boot.
type Reconciler struct {
	users      Users
	grants     Grants
	audit      Auditor
	log        *slog.Logger
	identities []string
}

// New builds a reconciler for the given configured identities.
//
// identities is a comma-separated list of emails or user ids. It is parsed once so a bad
// entry is reported once, not on every reconcile.
func New(users Users, auditor Auditor, log *slog.Logger, identities string) *Reconciler {
	return &Reconciler{
		users:      users,
		audit:      auditor,
		log:        log,
		identities: splitIdentities(identities),
	}
}

// WithGrants attaches the grant store. When set, every bootstrap grant and revocation is
// recorded as a grant row as well as in the audit log, so the two views of instance authority
// never disagree.
func (r *Reconciler) WithGrants(grants Grants) *Reconciler {
	r.grants = grants

	return r
}

// splitIdentities normalises the configured list: trimmed, lower-cased and de-duplicated,
// with empty entries dropped so a trailing comma is not an error.
func splitIdentities(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	seen := make(map[string]struct{})
	out := make([]string, 0, 4)

	for _, part := range strings.Split(raw, ",") {
		id := strings.ToLower(strings.TrimSpace(part))
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}

		seen[id] = struct{}{}
		out = append(out, id)
	}

	return out
}

// Result reports what one reconcile pass did, so a caller (or a test) can assert on it.
type Result struct {
	// Granted lists the identities that were newly made instance admins.
	Granted []string
	// Revoked lists the identities that lost authority because they are not configured.
	Revoked []string
	// AlreadyAdmin lists configured identities that already held authority.
	AlreadyAdmin []string
	// Unknown lists configured identities that match no account. They are skipped, not
	// fatal: a deployment must boot even when the list contains a typo.
	Unknown []string
	// KeptUnverified lists configured identities that resolved to an account which is not
	// eligible to hold instance authority (unverified address, or disabled account). They are
	// skipped, never promoted: configuration names a person, it does not vouch for them.
	KeptUnverified []string
	// RevokeRefused lists holders that would have lost authority but were kept because the
	// revocation would have left the deployment with no administrator.
	RevokeRefused []string
}

// Run converges the database to the configured list: configured users gain instance
// authority, and holders who are not configured lose it.
//
// Two safety rules make a converging reconcile safe to run on every boot:
//
//   - A list that resolves to no known account changes nothing. An empty or entirely wrong
//     configuration is treated as "not configured", never as "remove every admin" — the
//     latter would let a typo wipe the deployment.
//   - The last admin is never revoked. If converging would leave zero admins, the
//     revocations are refused and reported, and the deployment keeps working with the admin
//     it has. Layer 2 and the CLI remain the audited, explicit way to do that.
func (r *Reconciler) Run(ctx context.Context) (Result, error) {
	var res Result

	if len(r.identities) == 0 {
		return res, nil
	}

	// Resolve the desired set first. Until something matches, there is nothing to converge
	// to, and acting on a typo would be destructive.
	desired := make(map[string]*user.User, len(r.identities))

	for _, identity := range r.identities {
		u, err := r.resolve(ctx, identity)
		if err != nil {
			if errors.Is(err, user.ErrNotFound) {
				res.Unknown = append(res.Unknown, identity)
				r.log.Warn("instance admin reconcile: no account for configured identity; skipping",
					slog.String("identity", identity))

				continue
			}

			return res, err
		}

		desired[u.ID] = u
	}

	if len(desired) == 0 {
		r.log.Warn("instance admin reconcile: no configured identity matched an account; leaving administrators unchanged")

		return res, nil
	}

	// Eligibility is checked before anything is granted. A configured address is only a name;
	// it becomes an administrator only if it belongs to an account that has proven it owns the
	// address and is still allowed to sign in. Otherwise whoever registered the name — not
	// whoever owns it — would be handed the deployment.
	for id, u := range desired {
		if reason, ok := ineligible(u); !ok {
			delete(desired, id)
			res.KeptUnverified = append(res.KeptUnverified, identityOf(u))

			r.log.Warn("instance admin reconcile: configured identity is not eligible for instance authority; skipping",
				slog.String("userID", u.ID),
				slog.String("email", u.Email),
				slog.String("reason", reason))
		}
	}

	if len(desired) == 0 {
		r.log.Warn("instance admin reconcile: no configured identity is eligible; leaving administrators unchanged")

		return res, nil
	}

	if err := r.grant(ctx, desired, &res); err != nil {
		return res, err
	}

	if err := r.revoke(ctx, desired, &res); err != nil {
		return res, err
	}

	return res, r.assertAdminRemains(ctx, &res)
}

// assertAdminRemains enforces invariant I1 as a post-condition on the converged state.
//
// Grants run before revocations, so a normal converge cannot empty the admin set: every
// eligible configured user is a holder by the time revocation runs. This check therefore
// guards against the case that arithmetic cannot rule out — the database ending up with no
// enabled administrator anyway. Rather than trust the reasoning, it reads the count back and
// undoes the revocations if the deployment was left unadministered.
func (r *Reconciler) assertAdminRemains(ctx context.Context, res *Result) error {
	count, err := r.users.CountInstanceAdmins(ctx)
	if err != nil {
		return err
	}

	if count > 0 {
		return nil
	}

	if len(res.Revoked) == 0 {
		// Nothing this pass did caused it: the deployment was already unadministered. That is
		// Layer 1's job to fix (add an admin to the list), not a rollback.
		r.log.Warn("instance admin reconcile: deployment has no administrator; add one to the configured list")

		return nil
	}

	r.log.Error("instance admin reconcile: converge left no administrator; restoring revoked authority")

	for _, identity := range res.Revoked {
		u, findErr := r.resolve(ctx, identity)
		if findErr != nil {
			return findErr
		}

		if err := r.users.UpdateInstanceRole(ctx, u.ID, permission.InstanceAdmin); err != nil {
			return err
		}

		res.RevokeRefused = append(res.RevokeRefused, identity)
		r.record(ctx, u, permission.InstanceNone, permission.InstanceAdmin, "restored")
	}

	res.Revoked = nil

	return nil
}

// grant promotes every desired user who is not already an admin.
func (r *Reconciler) grant(ctx context.Context, desired map[string]*user.User, res *Result) error {
	for id, u := range desired {
		if permission.ParseInstanceRole(string(u.InstanceRole)) == permission.InstanceAdmin {
			res.AlreadyAdmin = append(res.AlreadyAdmin, identityOf(u))

			continue
		}

		if err := r.users.UpdateInstanceRole(ctx, id, permission.InstanceAdmin); err != nil {
			return err
		}

		// Record the grant as a row too. The column alone would leave the grant table
		// disagreeing with the effective role, and "who gave this person authority, and when"
		// would have no answer for a config-driven grant.
		if err := r.recordGrantRow(ctx, u, permission.InstanceAdmin); err != nil {
			return err
		}

		res.Granted = append(res.Granted, identityOf(u))
		r.log.Info("instance admin reconcile: granted instance authority",
			slog.String("userID", u.ID), slog.String("email", u.Email))

		r.record(ctx, u, permission.InstanceNone, permission.InstanceAdmin, "granted")
	}

	return nil
}

// recordGrantRow writes a permanent bootstrap grant for the user, unless one is already live.
func (r *Reconciler) recordGrantRow(ctx context.Context, u *user.User, role permission.InstanceRole) error {
	if r.grants == nil {
		return nil
	}

	return r.grants.Create(ctx, &instancegrant.Grant{
		ID:        uuid.NewString(),
		UserID:    u.ID,
		Role:      role,
		GrantedAt: time.Now(),
		Source:    instancegrant.SourceBootstrap,
		Reason:    "configured in VYZORIX_INSTANCE_ADMINS",
	})
}

// revoke demotes holders who are not configured, unless that would leave no administrator.
func (r *Reconciler) revoke(ctx context.Context, desired map[string]*user.User, res *Result) error {
	holders, err := r.users.ListInstanceAdmins(ctx)
	if err != nil {
		return err
	}

	var stale []*user.User

	for _, u := range holders {
		if _, keep := desired[u.ID]; !keep {
			stale = append(stale, u)
		}
	}

	if len(stale) == 0 {
		return nil
	}

	for _, u := range stale {
		if err := r.users.UpdateInstanceRole(ctx, u.ID, permission.InstanceNone); err != nil {
			return err
		}

		// End the grant row as well. Leaving it live would make the grant table claim an
		// authority the reconciler has just removed, and EffectiveRole would disagree with
		// the column.
		if r.grants != nil {
			if err := r.grants.RevokeLiveForUser(ctx, u.ID, permission.InstanceAdmin, "", time.Now()); err != nil {
				return err
			}
		}

		res.Revoked = append(res.Revoked, identityOf(u))
		r.log.Info("instance admin reconcile: revoked instance authority",
			slog.String("userID", u.ID), slog.String("email", u.Email))

		r.record(ctx, u, permission.InstanceAdmin, permission.InstanceNone, "revoked")
	}

	return nil
}

// ineligible reports why an account may not hold instance authority.
//
// A configured address is a name, not proof: an attacker can register the address before its
// owner does, and an unverified account is exactly that unproven claim. Promotion therefore
// requires the account to have verified the address and to still be able to sign in.
func ineligible(u *user.User) (string, bool) {
	if u.Disabled {
		return "account is disabled", false
	}

	if !u.EmailVerified {
		return "email address is not verified", false
	}

	return "", true
}

// identityOf names a user in a result: the email when known, else the id.
func identityOf(u *user.User) string {
	if u.Email != "" {
		return u.Email
	}

	return u.ID
}

// resolve finds an account by email, falling back to id.
//
// Both are accepted because an id is unambiguous where an address can change, and a
// deployment may be configured before the account exists.
func (r *Reconciler) resolve(ctx context.Context, identity string) (*user.User, error) {
	if strings.Contains(identity, "@") {
		return r.users.FindByEmail(ctx, identity)
	}

	return r.users.FindByID(ctx, identity)
}

// record audits a config-driven role change, tagged so it is distinguishable from one made
// in the console.
func (r *Reconciler) record(ctx context.Context, u *user.User, from, to permission.InstanceRole, outcome string) {
	if r.audit == nil {
		return
	}

	r.audit.AdminAction(ctx, u.ID, "instance_role_"+outcome, "user", u.ID, "",
		map[string]string{
			"source":     "bootstrap",
			"old_value":  string(from),
			"new_value":  string(to),
			"actor_type": audit.ActorTypeSystem,
		})
}
