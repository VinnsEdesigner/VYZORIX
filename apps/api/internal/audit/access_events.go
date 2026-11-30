package audit

import "context"

const (
	ActionMemberInvited                   Action = "member_invited"
	ActionMemberJoined                    Action = "member_joined"
	ActionMemberRoleChanged               Action = "member_role_changed"
	ActionMemberSuspended                 Action = "member_suspended"
	ActionMemberReinstated                Action = "member_reinstated"
	ActionMemberRemoved                   Action = "member_removed"
	ActionMemberOwnershipTransferred      Action = "member_ownership_transferred"
	ActionInvitationCreated               Action = "invitation_created"
	ActionInvitationRevoked               Action = "invitation_revoked"
	ActionInvitationAccepted              Action = "invitation_accepted"
	ActionInvitationRejected              Action = "invitation_rejected"
	ActionOrgPolicyChanged                Action = "org_policy_changed"
	ActionOrgPreferenceChanged            Action = "org_preference_changed"
	ActionOrgPreferenceEnforcementChanged Action = "org_preference_enforcement_changed"
)

var accessActions = []Action{
	ActionMemberInvited,
	ActionMemberJoined,
	ActionMemberRemoved,
	ActionMemberReinstated,
	ActionMemberRoleChanged,
	ActionMemberSuspended,
	ActionOrgPolicyChanged,
	ActionOrgPreferenceChanged,
	ActionOrgPreferenceEnforcementChanged,
}

// AccessActions returns the access-audit event names, sorted.
func AccessActions() []string {
	out := make([]string, len(accessActions))
	for i, action := range accessActions {
		out[i] = string(action)
	}
	return out
}

var invitationAccessActions = []Action{
	ActionInvitationCreated,
	ActionInvitationAccepted,
	ActionInvitationRejected,
	ActionInvitationRevoked,
}

// IsAccessAction reports whether action belongs to the access audit (the vocabulary
// list, plus invitation lifecycle which is access-identifying for redaction purposes).
func IsAccessAction(action string) bool {
	for _, known := range accessActions {
		if string(known) == action {
			return true
		}
	}
	for _, known := range invitationAccessActions {
		if string(known) == action {
			return true
		}
	}
	return false
}

// AccessEvent is one access change. IP address, user agent and trace id come
// from the request metadata carried in ctx.
type AccessEvent struct {
	OrgID        string
	ActorID      string
	ActorEmail   string
	ActorType    string
	Action       Action
	ResourceType string
	ResourceID   string
	Result       Result
	OldValue     string
	NewValue     string
	Metadata     map[string]string
}

// Access records an access change. The logger is nil-safe so an unwired audit
// path does not change authorization behaviour.
func (l *Logger) Access(ctx context.Context, event AccessEvent) {
	if l == nil {
		return
	}

	meta := RequestMetaFrom(ctx)
	l.LogEvent(ctx, &Entry{
		OrgID:        event.OrgID,
		UserID:       event.ActorID,
		ActorEmail:   event.ActorEmail,
		ActorType:    event.ActorType,
		Action:       event.Action,
		ResourceType: event.ResourceType,
		ResourceID:   event.ResourceID,
		Result:       event.Result,
		IPAddress:    meta.IPAddress,
		UserAgent:    meta.UserAgent,
		TraceID:      meta.TraceID,
		OldValue:     event.OldValue,
		NewValue:     event.NewValue,
		Metadata:     event.Metadata,
	})
}

// Access is a no-op for environments without an audit store.
func (n *NoOpLogger) Access(_ context.Context, _ AccessEvent) {}

// RequestMeta is the transport metadata an access event needs.
type RequestMeta struct {
	IPAddress string
	UserAgent string
	TraceID   string
}

type requestMetaKey struct{}

// WithRequestMeta stores request metadata on a context.
func WithRequestMeta(ctx context.Context, meta RequestMeta) context.Context {
	return context.WithValue(ctx, requestMetaKey{}, meta)
}

// RequestMetaFrom returns the request metadata stored on a context.
func RequestMetaFrom(ctx context.Context) RequestMeta {
	meta, _ := ctx.Value(requestMetaKey{}).(RequestMeta)
	return meta
}
