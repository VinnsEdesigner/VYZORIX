package organization

import (
	"context"
	"errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"log/slog"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/google/uuid"
)

var (
	ErrCannotRemoveLastSuperAdmin = errors.New("cannot remove the last super_admin")
	ErrCannotModifyHigherRole     = errors.New("cannot modify member with equal or higher role")
	ErrNotOrgMember               = errors.New("operator is not a member of this organization")
)

// MemberService handles organization member operations.
type MemberService struct {
	memberRepo organization.MemberRepository
	orgRepo    organization.OrganizationRepository
	authSvc    *auth.AuthService
	logger     *slog.Logger
	// notifier tells a member that their access changed. Optional: a deployment with
	// notifications unconfigured still works, it just stays silent.
	notifier    MemberNotifier
	auditLogger *audit.Logger
}

// MemberNotifier tells a member their access changed. It is an interface so this
// package does not depend on the notification application, and so a test can assert
// that the *reason* reaches the person rather than only the log.
type MemberNotifier interface {
	NotifyMemberAccessChanged(ctx context.Context, n MemberAccessChange) error
}

// MemberAccessChange describes one access change, in the words the member should see.
type MemberAccessChange struct {
	// Reason is what the administrator typed. It is shown to the member verbatim, so
	// it is the whole point of the change being explainable.
	Reason string
	// MemberEmail and MemberName identify the recipient on channels that need a name.
	MemberEmail string
	MemberName  string
	// Trigger is one of "suspended", "reinstated", "removed", "role_changed".
	Trigger          string
	UserID           string
	OrganizationID   string
	OrganizationName string
	// ActorUserID is the account that made the change; the notifier resolves it to an
	// address so the member knows whom to ask.
	ActorUserID string
	// ActorEmail is who made the change, filled by the notifier when it can resolve it.
	ActorEmail   string
	PreviousRole string
	NewRole      string
}

// SetNotifier wires the member notifier. Called after construction because the
// notification service is built after the member service.
func (s *MemberService) SetNotifier(n MemberNotifier) { s.notifier = n }

// FindMember returns one member of the organisation, for a caller that needs the
// target's name or email — for an audit line, or to address a notification.
func (s *MemberService) FindMember(ctx context.Context, orgID, memberID string) (*organization.OrganizationMember, error) {
	member, err := s.memberRepo.FindByID(ctx, memberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return nil, organization.ErrMemberNotFound
		}

		return nil, err
	}

	if member.OrganizationID != orgID {
		return nil, organization.ErrMemberNotFound
	}

	return member, nil
}

// NewMemberService creates a new MemberService.
func NewMemberService(
	memberRepo organization.MemberRepository,
	orgRepo organization.OrganizationRepository,
	authSvc *auth.AuthService,
	logger *slog.Logger,
) *MemberService {
	if logger == nil {
		logger = slog.Default()
	}
	return &MemberService{
		memberRepo: memberRepo,
		orgRepo:    orgRepo,
		authSvc:    authSvc,
		logger:     logger,
	}
}

// AddMember adds a member to an organization (called after invitation acceptance).
func (s *MemberService) AddMember(ctx context.Context, orgID, userID string, role organization.OrganizationRole, invitedBy string) (*organization.OrganizationMember, error) {
	// Validate role - super_admin cannot be invited.
	if role == organization.RoleSuperAdmin {
		return nil, organization.ErrCannotInviteSuperAdmin
	}

	// Check if already a member. Including removed rows: an archived membership is
	// what a re-invitation reactivates, and FindByUserAndOrg filters to active.
	existing, err := s.memberRepo.FindIncludingRemoved(ctx, userID, orgID)
	if err != nil && !errors.Is(err, organization.ErrMemberNotFound) {
		return nil, err
	}
	if existing != nil {
		switch {
		case existing.IsActive(), existing.IsSuspended():
			return nil, organization.ErrMemberExists
		case existing.IsRemoved():
			// They left (or were removed) earlier. The row was archived, not
			// deleted, so re-inviting reactivates it: same membership id, same join
			// date, and every record that referenced them still resolves.
			if rejoinErr := existing.Rejoin(); rejoinErr != nil {
				return nil, rejoinErr
			}
			existing.UpdateRole(role)
			existing.InvitedBy = &invitedBy
			if updateErr := s.memberRepo.Update(ctx, existing); updateErr != nil {
				return nil, updateErr
			}

			s.logger.Info("member rejoined organization",
				"org_id", orgID,
				"user_id", userID,
				"role", role,
			)

			return existing, nil
		}
	}

	// Check org member limit.
	org, err := s.orgRepo.FindByID(ctx, orgID)
	if err != nil {
		return nil, err
	}

	if !org.CanAddMember() {
		return nil, organization.ErrMaxMembersReached
	}

	// Use domain constructor for new member.
	member := organization.NewMember(uuid.New().String(), orgID, userID, role)
	member.InvitedBy = &invitedBy

	if err := s.memberRepo.Create(ctx, member); err != nil {
		return nil, err
	}

	s.logger.Info("member added to organization",
		"org_id", orgID,
		"user_id", userID,
		"role", role,
	)

	return member, nil
}

// LeaveOrganization is a member removing themselves.
//
// It archives the membership rather than deleting it. The organisation keeps every
// record it holds (they are keyed to the organisation, not to the membership), and
// the membership row keeps its id and join date, so a later invitation can
// reactivate it. Leaving is therefore reversible by invitation alone — which is what
// lets someone step away and come back to the state they left.
func (s *MemberService) LeaveOrganization(ctx context.Context, userID, orgID string) error {
	member, err := s.memberRepo.FindByUserAndOrg(ctx, userID, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return ErrNotOrgMember
		}
		return err
	}
	if !member.IsActive() && !member.IsSuspended() {
		return ErrNotOrgMember
	}

	// An organisation must keep an owner. Handing ownership over first is a
	// deliberate act; leaving must not silently strand the organisation.
	if member.Role == organization.RoleSuperAdmin {
		supers, countErr := s.memberRepo.CountSuperAdminsByOrganization(ctx, orgID)
		if countErr != nil {
			return countErr
		}
		if supers <= 1 {
			return ErrCannotRemoveLastSuperAdmin
		}
	}

	if err := member.Remove(); err != nil {
		return err
	}
	if err := s.memberRepo.Update(ctx, member); err != nil {
		return err
	}

	s.logger.Info("member left organization",
		"org_id", orgID,
		"user_id", userID,
		"member_id", member.ID,
	)

	return nil
}

// RemoveMember removes a member from an organization.
func (s *MemberService) RemoveMember(ctx context.Context, orgID, memberID, actorUserID, reason string) error {
	// Get the member to remove.
	member, err := s.memberRepo.FindByID(ctx, memberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return organization.ErrMemberNotFound
		}
		return err
	}

	// Verify member belongs to this org.
	if member.OrganizationID != orgID {
		return organization.ErrMemberNotFound
	}

	// Check if member is active.
	if !member.IsActive() {
		return organization.ErrMemberNotFound
	}

	// Get actor's membership to check permissions.
	actorMember, err := s.memberRepo.FindByUserAndOrg(ctx, actorUserID, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return organization.ErrForbidden
		}
		return err
	}

	// Cannot remove self.
	if member.UserID == actorUserID {
		return errors.New("cannot remove yourself from organization")
	}

	// Cannot remove if actor has equal or lower role.
	if actorMember.Role.Level() <= member.Role.Level() {
		return ErrCannotModifyHigherRole
	}

	// If removing super_admin, check if it's the last one.
	if member.Role == organization.RoleSuperAdmin {
		superAdminCount, err := s.memberRepo.CountSuperAdminsByOrganization(ctx, orgID)
		if err != nil {
			return err
		}
		if superAdminCount <= 1 {
			return ErrCannotRemoveLastSuperAdmin
		}
	}

	previousStatus := member.Lifecycle

	// Soft delete the membership.
	if err := s.memberRepo.SoftDelete(ctx, memberID); err != nil {
		return err
	}

	// Revoke all sessions and refresh tokens for the removed member.
	// This ensures they lose access immediately.
	if s.authSvc != nil {
		// Logout all sessions for this user.
		if err := s.authSvc.LogoutAll(ctx, member.UserID); err != nil {
			s.logger.Warn("failed to logout removed member sessions",
				"org_id", orgID,
				"member_id", memberID,
				"user_id", member.UserID,
				"error", err,
			)
			// Don't fail the operation - membership removal is more important.
		}

		// Revoke all refresh tokens.
		if err := s.authSvc.RevokeAllRefreshTokens(ctx, member.UserID); err != nil {
			s.logger.Warn("failed to revoke refresh tokens for removed member",
				"org_id", orgID,
				"member_id", memberID,
				"user_id", member.UserID,
				"error", err,
			)
		}
	}

	writeAccessEvent(ctx, s.auditLogger, audit.AccessEvent{
		OrgID:        orgID,
		ActorID:      actorUserID,
		ActorEmail:   actorMember.UserEmail,
		Action:       audit.ActionMemberRemoved,
		ResourceType: "member",
		ResourceID:   memberID,
		Result:       audit.ResultSuccess,
		OldValue:     statusJSON(previousStatus),
		NewValue:     statusJSON(organization.MemberLifecycleRemoved),
		Metadata:     memberAuditMetadata(member),
	})

	s.notifyAccessChange(ctx, orgID, member, actorUserID, "removed", reason, string(member.Role), "")

	return nil
}

// UpdateMemberRole updates a member's role.
func (s *MemberService) UpdateMemberRole(ctx context.Context, orgID, memberID, actorUserID string, newRole organization.OrganizationRole) (*organization.OrganizationMember, error) {
	// Cannot change to super_admin via update.
	if newRole == organization.RoleSuperAdmin {
		return nil, organization.ErrCannotInviteSuperAdmin
	}

	// Get the member to update.
	member, err := s.memberRepo.FindByID(ctx, memberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return nil, organization.ErrMemberNotFound
		}
		return nil, err
	}

	// Verify member belongs to this org.
	if member.OrganizationID != orgID {
		return nil, organization.ErrMemberNotFound
	}

	// Get actor's membership to check permissions.
	actorMember, err := s.memberRepo.FindByUserAndOrg(ctx, actorUserID, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return nil, organization.ErrForbidden
		}
		return nil, err
	}

	// Cannot modify equal or lower role.
	if actorMember.Role.Level() <= member.Role.Level() {
		return nil, ErrCannotModifyHigherRole
	}

	// Actor must have higher level than new role.
	if actorMember.Role.Level() <= newRole.Level() {
		return nil, ErrCannotModifyHigherRole
	}

	// Update the role.
	previousRole := member.Role
	member.Role = newRole
	if err := s.memberRepo.Update(ctx, member); err != nil {
		return nil, err
	}

	writeAccessEvent(ctx, s.auditLogger, audit.AccessEvent{
		OrgID:        orgID,
		ActorID:      actorUserID,
		ActorEmail:   actorMember.UserEmail,
		Action:       audit.ActionMemberRoleChanged,
		ResourceType: "member",
		ResourceID:   memberID,
		Result:       audit.ResultSuccess,
		OldValue:     roleJSON(previousRole),
		NewValue:     roleJSON(newRole),
		Metadata:     memberAuditMetadata(member),
	})

	return member, nil
}

// TransferOwnership transfers super_admin ownership to another member.
func (s *MemberService) TransferOwnership(ctx context.Context, orgID, currentSuperAdminID, newSuperAdminMemberID string) error {
	// Get the current super_admin.
	currentAdmin, err := s.memberRepo.FindByUserAndOrg(ctx, currentSuperAdminID, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return organization.ErrForbidden
		}
		return err
	}

	// Must be super_admin to transfer.
	if currentAdmin.Role != organization.RoleSuperAdmin {
		return organization.ErrForbidden
	}

	// Get the new super_admin member.
	newAdmin, err := s.memberRepo.FindByID(ctx, newSuperAdminMemberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return organization.ErrMemberNotFound
		}
		return err
	}

	// Verify new admin belongs to this org.
	if newAdmin.OrganizationID != orgID {
		return organization.ErrMemberNotFound
	}

	// New admin must be active.
	if !newAdmin.IsActive() {
		return organization.ErrMemberNotFound
	}

	// Transfer ownership: new admin becomes super_admin, current becomes admin.
	newAdmin.Role = organization.RoleSuperAdmin
	if err := s.memberRepo.Update(ctx, newAdmin); err != nil {
		return err
	}

	currentAdmin.Role = organization.RoleAdmin
	if err := s.memberRepo.Update(ctx, currentAdmin); err != nil {
		return err
	}

	s.logger.Info("ownership transferred",
		"org_id", orgID,
		"from", currentSuperAdminID,
		"to", newSuperAdminMemberID,
	)

	return nil
}

// GetMember retrieves a member by ID.
func (s *MemberService) GetMember(ctx context.Context, memberID string) (*organization.OrganizationMember, error) {
	member, err := s.memberRepo.FindByID(ctx, memberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return nil, organization.ErrMemberNotFound
		}
		return nil, err
	}

	// Only return if active.
	if !member.IsActive() {
		return nil, organization.ErrMemberNotFound
	}

	return member, nil
}

// ListMembers lists all active members of an organization.
func (s *MemberService) ListMembers(ctx context.Context, orgID string) ([]*organization.OrganizationMember, error) {
	return s.ListMembersByStatus(ctx, orgID, organization.MemberLifecycleActive)
}

// ListMembersByStatus lists the members in one lifecycle state. An empty status
// lists every member except removed, which is what an administrative view needs:
// a suspended member is still part of the organisation and must be visible so
// they can be reinstated.
func (s *MemberService) ListMembersByStatus(ctx context.Context, orgID string, status organization.MemberLifecycle) ([]*organization.OrganizationMember, error) {
	members, err := s.memberRepo.FindAllByOrganization(ctx, orgID)
	if err != nil {
		return nil, err
	}

	result := make([]*organization.OrganizationMember, 0, len(members))
	for _, m := range members {
		if m.IsRemoved() {
			continue
		}
		if status != "" && m.Lifecycle != status {
			continue
		}
		result = append(result, m)
	}

	return result, nil
}

// ListMembersPaginated lists all active members of an organization with pagination.
func (s *MemberService) ListMembersPaginated(ctx context.Context, orgID string, page, limit int) (*MemberListResponse, error) {
	// Apply defaults and limits.
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = DefaultPageSize
	}
	if limit > MaxPageSize {
		limit = MaxPageSize
	}

	offset := (page - 1) * limit

	// Use repository paginated method - does LIMIT/OFFSET at DB level.
	members, total, err := s.memberRepo.FindActiveByOrganizationPaginated(ctx, orgID, limit, offset)
	if err != nil {
		return nil, err
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}

	return &MemberListResponse{
		Items: members,
		Pagination: Pagination{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
			HasMore:    page < totalPages,
		},
	}, nil
}

// OrganizationLifecycle reports whether an organisation is active, paused or
// archived, so the membership middleware can refuse a paused organisation.
//
// It reads the organisation rather than the membership: a member is still active in a
// paused organisation, which is exactly why membership alone cannot answer this.
func (s *MemberService) OrganizationLifecycle(ctx context.Context, orgID string) (string, error) {
	org, err := s.orgRepo.FindByID(ctx, orgID)
	if err != nil {
		return "", err
	}

	return string(org.Lifecycle), nil
}

// GetMembership retrieves a specific user's membership in an org.
func (s *MemberService) GetMembership(ctx context.Context, userID, orgID string) (*organization.OrganizationMember, error) {
	member, err := s.memberRepo.FindByUserAndOrg(ctx, userID, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return nil, ErrNotOrgMember
		}
		return nil, err
	}

	if !member.IsActive() {
		return nil, ErrNotOrgMember
	}

	return member, nil
}

// ListUserMemberships lists all memberships for a user across all orgs.
func (s *MemberService) ListUserMemberships(ctx context.Context, userID string) ([]*organization.OrganizationMember, error) {
	return s.memberRepo.ListByUser(ctx, userID)
}

// ListUserMembershipsPaginated lists memberships with pagination.
func (s *MemberService) ListUserMembershipsPaginated(ctx context.Context, userID string, page, limit int) (*MembershipListResponse, error) {
	// Apply defaults and limits.
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = DefaultPageSize
	}
	if limit > MaxPageSize {
		limit = MaxPageSize
	}

	offset := (page - 1) * limit

	// Use repository paginated method - does LIMIT/OFFSET at DB level.
	members, total, err := s.memberRepo.ListByUserPaginated(ctx, userID, limit, offset)
	if err != nil {
		return nil, err
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}

	return &MembershipListResponse{
		Items: members,
		Pagination: Pagination{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
			HasMore:    page < totalPages,
		},
	}, nil
}

// CheckCanManageMembers checks if a user can manage other members in an org.
func (s *MemberService) CheckCanManageMembers(ctx context.Context, userID, orgID string) error {
	member, err := s.GetMembership(ctx, userID, orgID)
	if err != nil {
		return err
	}

	if !member.Role.CanManageMembers() {
		return organization.ErrForbidden
	}

	return nil
}

// CheckCanManageOrganization checks if a user can manage organization settings.
func (s *MemberService) CheckCanManageOrganization(ctx context.Context, userID, orgID string) error {
	member, err := s.GetMembership(ctx, userID, orgID)
	if err != nil {
		return err
	}

	if !member.Role.CanManageOrganization() {
		return organization.ErrForbidden
	}

	return nil
}

// CheckMembership checks if a user is a member of the organization.
func (s *MemberService) CheckMembership(ctx context.Context, userID, orgID string) error {
	_, err := s.GetMembership(ctx, userID, orgID)
	return err
}

// SuspendMember suspends a member (only active members can be suspended).
func (s *MemberService) SuspendMember(ctx context.Context, orgID, memberID, actorUserID, reason string) error {
	// Get the member to suspend.
	member, err := s.memberRepo.FindByID(ctx, memberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return organization.ErrMemberNotFound
		}
		return err
	}

	// Verify member belongs to this org.
	if member.OrganizationID != orgID {
		return organization.ErrMemberNotFound
	}

	// Cannot suspend self.
	if member.UserID == actorUserID {
		return errors.New("cannot suspend yourself")
	}

	// Get actor's membership to check permissions.
	actorMember, err := s.memberRepo.FindByUserAndOrg(ctx, actorUserID, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return organization.ErrForbidden
		}
		return err
	}

	// Cannot suspend if actor has equal or lower role.
	if actorMember.Role.Level() <= member.Role.Level() {
		return ErrCannotModifyHigherRole
	}

	// Cannot suspend already suspended member.
	if member.IsSuspended() {
		return errors.New("member is already suspended")
	}

	previousStatus := member.Lifecycle

	// Use domain method to suspend.
	if err := member.Suspend(); err != nil {
		return err
	}

	if err := s.memberRepo.Update(ctx, member); err != nil {
		return err
	}

	writeAccessEvent(ctx, s.auditLogger, audit.AccessEvent{
		OrgID:        orgID,
		ActorID:      actorUserID,
		ActorEmail:   actorMember.UserEmail,
		Action:       audit.ActionMemberSuspended,
		ResourceType: "member",
		ResourceID:   memberID,
		Result:       audit.ResultSuccess,
		OldValue:     statusJSON(previousStatus),
		NewValue:     statusJSON(organization.MemberLifecycleSuspended),
		Metadata:     memberAuditMetadata(member),
	})

	// Tell the person, on every channel they enabled. A suspension whose reason the
	// member cannot see is indistinguishable from a bug, so the reason travels with it.
	s.notifyAccessChange(ctx, orgID, member, actorUserID, "suspended", reason, string(member.Role), string(member.Role))

	return nil
}

// ReinstateMember reinstates a suspended member back to active.
func (s *MemberService) ReinstateMember(ctx context.Context, orgID, memberID, actorUserID, reason string) error {
	// Get the member to reinstate.
	member, err := s.memberRepo.FindByID(ctx, memberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return organization.ErrMemberNotFound
		}
		return err
	}

	// Verify member belongs to this org.
	if member.OrganizationID != orgID {
		return organization.ErrMemberNotFound
	}

	// Cannot reinstate self.
	if member.UserID == actorUserID {
		return errors.New("cannot reinstate yourself")
	}

	// Get actor's membership to check permissions.
	actorMember, err := s.memberRepo.FindByUserAndOrg(ctx, actorUserID, orgID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			return organization.ErrForbidden
		}
		return err
	}

	// Cannot reinstate if actor has equal or lower role than the target.
	if actorMember.Role.Level() <= member.Role.Level() {
		return ErrCannotModifyHigherRole
	}

	// Cannot reinstate non-suspended member.
	if !member.IsSuspended() {
		return errors.New("member is not suspended")
	}

	previousStatus := member.Lifecycle

	// Use domain method to reinstate.
	if err := member.Reinstate(); err != nil {
		return err
	}

	if err := s.memberRepo.Update(ctx, member); err != nil {
		return err
	}

	writeAccessEvent(ctx, s.auditLogger, audit.AccessEvent{
		OrgID:        orgID,
		ActorID:      actorUserID,
		ActorEmail:   actorMember.UserEmail,
		Action:       audit.ActionMemberReinstated,
		ResourceType: "member",
		ResourceID:   memberID,
		Result:       audit.ResultSuccess,
		OldValue:     statusJSON(previousStatus),
		NewValue:     statusJSON(organization.MemberLifecycleActive),
		Metadata:     memberAuditMetadata(member),
	})

	s.notifyAccessChange(ctx, orgID, member, actorUserID, "reinstated", reason, string(member.Role), string(member.Role))

	return nil
}

// notifyAccessChange tells a member their access changed, and why. It is best-effort:
// a notification failure must never undo or fail the membership change itself, which
// has already been committed.
func (s *MemberService) notifyAccessChange(
	ctx context.Context,
	orgID string,
	member *organization.OrganizationMember,
	actorUserID, trigger, reason, previousRole, newRole string,
) {
	if s.notifier == nil {
		return
	}

	change := MemberAccessChange{
		UserID:         member.UserID,
		MemberEmail:    member.UserEmail,
		MemberName:     member.UserName,
		OrganizationID: orgID,
		Trigger:        trigger,
		Reason:         reason,
		PreviousRole:   previousRole,
		NewRole:        newRole,
		ActorUserID:    actorUserID,
	}

	if s.orgRepo != nil {
		if org, err := s.orgRepo.FindByID(ctx, orgID); err == nil {
			change.OrganizationName = org.Name
		}
	}

	if err := s.notifier.NotifyMemberAccessChanged(ctx, change); err != nil {
		s.logger.Warn("failed to notify member of an access change",
			"org_id", orgID,
			"member_id", member.ID,
			"trigger", trigger,
			"error", err,
		)
	}
}

// SetAuditLogger wires the access-audit logger (optional).
func (s *MemberService) SetAuditLogger(a *audit.Logger) { s.auditLogger = a }
