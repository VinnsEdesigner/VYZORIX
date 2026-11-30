package organization

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/google/uuid"
)

var (
	ErrElevationInvalidAction        = errors.New("unknown or non-org permission action")
	ErrElevationInvalidScope         = errors.New("scope does not match the action's resource")
	ErrElevationInvalidTTL           = errors.New("ttl_minutes must be between 1 and 1440")
	ErrElevationNotPermitted         = errors.New("cannot grant authority you do not hold")
	ErrElevationDelegationNotPermitted = errors.New("only a super admin can allow a grant to be delegated")
	ErrElevationTargetRole           = errors.New("target role is too high for you to grant to")
	ErrElevationSelf                 = errors.New("cannot grant an elevation to yourself")
)

const (
	minElevationTTLMinutes = 1
	maxElevationTTLMinutes = 1440
)

// MembershipReader resolves a user's active membership in an organisation.
type MembershipReader interface {
	GetMembership(ctx context.Context, userID, orgID string) (*organization.OrganizationMember, error)
}

// ElevationAuditor records an elevation change. It is an interface so the application
// layer does not import the audit package; the concrete logger is injected by the API.
type ElevationAuditor interface {
	AdminAction(ctx context.Context, userID, action, resourceType, resourceID, ipAddress string, metadata map[string]string)
}

// GrantElevationInput is one grant request.
type GrantElevationInput struct {
	OrgID        string
	ActorID      string
	TargetUserID string
	Action       string
	Scope        string
	Reason       string
	IPAddress    string
	TTLMinutes   int
	// Delegable asks to let the grantee pass this same permission on. Only a super
	// admin may set it, and a delegated grant is never itself delegable.
	Delegable bool
}

// GrantablePermission is one permission a member is allowed to grant.
type GrantablePermission struct {
	Action string
	Scope  string
	// Source is where the authority comes from: "role", "grant", or "delegation".
	Source string
	// ExpiresAt is set for a delegation (epoch-millis); zero for durable authority.
	ExpiresAt int64
}

// ElevationService grants, lists and revokes time-boxed org permissions.
//
// The rules are the whole point of the feature:
//   - only an active member with a strictly higher role may grant to a target (a
//     delegated loan may pass to a peer, because that is what delegating to a viewer
//     means);
//   - the actor must hold the action on the requested scope. A durable grant comes from
//     the role or a managed grant; a time-boxed elevation only counts when it was marked
//     delegable, and then the new grant cannot outlive it or be delegated again;
//   - the scope must match the action's own resource, so a device action cannot be
//     granted org-wide (or the reverse);
//   - the grant has a bounded deadline, so it lapses without anyone remembering to undo it.
type ElevationService struct {
	members MembershipReader
	grants  permission.GrantRepository
	elevs   permission.ElevationRepository
	auditor ElevationAuditor
	logger  *slog.Logger
}

// NewElevationService builds the service.
func NewElevationService(
	members MembershipReader,
	grants permission.GrantRepository,
	elevs permission.ElevationRepository,
	auditor ElevationAuditor,
	logger *slog.Logger,
) *ElevationService {
	if logger == nil {
		logger = slog.Default()
	}

	return &ElevationService{members: members, grants: grants, elevs: elevs, auditor: auditor, logger: logger}
}

// Grant creates a time-boxed permission for one member.
func (s *ElevationService) Grant(ctx context.Context, in GrantElevationInput) (*permission.Elevation, error) {
	act := permission.Action(strings.TrimSpace(in.Action))
	scope := strings.TrimSpace(in.Scope)
	now := time.Now()
	nowMS := now.UnixMilli()

	if in.TTLMinutes < minElevationTTLMinutes || in.TTLMinutes > maxElevationTTLMinutes {
		return nil, ErrElevationInvalidTTL
	}
	if !isOrgAction(act) {
		return nil, ErrElevationInvalidAction
	}
	if err := validateElevationScope(act, scope); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.TargetUserID) == "" {
		return nil, ErrNotOrgMember
	}
	if in.ActorID == in.TargetUserID {
		return nil, ErrElevationSelf
	}

	actor, err := s.members.GetMembership(ctx, in.ActorID, in.OrgID)
	if err != nil {
		return nil, err
	}

	actorGrants, err := s.grants.ListEffective(ctx, in.ActorID, in.OrgID)
	if err != nil {
		return nil, err
	}

	actorEval := permission.NewEvaluator(string(actor.Role), durableOnly(actorGrants))
	canManage := actorEval.Grants(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg))
	holdsDurably := actorEval.Grants(act, scope)
	delegableGrant := findDelegable(actorGrants, act, scope, nowMS)

	expiry := now.Add(time.Duration(in.TTLMinutes) * time.Minute).UnixMilli()
	delegable := false
	delegated := false

	switch {
	case canManage && holdsDurably:
		if in.Delegable {
			if actor.Role != organization.RoleSuperAdmin {
				return nil, ErrElevationDelegationNotPermitted
			}
			delegable = true
		}
	case delegableGrant != nil:
		if in.Delegable {
			return nil, ErrElevationDelegationNotPermitted
		}
		delegated = true
		if delegableGrant.ExpiresAt < expiry {
			expiry = delegableGrant.ExpiresAt
		}
	default:
		return nil, ErrElevationNotPermitted
	}

	target, err := s.members.GetMembership(ctx, in.TargetUserID, in.OrgID)
	if err != nil {
		return nil, err
	}
	if delegated {
		if actor.Role.Level() < target.Role.Level() {
			return nil, ErrElevationTargetRole
		}
	} else if actor.Role.Level() <= target.Role.Level() {
		return nil, ErrElevationTargetRole
	}

	e := &permission.Elevation{
		ID:        uuid.NewString(),
		OrgID:     in.OrgID,
		UserID:    in.TargetUserID,
		Action:    act,
		Scope:     scope,
		GrantedBy: in.ActorID,
		GrantedAt: nowMS,
		ExpiresAt: expiry,
		Reason:    strings.TrimSpace(in.Reason),
		Delegable: delegable,
	}
	if err := s.elevs.CreateElevation(ctx, e); err != nil {
		return nil, err
	}

	s.logger.Info("permission elevation granted",
		"org_id", in.OrgID,
		"actor_id", in.ActorID,
		"target_user_id", in.TargetUserID,
		"action", string(act),
		"scope", scope,
		"ttl_minutes", in.TTLMinutes,
		"delegable", delegable,
		"delegated", delegated,
	)
	s.record(ctx, in.ActorID, "permission_elevated", target, e, in.IPAddress)

	return e, nil
}

// Grantable returns every permission the member is allowed to grant.
//
// It is the server's answer to "what can this member hand out": their durable role and
// managed grants (only if they can manage members), plus any delegable elevation. A
// plain elevation is deliberately absent: being granted a permission does not mean you
// can grant it on.
func (s *ElevationService) Grantable(ctx context.Context, orgID, userID string) ([]GrantablePermission, error) {
	member, err := s.members.GetMembership(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}

	grants, err := s.grants.ListEffective(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	durable := durableOnly(grants)
	canManage := permission.NewEvaluator(string(member.Role), durable).
		Grants(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg))

	nowMS := time.Now().UnixMilli()
	seen := map[string]bool{}
	out := make([]GrantablePermission, 0)

	add := func(action, scope, source string, expiresAt int64) {
		key := action + "|" + scope
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, GrantablePermission{Action: action, Scope: scope, Source: source, ExpiresAt: expiresAt})
	}

	if canManage {
		for _, p := range permission.ExpandActionSets(permission.DefaultScopesForRole(string(member.Role))) {
			if isOrgAction(p.Action) {
				add(string(p.Action), p.Scope, "role", 0)
			}
		}
		for _, g := range durable {
			for _, a := range g.Actions {
				if isOrgAction(a) {
					add(string(a), g.Scope, "grant", 0)
				}
			}
		}
	}

	for _, g := range grants {
		if !g.Delegable || g.ExpiresAt <= 0 || g.ExpiresAt <= nowMS {
			continue
		}
		for _, a := range g.Actions {
			if isOrgAction(a) {
				add(string(a), g.Scope, "delegation", g.ExpiresAt)
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Action == out[j].Action {
			return out[i].Scope < out[j].Scope
		}
		return out[i].Action < out[j].Action
	})

	return out, nil
}

// List returns the org's elevations, optionally for one user.
func (s *ElevationService) List(ctx context.Context, orgID, userID string) ([]*permission.Elevation, error) {
	return s.elevs.ListElevations(ctx, orgID, strings.TrimSpace(userID))
}

// Revoke ends an elevation early. The same role rule as granting applies.
func (s *ElevationService) Revoke(ctx context.Context, orgID, actorID, elevationID, ipAddress string) error {
	e, err := s.elevs.GetElevation(ctx, elevationID)
	if err != nil {
		return err
	}
	if e.OrgID != orgID {
		return permission.ErrElevationNotFound
	}

	actor, err := s.members.GetMembership(ctx, actorID, orgID)
	if err != nil {
		return err
	}
	actorGrants, err := s.grants.ListEffective(ctx, actorID, orgID)
	if err != nil {
		return err
	}
	if !permission.NewEvaluator(string(actor.Role), durableOnly(actorGrants)).Grants(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)) {
		return ErrElevationNotPermitted
	}
	target, err := s.members.GetMembership(ctx, e.UserID, orgID)
	if err != nil {
		return err
	}
	if actor.Role.Level() <= target.Role.Level() {
		return ErrElevationTargetRole
	}
	// Revoking twice is a no-op, not a 404: the caller asked for the same end state.
	if e.RevokedAt != 0 {
		return nil
	}

	revoked, err := s.elevs.RevokeElevation(ctx, elevationID, actorID)
	if err != nil {
		return err
	}
	if !revoked {
		return permission.ErrElevationNotFound
	}

	s.logger.Info("permission elevation revoked",
		"org_id", orgID,
		"actor_id", actorID,
		"target_user_id", e.UserID,
		"elevation_id", elevationID,
	)
	s.record(ctx, actorID, "permission_elevation_revoked", target, e, ipAddress)

	return nil
}

// durableOnly drops temporary grants. A durable elevation may be re-checked against the
// actor's role and managed grants, but never against another elevation, so a loan cannot
// be re-lent unless it was explicitly marked delegable.
func durableOnly(grants []*permission.ResourcePermission) []*permission.ResourcePermission {
	out := make([]*permission.ResourcePermission, 0, len(grants))
	for _, g := range grants {
		if g.ExpiresAt == 0 {
			out = append(out, g)
		}
	}

	return out
}

// findDelegable returns a live delegable elevation covering exactly this action and scope.
func findDelegable(grants []*permission.ResourcePermission, action permission.Action, scope string, nowMS int64) *permission.ResourcePermission {
	for _, g := range grants {
		if !g.Delegable || g.ExpiresAt <= 0 || g.ExpiresAt <= nowMS {
			continue
		}
		for _, a := range g.Actions {
			if a == action && g.Scope == scope {
				return g
			}
		}
	}

	return nil
}

func isOrgAction(action permission.Action) bool {
	for _, known := range permission.AllActions() {
		if known == action {
			return true
		}
	}

	return false
}

// validateElevationScope keeps a grant on the action's own resource: a device action on
// devices:<id> or devices:*, an org action on org:* only. A narrower org scope would not
// satisfy a check made at org:*, so it is refused rather than stored inert.
func validateElevationScope(action permission.Action, scope string) error {
	required := permission.RequiredScope(action)
	if required == "" {
		return ErrElevationInvalidAction
	}

	prefix := required + ":"
	if !strings.HasPrefix(scope, prefix) {
		return ErrElevationInvalidScope
	}
	resource := strings.TrimPrefix(scope, prefix)
	if resource == "" {
		return ErrElevationInvalidScope
	}
	if required == permission.ScopeOrg && resource != "*" {
		return ErrElevationInvalidScope
	}

	return nil
}

func (s *ElevationService) record(ctx context.Context, actorID, action string, target *organization.OrganizationMember, e *permission.Elevation, ipAddress string) {
	if s.auditor == nil {
		return
	}

	resourceID := target.UserEmail
	if resourceID == "" {
		resourceID = target.UserID
	}
	ttlMinutes := (e.ExpiresAt - e.GrantedAt) / int64(time.Minute/time.Millisecond)

	s.auditor.AdminAction(ctx, actorID, action, "user", resourceID, ipAddress, map[string]string{
		"action":       string(e.Action),
		"scope":        e.Scope,
		"ttl_minutes":  strconv.FormatInt(ttlMinutes, 10),
		"elevation_id": e.ID,
		"delegable":    strconv.FormatBool(e.Delegable),
	})
}
