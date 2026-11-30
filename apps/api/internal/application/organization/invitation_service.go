package organization

import (
	"context"
	"errors"
	"fmt"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/transaction"
	emailSvc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/email"
	"github.com/google/uuid"
)

// InvitationDefaultTTL is the default time-to-live for invitations (7 days).
const InvitationDefaultTTL = 7 * 24 * time.Hour

// InvitationMaxTTL is the maximum time-to-live for invitations (30 days).
const InvitationMaxTTL = 30 * 24 * time.Hour

// MaxPendingInvitationsPerOrg is the maximum pending invitations per organization.
const MaxPendingInvitationsPerOrg = 20

var (
	ErrMaxInvitationsReached      = errors.New("maximum pending invitations reached")
	ErrCannotInviteSelf           = errors.New("cannot invite yourself")
	ErrInvitationNotFound         = errors.New("invitation not found")
	ErrAlreadyOrgMember           = errors.New("operator is already a member of this organization")
	ErrOrgAtCapacity              = errors.New("organization has reached its member limit")
	ErrInvitationDomainNotAllowed = errors.New("that email domain is not allowed by this organisation")
	ErrInvalidInvitationEmail     = errors.New("that is not a valid email address")
)

// isUniqueConstraintError checks if the error is a unique constraint violation.
func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	// SQLite unique constraint error message contains "UNIQUE constraint failed".
	errStr := err.Error()
	return strings.Contains(errStr, "UNIQUE constraint failed") || strings.Contains(errStr, "unique constraint")
}

// EmailService defines the interface for sending emails.
type EmailService interface {
	SendInvitationEmail(ctx context.Context, to string, data emailSvc.InvitationData) error
	SendInvitationAcceptedEmail(ctx context.Context, to string, data emailSvc.InvitationData) error
	SendInvitationRejectedEmail(ctx context.Context, to string, data emailSvc.InvitationData) error
}

// InvitationMetrics instruments the invitation funnel.
type InvitationMetrics interface {
	InvitationSent()
	InvitationAccepted()
	InvitationRejected()
	InvitationExpired(n int64)
}

type noopInvitationMetrics struct{}

func (noopInvitationMetrics) InvitationSent()           {}
func (noopInvitationMetrics) InvitationAccepted()       {}
func (noopInvitationMetrics) InvitationRejected()       {}
func (noopInvitationMetrics) InvitationExpired(_ int64) {}

// InvitationPolicySource supplies the organisation policies the invitation flow
// honours. Declared as an interface so the service depends on the two values it
// needs rather than the whole policy store, and so a nil source falls back to the
// built-in defaults (7 days, any domain) rather than failing.
type InvitationPolicySource interface {
	// InvitationExpiryDays returns the organisation's invitation lifetime in days.
	InvitationExpiryDays(ctx context.Context, orgID string) (int, error)
	// AllowedInvitationDomains returns the domains an invitation may target. An
	// empty list means no restriction.
	AllowedInvitationDomains(ctx context.Context, orgID string) ([]string, error)
}

// InvitationService handles invitation operations.
type InvitationService struct {
	invitationRepo organization.InvitationRepository
	orgRepo        organization.OrganizationRepository
	memberRepo     organization.MemberRepository
	sessionRepo    session.Repository
	txManager      transaction.TxManager
	emailService   EmailService
	metrics        InvitationMetrics
	logger         *slog.Logger
	policy         InvitationPolicySource
	baseURL        string
	emailWg        sync.WaitGroup
	auditLogger    *audit.Logger
}

// SetPolicySource wires the organisation policy reader. Optional: when unset the
// service uses InvitationDefaultTTL and allows any domain.
func (s *InvitationService) SetPolicySource(source InvitationPolicySource) {
	s.policy = source
}

// NewInvitationService creates a new InvitationService.
func NewInvitationService(
	invitationRepo organization.InvitationRepository,
	orgRepo organization.OrganizationRepository,
	memberRepo organization.MemberRepository,
	sessionRepo session.Repository,
	txManager transaction.TxManager,
	emailService EmailService,
	metrics InvitationMetrics,
	logger *slog.Logger,
	baseURL string,
) *InvitationService {
	if logger == nil {
		logger = slog.Default()
	}
	if baseURL == "" {
		baseURL = ""
	}
	if metrics == nil {
		metrics = noopInvitationMetrics{}
	}
	return &InvitationService{
		invitationRepo: invitationRepo,
		orgRepo:        orgRepo,
		memberRepo:     memberRepo,
		sessionRepo:    sessionRepo,
		txManager:      txManager,
		emailService:   emailService,
		metrics:        metrics,
		logger:         logger,
		baseURL:        baseURL,
	}
}

// SetAuditLogger wires access-change auditing. Nil disables it.
func (s *InvitationService) SetAuditLogger(logger *audit.Logger) {
	s.auditLogger = logger
}

// Shutdown waits for all pending email goroutines to complete.
func (s *InvitationService) Shutdown(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		s.emailWg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// getBaseURL returns the base URL for the application.
func (s *InvitationService) getBaseURL() string {
	return s.baseURL
}

// CreateInvitation creates a new invitation and sends an email.
func (s *InvitationService) CreateInvitation(ctx context.Context, orgID, inviterID, email string, role organization.OrganizationRole, notes string) (*organization.Invitation, error) {
	// Validate inputs and check permissions.
	member, org, inv, err := s.validateAndPrepareInvitation(ctx, orgID, inviterID, email, role)
	if err != nil {
		return nil, err
	}

	if notes != "" {
		inv.InviterNotes = notes
	}

	if err := s.invitationRepo.Create(ctx, inv); err != nil {
		return nil, err
	}

	s.sendInvitationEmailAsync(inv, email, member.UserName, org.Name)
	s.logInvitationCreated(orgID, email, role, inviterID)
	s.metrics.InvitationSent()
	s.writeInvitationEvent(ctx, orgID, inviterID, member.UserEmail, audit.ActionInvitationCreated, inv, "", invitationStatusJSON(inv.Status))

	return inv, nil
}

// validateAndPrepareInvitation performs validation and prepares invitation data.
func (s *InvitationService) validateAndPrepareInvitation(ctx context.Context, orgID, inviterID, email string, role organization.OrganizationRole) (*organization.OrganizationMember, *organization.Organization, *organization.Invitation, error) {
	if email == "" {
		return nil, nil, nil, errors.New("email is required")
	}

	// Note: super_admin cannot be invited via invitation.
	if role != organization.RoleAdmin && role != organization.RoleOperator && role != organization.RoleViewer {
		return nil, nil, nil, errors.New("invalid invitation role")
	}

	member, memberErr := s.memberRepo.FindByUserAndOrg(ctx, inviterID, orgID)
	if memberErr != nil {
		if errors.Is(memberErr, organization.ErrMemberNotFound) {
			return nil, nil, nil, organization.ErrForbidden
		}
		return nil, nil, nil, memberErr
	}

	if !member.Role.CanManageMembers() {
		return nil, nil, nil, organization.ErrForbidden
	}

	if member.UserEmail == email {
		return nil, nil, nil, ErrCannotInviteSelf
	}

	org, orgErr := s.orgRepo.FindByID(ctx, orgID)
	if orgErr != nil {
		if errors.Is(orgErr, organization.ErrNotFound) {
			return nil, nil, nil, organization.ErrNotFound
		}
		return nil, nil, nil, orgErr
	}

	if limitErr := s.checkInvitationLimits(ctx, orgID, email); limitErr != nil {
		return nil, nil, nil, limitErr
	}

	// M3: an organisation may restrict invitations to its own domains. Checked
	// before the invitation is built so a refused address never becomes a row.
	if err := s.checkAllowedDomain(ctx, orgID, email); err != nil {
		return nil, nil, nil, err
	}

	inv, invErr := organization.NewInvitation(uuid.New().String(), orgID, email, role, inviterID)
	if invErr != nil {
		return nil, nil, nil, invErr
	}

	// M2: the organisation's expiry applies to this invitation. It is stamped on the
	// row now, so shortening the policy later cannot retroactively invalidate a link
	// that was already sent.
	days, expiryErr := s.invitationExpiryDays(ctx, orgID)
	if expiryErr != nil {
		return nil, nil, nil, expiryErr
	}
	inv.ExpiresAt = time.Now().Add(time.Duration(days) * 24 * time.Hour)

	return member, org, inv, nil
}

// invitationExpiryDays returns the organisation's invitation lifetime.
//
// A policy read failure is returned rather than silently replaced by the default:
// falling back would quietly weaken a tenant's configured security window, and an
// invitation that outlives its organisation's policy is exactly the outcome the
// setting exists to prevent. An unset or zero value uses the built-in default.
func (s *InvitationService) invitationExpiryDays(ctx context.Context, orgID string) (int, error) {
	if s.policy == nil {
		return int(InvitationDefaultTTL / (24 * time.Hour)), nil
	}

	days, err := s.policy.InvitationExpiryDays(ctx, orgID)
	if err != nil {
		return 0, err
	}

	if days <= 0 {
		return int(InvitationDefaultTTL / (24 * time.Hour)), nil
	}

	return days, nil
}

// checkAllowedDomain refuses an invitation to an address outside the
// organisation's allowed domains. An empty list means no restriction.
//
// The match is on the whole domain, case-insensitively, so "acme.io" admits
// "a@acme.io" but not "a@evil-acme.io" or "a@acme.io.attacker.net".
func (s *InvitationService) checkAllowedDomain(ctx context.Context, orgID, email string) error {
	if s.policy == nil {
		return nil
	}

	allowed, err := s.policy.AllowedInvitationDomains(ctx, orgID)
	if err != nil {
		return err
	}
	if len(allowed) == 0 {
		return nil
	}

	at := strings.LastIndex(email, "@")
	if at < 0 || at == len(email)-1 {
		return ErrInvalidInvitationEmail
	}

	domain := strings.ToLower(email[at+1:])
	for _, candidate := range allowed {
		if strings.ToLower(candidate) == domain {
			return nil
		}
	}

	return ErrInvitationDomainNotAllowed
}

// checkInvitationLimits checks pending invitation limits.
func (s *InvitationService) checkInvitationLimits(ctx context.Context, orgID, email string) error {
	pending, err := s.invitationRepo.FindPendingByOrganization(ctx, orgID)
	if err != nil {
		return err
	}
	if len(pending) >= MaxPendingInvitationsPerOrg {
		return ErrMaxInvitationsReached
	}

	existing, err := s.invitationRepo.FindPendingByOrganizationAndEmail(ctx, orgID, email)
	if err != nil && !errors.Is(err, organization.ErrInvitationNotFound) {
		return err
	}
	if len(existing) > 0 {
		return organization.ErrInvitationExists
	}
	return nil
}

// sendInvitationEmailAsync sends the invitation email asynchronously.
func (s *InvitationService) sendInvitationEmailAsync(invitation *organization.Invitation, inviteeEmail, memberName, orgName string) {
	if s.emailService == nil {
		return
	}
	s.emailWg.Add(1)
	go func() {
		defer s.emailWg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		inviteData := emailSvc.InvitationData{
			InviteeName:      inviteeEmail,
			InviterName:      memberName,
			OrganizationName: orgName,
			Role:             string(invitation.Role),
			InviterNotes:     invitation.InviterNotes,
			AcceptURL:        fmt.Sprintf("%s/invite/%s/accept", s.getBaseURL(), invitation.Token),
			ExpiryDays:       7,
			BaseURL:          s.getBaseURL(),
		}
		if err := s.emailService.SendInvitationEmail(ctx, inviteeEmail, inviteData); err != nil {
			s.logger.Error("failed to send invitation email",
				"invitation_id", invitation.ID, "email", inviteeEmail, "error", err)
		}
	}()
}

// logInvitationCreated logs the invitation creation.
func (s *InvitationService) logInvitationCreated(orgID, email string, role organization.OrganizationRole, inviterID string) {
	s.logger.Info("invitation created",
		"org_id", orgID, "invitee_email", email, "role", role, "invited_by", inviterID)
}

// GetInvitationByToken retrieves an invitation by its token (public endpoint).
func (s *InvitationService) GetInvitationByToken(ctx context.Context, token string) (*organization.Invitation, error) {
	inv, err := s.invitationRepo.FindByToken(ctx, token)
	if err != nil {
		if errors.Is(err, organization.ErrInvitationNotFound) {
			return nil, ErrInvitationNotFound
		}
		return nil, err
	}

	// Check if expired using lifecycle method.
	if inv.IsExpired() {
		return nil, organization.ErrInvitationExpired
	}

	return inv, nil
}

// GetInvitationByID retrieves an invitation by its ID.
func (s *InvitationService) GetInvitationByID(ctx context.Context, invitationID string) (*organization.Invitation, error) {
	inv, err := s.invitationRepo.FindByID(ctx, invitationID)
	if err != nil {
		if errors.Is(err, organization.ErrInvitationNotFound) {
			return nil, ErrInvitationNotFound
		}
		return nil, err
	}
	return inv, nil
}

// CancelInvitation cancels/deletes an invitation.
func (s *InvitationService) CancelInvitation(ctx context.Context, orgID, invitationID, actorID, actorEmail string) error {
	inv, err := s.invitationRepo.FindByID(ctx, invitationID)
	if err != nil {
		return err
	}
	if inv.OrganizationID != orgID {
		return ErrInvitationNotFound
	}

	if err := s.invitationRepo.Delete(ctx, invitationID); err != nil {
		return err
	}

	s.writeInvitationEvent(ctx, orgID, actorID, actorEmail, audit.ActionInvitationRevoked, inv,
		invitationStatusJSON(organization.InvitationStatusPending), invitationStatusJSON("revoked"))
	return nil
}

// AcceptInvitation accepts an invitation (for authenticated users).
//
//nolint:gocyclo // tx callback with validation, capacity check, member creation, session update
func (s *InvitationService) AcceptInvitation(ctx context.Context, token, userID, userEmail, notes string) (*organization.OrganizationMember, error) {
	var resultMember *organization.OrganizationMember
	var acceptedInvitation *organization.Invitation
	err := s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		inv, err := s.invitationRepo.FindByToken(txCtx, token)
		if err != nil {
			if errors.Is(err, organization.ErrInvitationNotFound) {
				return ErrInvitationNotFound
			}
			return err
		}

		// Check if invitation can be accepted using lifecycle method.
		if !inv.CanBeAccepted() {
			if inv.HasResponded() {
				return organization.ErrAlreadyResponded
			}
			return organization.ErrInvitationExpired
		}

		// Verify email matches.
		if inv.Email != userEmail {
			return organization.ErrEmailMismatch
		}

		// Check if user is already a member of this org.
		existingMember, err := s.memberRepo.FindByUserAndOrg(txCtx, userID, inv.OrganizationID)
		if err == nil && existingMember != nil {
			switch {
			case existingMember.IsActive(), existingMember.IsSuspended():
				return ErrAlreadyOrgMember
			case existingMember.IsRemoved():
				// They left (or were removed) earlier and the row was archived. Accepting
				// the invitation reactivates that same membership, so their history and
				// anything keyed to it survive; inserting a second row would collide on
				// UNIQUE(organization_id, user_id) anyway.
				if rejoinErr := existingMember.Rejoin(); rejoinErr != nil {
					return rejoinErr
				}
				existingMember.UpdateRole(inv.Role)
				if inv.InvitedBy != "" {
					existingMember.InvitedBy = &inv.InvitedBy
				}
				if updateErr := s.memberRepo.Update(txCtx, existingMember); updateErr != nil {
					return updateErr
				}
				resultMember = existingMember
			}
		}

		// Check org capacity.
		org, err := s.orgRepo.FindByID(txCtx, inv.OrganizationID)
		if err != nil {
			return err
		}
		if !org.CanAddMember() {
			return ErrOrgAtCapacity
		}

		// Check the invitee's own membership cap. This is deliberately separate
		// from the creation cap: a user who has created their two organisations can
		// still be invited to others, up to MaxActiveMembershipsPerUser in total.
		memberships, err := s.orgRepo.ListByUser(txCtx, userID)
		if err != nil {
			return err
		}
		activeMemberships := 0
		for _, joined := range memberships {
			if !joined.IsDeleted() {
				activeMemberships++
			}
		}
		if activeMemberships >= MaxActiveMembershipsPerUser {
			return ErrMaxActiveMembershipsReached
		}

		// Use lifecycle Accept() method to properly transition invitation state.
		if err := inv.Accept(userID, notes); err != nil {
			return err
		}

		if err := s.invitationRepo.Update(txCtx, inv); err != nil {
			return err
		}

		// Create membership using domain constructor, unless the invitation
		// reactivated an archived one above.
		if resultMember == nil {
			member := organization.NewMember(
				uuid.New().String(),
				inv.OrganizationID,
				userID,
				inv.Role, // Role is already OrganizationRole.
			)
			if inv.InvitedBy != "" {
				member.InvitedBy = &inv.InvitedBy
			}

			if err := s.memberRepo.Create(txCtx, member); err != nil {
				if isUniqueConstraintError(err) {
					return ErrAlreadyOrgMember
				}
				return err
			}

			// Store member reference for return value.
			resultMember = member
			acceptedInvitation = inv
		}

		// Accepting an invite activates the org on all of the user's sessions.
		if s.sessionRepo != nil {
			if err := s.sessionRepo.UpdateUserSessionsOrgID(txCtx, userID, inv.OrganizationID); err != nil {
				s.logger.Warn("failed to set session org on invite acceptance", "user_id", userID, "error", err)
			}
		}

		s.logger.Info("invitation accepted",
			"invitation_id", inv.ID,
			"user_id", userID,
			"org_id", inv.OrganizationID,
		)

		// Store member reference for return value.
		_ = resultMember

		s.sendAcceptedNotification(inv, userEmail, notes)
		_ = inv
		if false {
			opEmail := userEmail
			invNotes := notes
			invOrgID := inv.OrganizationID
			invRole := inv.Role
			invInviterEmail := inv.InviterEmail
			s.emailWg.Add(1)
			go func() {
				defer s.emailWg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				org, _ := s.orgRepo.FindByID(ctx, invOrgID)
				orgName := ""
				if org != nil {
					orgName = org.Name
				}
				inviteData := emailSvc.InvitationData{
					InviteeName:      opEmail,
					OrganizationName: orgName,
					Role:             string(invRole),
					InviteeNotes:     invNotes,
					AcceptedAt:       time.Now().Format("2006-01-02 15:04:05"),
					BaseURL:          s.getBaseURL(),
				}
				if invInviterEmail != "" {
					if err := s.emailService.SendInvitationAcceptedEmail(ctx, invInviterEmail, inviteData); err != nil {
						s.logger.Error("failed to send acceptance notification", "error", err)
					}
				}
			}()
		}

		return nil
	})

	if err == nil {
		s.metrics.InvitationAccepted()
		if acceptedInvitation != nil {
			s.writeInvitationEvent(ctx, acceptedInvitation.OrganizationID, userID, userEmail,
				audit.ActionInvitationAccepted, acceptedInvitation,
				invitationStatusJSON(organization.InvitationStatusPending),
				invitationStatusJSON(acceptedInvitation.Status))
		}
	}
	return resultMember, err
}

// sendAcceptedNotification sends the invitation-accepted email to the inviter (async).
func (s *InvitationService) sendAcceptedNotification(inv *organization.Invitation, userEmail, notes string) {
	if s.emailService == nil {
		return
	}
	s.emailWg.Add(1)
	go func() {
		defer s.emailWg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		org, _ := s.orgRepo.FindByID(ctx, inv.OrganizationID)
		orgName := ""
		if org != nil {
			orgName = org.Name
		}
		inviteData := emailSvc.InvitationData{
			InviteeName:      userEmail,
			OrganizationName: orgName,
			Role:             string(inv.Role),
			InviteeNotes:     notes,
			AcceptedAt:       time.Now().Format("2006-01-02 15:04:05"),
			BaseURL:          s.getBaseURL(),
		}
		if inv.InviterEmail != "" {
			if err := s.emailService.SendInvitationAcceptedEmail(ctx, inv.InviterEmail, inviteData); err != nil {
				s.logger.Error("failed to send acceptance notification", "error", err)
			}
		}
	}()
}

// RejectInvitation rejects an invitation.
func (s *InvitationService) RejectInvitation(ctx context.Context, token, userID, userEmail, notes string) error {
	var rejectedInvitation *organization.Invitation
	err := s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		inv, err := s.invitationRepo.FindByToken(txCtx, token)
		if err != nil {
			if errors.Is(err, organization.ErrInvitationNotFound) {
				return ErrInvitationNotFound
			}
			return err
		}

		// Check if invitation can be rejected (must be pending).
		if !inv.IsPending() {
			return organization.ErrAlreadyResponded
		}

		// Verify email matches.
		if inv.Email != userEmail {
			return organization.ErrEmailMismatch
		}

		// Use lifecycle Reject() method to properly transition invitation state.
		if err := inv.Reject(userID, notes); err != nil {
			return err
		}

		if err := s.invitationRepo.Update(txCtx, inv); err != nil {
			return err
		}

		s.logger.Info("invitation rejected",
			"invitation_id", inv.ID,
			"user_id", userID,
		)
		s.metrics.InvitationRejected()

		// Send notification email to inviter (async).
		if s.emailService != nil {
			inv := inv // capture loop var.
			opEmail := userEmail
			invNotes := notes
			invOrgID := inv.OrganizationID
			invRole := inv.Role
			invInviterEmail := inv.InviterEmail
			s.emailWg.Add(1)
			go func() {
				defer s.emailWg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				org, _ := s.orgRepo.FindByID(ctx, invOrgID)
				orgName := ""
				if org != nil {
					orgName = org.Name
				}
				inviteData := emailSvc.InvitationData{
					InviteeName:      opEmail,
					OrganizationName: orgName,
					Role:             string(invRole),
					InviteeNotes:     invNotes,
					BaseURL:          s.getBaseURL(),
				}
				if invInviterEmail != "" {
					if err := s.emailService.SendInvitationRejectedEmail(ctx, invInviterEmail, inviteData); err != nil {
						s.logger.Error("failed to send rejection notification", "error", err)
					}
				}
			}()
		}

		rejectedInvitation = inv
		return nil
	})

	if err == nil && rejectedInvitation != nil {
		s.writeInvitationEvent(ctx, rejectedInvitation.OrganizationID, userID, userEmail,
			audit.ActionInvitationRejected, rejectedInvitation,
			invitationStatusJSON(organization.InvitationStatusPending),
			invitationStatusJSON(rejectedInvitation.Status))
	}
	return err
}

// ListInvitationsByOrganization lists all invitations for an organization.
func (s *InvitationService) ListInvitationsByOrganization(ctx context.Context, orgID string, status *organization.InvitationStatus) ([]*organization.Invitation, error) {
	var filter *organization.InvitationFilter
	if status != nil {
		filter = &organization.InvitationFilter{Status: status}
	}

	// If no filter, get all invitations.
	if filter == nil {
		return s.invitationRepo.FindByOrganization(ctx, orgID)
	}

	// Use paginated method with filter.
	invitations, _, err := s.invitationRepo.FindByOrganizationPaginated(ctx, orgID, 1000, 0, filter)
	if err != nil {
		return nil, err
	}
	return invitations, nil
}

// ListInvitationsByOrganizationPaginated lists invitations with pagination.
func (s *InvitationService) ListInvitationsByOrganizationPaginated(ctx context.Context, orgID string, page, limit int, status *organization.InvitationStatus) (*InvitationListResponse, error) {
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

	var filter *organization.InvitationFilter
	if status != nil {
		filter = &organization.InvitationFilter{Status: status}
	}

	// Use repository paginated method - does LIMIT/OFFSET at DB level.
	invitations, total, err := s.invitationRepo.FindByOrganizationPaginated(ctx, orgID, limit, offset, filter)
	if err != nil {
		return nil, err
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}

	return &InvitationListResponse{
		Items: invitations,
		Pagination: Pagination{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
			HasMore:    page < totalPages,
		},
	}, nil
}

// ListInvitationsByInviter lists all invitations sent by a user.
func (s *InvitationService) ListInvitationsByInviter(ctx context.Context, inviterID string) ([]*organization.Invitation, error) {
	return s.invitationRepo.ListByInviter(ctx, inviterID)
}

// ListPendingInvitationsForEmail lists all pending invitations for an email.
func (s *InvitationService) ListPendingInvitationsForEmail(ctx context.Context, email string) ([]*organization.Invitation, error) {
	return s.invitationRepo.FindPendingByEmail(ctx, email)
}

// ExpireInvitation manually expires an invitation.
func (s *InvitationService) ExpireInvitation(ctx context.Context, invitationID, actorID string) error {
	// Get invitation to verify actor has permission.
	inv, err := s.invitationRepo.FindByID(ctx, invitationID)
	if err != nil {
		if errors.Is(err, organization.ErrInvitationNotFound) {
			return ErrInvitationNotFound
		}
		return err
	}

	// Verify actor is inviter or org admin.
	member, err := s.memberRepo.FindByUserAndOrg(ctx, actorID, inv.OrganizationID)
	if err != nil {
		return organization.ErrForbidden
	}

	if !member.Role.CanManageMembers() && member.UserID != inv.InvitedBy {
		return organization.ErrForbidden
	}

	// Use lifecycle Expire() method to properly transition invitation state.
	if err := inv.Expire(); err != nil {
		return err
	}

	if err := s.invitationRepo.Update(ctx, inv); err != nil {
		return err
	}

	s.logger.Info("invitation expired",
		"invitation_id", invitationID,
		"actor_id", actorID,
	)

	return nil
}

// ExpireStaleInvitations expires all stale pending invitations by delegating
// to the repository's ExpirePending, which marks them as 'expired' in bulk.
func (s *InvitationService) ExpireStaleInvitations(ctx context.Context) (int64, error) {
	expired, err := s.invitationRepo.ExpirePending(ctx)
	if err != nil {
		s.logger.Error("failed to expire stale invitations", "error", err)
		return 0, err
	}
	if expired > 0 {
		s.metrics.InvitationExpired(expired)
		s.logger.Info("expired stale invitations", "expired_count", expired)
	}
	return expired, nil
}


func (s *InvitationService) writeInvitationEvent(
	ctx context.Context,
	orgID, actorID, actorEmail string,
	action audit.Action,
	invitation *organization.Invitation,
	oldValue, newValue string,
) {
	writeAccessEvent(ctx, s.auditLogger, audit.AccessEvent{
		OrgID:        orgID,
		ActorID:      actorID,
		ActorEmail:   actorEmail,
		Action:       action,
		ResourceType: "invitation",
		ResourceID:   invitation.ID,
		Result:       audit.ResultSuccess,
		OldValue:     oldValue,
		NewValue:     newValue,
		Metadata: map[string]string{
			"email": string(invitation.Email),
			"role":  string(invitation.Role),
		},
	})
}
