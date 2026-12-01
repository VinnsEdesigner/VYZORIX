package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/shared"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	infraSession "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage/instancegrant"
)

// ListUsersQuery narrows an admin user list request.
type ListUsersQuery struct {
	Search string
	Sort   string
	// OrgID is the organisation the administrator is acting in. It is the
	// authorisation boundary of the listing: only members of this org are returned.
	OrgID string
	// Status filters the membership lifecycle. Empty means every state except
	// removed, so a caller sees suspended members too unless it asks otherwise.
	Status string
	Desc   bool
	Page   int
	Limit  int
}

// maxAdminUserPageSize caps the page size for the admin user list.
const maxAdminUserPageSize = 100

// ListOrgUsers returns a page of the organisation's members. The listing is
// joined on membership, so an administrator of one organisation can never
// enumerate another's accounts: there is no deployment-wide user list reachable
// with an org role.
func (s *AuthService) ListOrgUsers(ctx context.Context, q ListUsersQuery) ([]dto.OrgUserResponse, int, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > maxAdminUserPageSize {
		limit = maxAdminUserPageSize
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * limit

	rows, total, err := s.userRepo.ListByOrganization(ctx, q.OrgID, limit, offset, q.Search, q.Sort, q.Desc, q.Status)
	if err != nil {
		return nil, 0, err
	}

	out := make([]dto.OrgUserResponse, len(rows))
	for i, row := range rows {
		out[i] = orgUserResponse(row)
	}

	return out, total, nil
}

// orgUserResponse maps a membership-joined row to the wire shape.
func orgUserResponse(row *user.OrganizationUser) dto.OrgUserResponse {
	resp := dto.OrgUserResponse{
		ID:            row.ID,
		Email:         row.Email,
		Name:          row.Name,
		AvatarURL:     row.AvatarURL,
		Role:          row.Role,
		Status:        row.Status,
		JoinedAt:      row.JoinedAt.UnixMilli(),
		CreatedAt:     row.CreatedAt.UnixMilli(),
		MFAEnabled:    row.MFAEnabled,
		EmailVerified: row.EmailVerified,
		Disabled:      row.Disabled,
		MemberID:      row.MemberID,
	}
	if row.LastSeenAt != nil {
		ms := row.LastSeenAt.UnixMilli()
		resp.LastSeenAt = &ms
	}

	return resp
}

// OrgUserStats is the per-role member count plus the pending invitation count for
// one organisation.
type OrgUserStats struct {
	ByRole         map[string]int
	Total          int
	PendingInvites int
}

// UserStats counts the organisation's members by role and its pending
// invitations. Counting here rather than in the client keeps the tab header one
// query instead of a page-by-page tally.
func (s *AuthService) UserStats(ctx context.Context, orgID string) (*OrgUserStats, error) {
	rows, err := s.memberRepo.FindByOrganization(ctx, orgID)
	if err != nil {
		return nil, err
	}

	stats := &OrgUserStats{ByRole: map[string]int{}}
	for _, m := range rows {
		if m.Lifecycle == organization.MemberLifecycleRemoved {
			continue
		}
		stats.ByRole[string(m.Role)]++
		stats.Total++
	}

	pending, err := s.invitationRepo.CountPendingByOrganization(ctx, orgID)
	if err != nil {
		return nil, err
	}
	stats.PendingInvites = pending

	return stats, nil
}

// CreateUser creates a new user (admin only).
func (s *AuthService) CreateUser(ctx context.Context, req *dto.RegisterRequest) (*user.User, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	existing, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil && err != user.ErrNotFound {
		return nil, err
	}

	if existing != nil {
		return nil, application.ErrEmailExists
	}

	passwordHash, err := s.passwordHasher.Hash(req.Password)
	if err != nil {
		return nil, err
	}

	role := user.RoleOperator //nolint:wastedassign // Role assignment deferred to membership creation.
	if req.Role != "" {
		role = user.UserRole(req.Role)
		if !role.IsValid() {
			return nil, application.ErrInvalidInput
		}
	}

	now := time.Now()
	id := shared.GenerateID()

	user := &user.User{
		ID:           id,
		Email:        email,
		Name:         strings.TrimSpace(req.Name),
		PasswordHash: passwordHash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}

	return user, nil
}

// GetUserByID retrieves a user with memberships loaded, so the role resolves.
func (s *AuthService) GetUserByID(ctx context.Context, id string) (*user.User, error) {
	op, err := s.userRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.memberRepo != nil {
		if memberships, err := s.memberRepo.ListByUser(ctx, id); err == nil {
			op.Memberships = memberships
		}
	}
	return op, nil
}

// GetOrgUser returns a user only if they hold a membership in orgID. The
// membership is the authorisation boundary: a caller acting in one organisation
// must not be able to read an account that belongs to another, so a missing
// membership is reported as "not found" rather than "forbidden" — the caller
// learns nothing about accounts outside its org.
func (s *AuthService) GetOrgUser(ctx context.Context, orgID, userID string) (*user.OrganizationUser, error) {
	if s.memberRepo == nil {
		return nil, application.ErrInternal
	}

	member, err := s.memberRepo.FindIncludingRemoved(ctx, userID, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return nil, application.ErrUserNotFound
		}
		return nil, err
	}
	// The detail page is also how a suspended member is inspected and reinstated, so
	// only a removed membership counts as "not a member".
	if member.IsRemoved() {
		return nil, application.ErrUserNotFound
	}

	op, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, application.ErrUserNotFound
		}
		return nil, err
	}

	out := &user.OrganizationUser{
		User:     *op,
		MemberID: member.ID,
		Role:     string(member.Role),
		Status:   string(member.Lifecycle),
		JoinedAt: member.JoinedAt,
	}
	if last, ok, lastErr := s.userRepo.LastLoginAt(ctx, userID); lastErr == nil && ok {
		out.LastSeenAt = &last
	}

	return out, nil
}

// VerifyJWT verifies a JWT token and returns the claims.
func (s *AuthService) VerifyJWT(token string) (*infraauth.UserClaims, error) {
	if s.jwtManager == nil {
		return nil, infraauth.ErrInvalidToken
	}

	return s.jwtManager.Verify(token)
}

// SetUserDisabled stamps or clears disabled_at. Disabling also revokes sessions.
func (s *AuthService) SetUserDisabled(ctx context.Context, userID string, disabled bool) (*user.User, error) {
	op, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, application.ErrUserNotFound
		}
		return nil, err
	}

	// Disabling an administrator takes them out of the administrator set: a disabled account
	// cannot sign in, so it is not an administrator in any useful sense. That makes this a
	// path to an unadministered deployment, so it carries the same last-admin guard as a
	// demotion. Re-enabling never needs it.
	if disabled && !op.Disabled && permission.ParseInstanceRole(string(op.InstanceRole)) == permission.InstanceAdmin {
		count, countErr := s.countInstanceAdmins(ctx)
		if countErr != nil {
			return nil, countErr
		}

		if count <= 1 {
			return nil, application.ErrCannotRemoveLastInstanceAdmin
		}
	}

	var at *time.Time
	if disabled {
		now := time.Now()
		at = &now
	}
	if err := s.userRepo.SetDisabled(ctx, userID, at); err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, application.ErrUserNotFound
		}
		return nil, err
	}

	if disabled && s.sessionRepo != nil {
		_ = s.sessionRepo.RevokeAllUserSessions(ctx, userID)
	}

	op.Disabled = disabled
	if disabled {
		op.DisabledAt = at
	} else {
		op.DisabledAt = nil
	}
	return op, nil
}

// ListUserSessions returns a user's active sessions (admin view).
func (s *AuthService) ListUserSessions(ctx context.Context, userID string) ([]*infraSession.Session, error) {
	if s.sessionManager == nil {
		return nil, application.ErrInternal
	}
	if _, err := s.userRepo.FindByID(ctx, userID); err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, application.ErrUserNotFound
		}
		return nil, err
	}
	return s.sessionManager.ListActiveSessions(ctx, userID)
}

// RevokeUserSession revokes one of the user's sessions. Ownership is checked, so
// a guessed ID cannot revoke an unrelated session.
func (s *AuthService) RevokeUserSession(ctx context.Context, userID, sessionID string) error {
	if s.sessionManager == nil {
		return application.ErrInternal
	}
	sessions, err := s.sessionManager.ListActiveSessions(ctx, userID)
	if err != nil {
		return err
	}
	for _, sess := range sessions {
		if sess.ID == sessionID {
			return s.sessionManager.RevokeSession(ctx, sessionID)
		}
	}
	return application.ErrUserNotFound
}

// RevokeAllUserSessions revokes every active session of a user.
func (s *AuthService) RevokeAllUserSessions(ctx context.Context, userID string) (int, error) {
	if s.sessionManager == nil {
		return 0, application.ErrInternal
	}
	sessions, err := s.sessionManager.ListActiveSessions(ctx, userID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, sess := range sessions {
		if err := s.sessionManager.RevokeSession(ctx, sess.ID); err == nil {
			count++
		}
	}
	return count, nil
}

// DeleteUser deletes a user (admin only).
// Implements the user deletion flow:.
// 1. Check if user is last super_admin of any org - CANNOT delete if so.
// 2. Cancel pending invitations sent by user.
// 3. Remove from all org memberships.
// 4. Delete sessions.
// DeleteUser deletes a user (admin only).
// Implements the user deletion flow:.
// 1. Check if user is last super_admin of any org - CANNOT delete if so.
// 2. Cancel pending invitations sent by user.
// 3. Remove from all org memberships.
// 4. Delete sessions.
// 5. Delete user record.
func (s *AuthService) DeleteUser(ctx context.Context, userID string) error {
	op, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return application.ErrUserNotFound
		}
		return err
	}

	// Deleting an administrator removes them from the administrator set, so the
	// deployment must not be left without one. Same guard as a demotion or a disable.
	if permission.ParseInstanceRole(string(op.InstanceRole)) == permission.InstanceAdmin {
		count, countErr := s.countInstanceAdmins(ctx)
		if countErr != nil {
			return countErr
		}

		if count <= 1 {
			return application.ErrCannotRemoveLastInstanceAdmin
		}
	}

	// Check if user is the last super_admin of any organization.
	memberships, err := s.memberRepo.ListByUser(ctx, userID)
	if err != nil {
		return err
	}

	for _, m := range memberships {
		if m.Role.IsSuperAdmin() && m.IsActive() {
			// Check if this is the last super_admin.
			count, err := s.memberRepo.CountSuperAdminsByOrganization(ctx, m.OrganizationID)
			if err != nil {
				return err
			}
			if count <= 1 {
				return application.ErrCannotDeleteLastSuperAdmin
			}
		}
	}

	// Cancel all pending invitations sent by this user.
	if err := s.invitationRepo.SoftDeleteByInvitedBy(ctx, userID); err != nil {
		return err
	}

	// Remove from all organization memberships.
	if err := s.memberRepo.SoftDeleteByUser(ctx, userID); err != nil {
		return err
	}

	// Delete all sessions for this user.
	if err := s.sessionRepo.DeleteByUserID(ctx, userID); err != nil {
		return err
	}

	// Delete the user record.
	if err := s.userRepo.Delete(ctx, userID); err != nil {
		return err
	}

	_ = op // op loaded for validation above.
	return nil
}

// DeleteOwnAccount deletes the user's own account.
// Requires password confirmation and follows the deletion flow.
func (s *AuthService) DeleteOwnAccount(ctx context.Context, userID, password string) error {
	op, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return application.ErrUserNotFound
		}
		return err
	}

	// Verify password.
	if op.PasswordHash != "" {
		if verifyErr := s.passwordHasher.Verify(password, op.PasswordHash); verifyErr != nil {
			return application.ErrInvalidCredentials
		}
	}

	// Check if user is the last super_admin of any organization.
	memberships, err := s.memberRepo.ListByUser(ctx, userID)
	if err != nil {
		return err
	}

	for _, m := range memberships {
		if m.Role.IsSuperAdmin() && m.IsActive() {
			count, countErr := s.memberRepo.CountSuperAdminsByOrganization(ctx, m.OrganizationID)
			if countErr != nil {
				return countErr
			}
			if count <= 1 {
				return application.ErrCannotDeleteLastSuperAdmin
			}
		}
	}

	// Cancel all pending invitations sent by this user.
	if err := s.invitationRepo.SoftDeleteByInvitedBy(ctx, userID); err != nil {
		return err
	}

	// Remove from all organization memberships.
	if err := s.memberRepo.SoftDeleteByUser(ctx, userID); err != nil {
		return err
	}

	// Delete all sessions for this user.
	if err := s.sessionRepo.DeleteByUserID(ctx, userID); err != nil {
		return err
	}

	// Delete the user record.
	return s.userRepo.Delete(ctx, userID)
}

// GetDevicesByUser returns all devices owned by a user (for deletion warning).
func (s *AuthService) GetDevicesByUser(ctx context.Context, userID string) (int, error) {
	return s.deviceRepo.CountByUser(ctx, userID)
}

// SetInstanceRole changes a user's deployment-wide authority.
//
// Three guards, each protecting a different failure:
//
//   - The caller may not change their own role. Self-promotion is the obvious attack, and
//     self-demotion is the common accident that locks an admin out of their own deployment.
//   - A demotion may not remove the last enabled administrator. That state has no in-app way
//     back, so it is refused rather than performed and reported.
//   - The role must be one that exists; an unknown string is rejected rather than stored.
//
// The route is instance-scoped, so "may the caller act at all" is decided by
// requireInstanceScope. This answers the data question: is *this* change safe.
func (s *AuthService) SetInstanceRole(ctx context.Context, actorID, targetID string, role permission.InstanceRole) (*user.User, permission.InstanceRole, error) {
	if !role.IsValid() {
		return nil, "", application.ErrInvalidInstanceRole
	}

	if actorID != "" && actorID == targetID {
		return nil, "", application.ErrCannotChangeOwnInstanceRole
	}

	target, err := s.userRepo.FindByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, "", application.ErrUserNotFound
		}

		return nil, "", err
	}

	// Captured before the write, and resolved the same way every reader resolves it: the
	// column alone would report a grant-only admin as "none", so a revoke would look like a
	// no-op and silently do nothing.
	previous := permission.ParseInstanceRole(string(target.InstanceRole))
	if s.instanceGrants != nil {
		if live, liveErr := s.instanceGrants.EffectiveRole(ctx, targetID); liveErr == nil {
			previous = live
		}
	}

	if previous == role {
		// Idempotent: asking for the role the account already holds is a no-op, not an error.
		return target, previous, nil
	}

	// Only a demotion can lower the administrator count, so only a demotion needs the guard.
	if previous == permission.InstanceAdmin && role != permission.InstanceAdmin {
		count, countErr := s.countInstanceAdmins(ctx)
		if countErr != nil {
			return nil, "", countErr
		}

		if count <= 1 {
			return nil, "", application.ErrCannotRemoveLastInstanceAdmin
		}
	}

	if err := s.userRepo.UpdateInstanceRole(ctx, targetID, role); err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, "", application.ErrUserNotFound
		}

		return nil, "", err
	}

	// End the grant rows as well as clearing the column. Writing only the column left a
	// revoked admin with a live grant, and the effective role — which every guard reads —
	// kept reporting authority the console had already taken away.
	if s.instanceGrants != nil {
		if err := s.instanceGrants.RevokeAllLiveForUser(ctx, targetID, actorID, time.Now()); err != nil {
			return nil, "", err
		}

		// A demotion to a real role (viewer) still needs a grant row, or the new role would
		// exist only in the column and the resolver would not see it.
		if role != permission.InstanceNone {
			if err := s.instanceGrants.Create(ctx, &instancegrant.Grant{
				ID:        uuid.NewString(),
				UserID:    targetID,
				Role:      role,
				GrantedBy: actorID,
				GrantedAt: time.Now(),
				Source:    instancegrant.SourceAPI,
			}); err != nil {
				return nil, "", err
			}
		}
	}

	target.InstanceRole = role

	return target, previous, nil
}

// FindVerifiedInstanceUser resolves ONE account by its email and display name.
//
// This replaces a deployment-wide listing on purpose. The roster of accounts is personal
// data, and instance authority is not a reason to read it: an administrator acting on a
// person needs that person, not everyone. Requiring the exact pair — and only answering for
// an account that has verified its address — means the endpoint cannot be used to enumerate
// who has signed up.
//
// The caller gets ErrUserNotFound for every kind of miss, so a wrong name and a wrong address
// are indistinguishable from outside.
func (s *AuthService) FindVerifiedInstanceUser(ctx context.Context, email, name string) (*user.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)

	if email == "" || name == "" {
		return nil, application.ErrUserNotFound
	}

	found, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, application.ErrUserNotFound
		}

		return nil, err
	}

	// Both facts must match. The name is compared case-insensitively but exactly otherwise:
	// a prefix match would let "Vin" resolve "Vinns", which is the enumeration this endpoint
	// exists to prevent.
	if !strings.EqualFold(strings.TrimSpace(found.Name), name) {
		return nil, application.ErrUserNotFound
	}

	// An unverified account has not proven it owns the address, so it is not a person an
	// administrator can be acting on. It also must not be discoverable.
	if !found.EmailVerified {
		return nil, application.ErrUserNotFound
	}

	return found, nil
}

// ListInstanceAdmins returns the accounts that currently hold instance authority.
//
// This lists administrators, not accounts. The distinction is the whole privacy argument: a
// deployment's roster of everyone who signed up is personal data, but "who administers this
// deployment" is a fact an administrator must be able to see in order to avoid locking
// themselves out — and to know who to talk to about a change. Only accounts with a live
// instance grant are returned, never plain members.
func (s *AuthService) ListInstanceAdmins(ctx context.Context) ([]*user.User, error) {
	const (
		pageSize = 500
		maxPages = 40
	)

	var out []*user.User

	for page := 0; page < maxPages; page++ {
		batch, total, err := s.userRepo.List(ctx, pageSize, page*pageSize)
		if err != nil {
			return nil, err
		}

		for _, u := range batch {
			role := permission.ParseInstanceRole(string(u.InstanceRole))
			if s.instanceGrants != nil {
				if live, grantErr := s.instanceGrants.EffectiveRole(ctx, u.ID); grantErr == nil {
					role = live
				}
			}

			if role == permission.InstanceNone {
				continue
			}

			// Reflect the effective role, so an expired elevation is not reported as live.
			u.InstanceRole = role
			out = append(out, u)
		}

		if len(batch) < pageSize || page*pageSize+len(batch) >= total {
			break
		}
	}

	return out, nil
}

// GrantInstanceRole grants instance authority, optionally as a just-in-time elevation.
//
// Two ways to become an administrator, both recorded as a grant rather than a flag flip:
//
//   - permanent: ttl == 0. The grant has no expiry and lasts until it is revoked.
//   - just-in-time: ttl > 0. The grant expires on its own. Nothing has to run to undo it —
//     every guard reads the effective role from live grants, so a lapsed elevation simply
//     stops counting.
//
// The stored column is updated to match a permanent grant so existing reads keep working,
// but a JIT grant deliberately does NOT touch it: the column has no expiry, so writing it
// would leave authority behind after the elevation lapses.
func (s *AuthService) GrantInstanceRole(ctx context.Context, actorID, targetID string, role permission.InstanceRole, ttl time.Duration, reason string) error {
	if role != permission.InstanceAdmin && role != permission.InstanceViewer {
		return application.ErrInvalidInstanceRole
	}

	if actorID != "" && actorID == targetID {
		return application.ErrCannotChangeOwnInstanceRole
	}

	if ttl < 0 || ttl > maxElevationTTL {
		return application.ErrInvalidTTL
	}

	target, err := s.userRepo.FindByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return application.ErrUserNotFound
		}

		return err
	}

	// An unverified account has not proven it owns its address, so it must not be handed
	// deployment authority — the same rule the bootstrap reconciler applies.
	if !target.EmailVerified {
		return application.ErrUserNotFound
	}

	// A time-boxed elevation needs a store that can hold the expiry. Without one it would be
	// written to the permanent column and outlive its own window, so it is refused rather
	// than silently granted forever.
	if ttl > 0 && s.instanceGrants == nil {
		return application.ErrInvalidTTL
	}

	now := time.Now()

	if s.instanceGrants != nil {
		grant := &instancegrant.Grant{
			ID:        uuid.NewString(),
			UserID:    targetID,
			Role:      role,
			GrantedBy: actorID,
			GrantedAt: now,
			Reason:    reason,
			Source:    instancegrant.SourceAPI,
		}

		if ttl > 0 {
			expires := now.Add(ttl)
			grant.ExpiresAt = &expires
			grant.Source = instancegrant.SourceJIT
		}

		if err := s.instanceGrants.Create(ctx, grant); err != nil {
			return err
		}

		// A time-boxed elevation must not be written to the permanent column, or it would
		// outlive its own expiry.
		if ttl > 0 {
			return nil
		}
	}

	return s.userRepo.UpdateInstanceRole(ctx, targetID, role)
}

// maxElevationTTL bounds a just-in-time elevation at 24 hours.
//
// The ceiling is the safety property: an "elevation" long enough to be permanent is a
// permanent grant, and should be made as one where it is visible as such.
const maxElevationTTL = 24 * time.Hour

// countInstanceAdmins reports how many enabled users hold instance admin authority.
//
// It reads the same store the guard reads. Counting the role column instead made a
// grant-only admin invisible to the invariant, which allowed a change that left the
// deployment with nobody able to administer it.
func (s *AuthService) countInstanceAdmins(ctx context.Context) (int, error) {
	if s.instanceGrants != nil {
		return s.instanceGrants.CountAdmins(ctx)
	}

	return s.userRepo.CountInstanceAdmins(ctx)
}
