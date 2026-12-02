package wire

import (
	"context"
	"errors"
	"testing"
	"time"

	domainorganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

type fakeDeviceMembers struct {
	member *domainorganization.OrganizationMember
	err    error
}

func (f *fakeDeviceMembers) FindByUserAndOrg(context.Context, string, string) (*domainorganization.OrganizationMember, error) {
	return f.member, f.err
}

type fakeDeviceGrants struct {
	grants []*permission.ResourcePermission
	err    error
}

func (f *fakeDeviceGrants) ListEffective(context.Context, string, string) ([]*permission.ResourcePermission, error) {
	return f.grants, f.err
}

type fakeDevicePolicy struct {
	disabled []string
	err      error
}

func (f *fakeDevicePolicy) DisabledCapabilitiesAt(context.Context, string, time.Time) ([]string, error) {
	return f.disabled, f.err
}

func activeMember() *domainorganization.OrganizationMember {
	return &domainorganization.OrganizationMember{
		Role:      domainorganization.RoleViewer,
		Lifecycle: domainorganization.MemberLifecycleActive,
	}
}

func notificationGrant() *permission.ResourcePermission {
	return &permission.ResourcePermission{
		Actions: []permission.Action{permission.ActionDevicesNotificationsRead},
		Scope:   permission.WildcardScope(permission.ScopeOrg),
	}
}

func TestDeviceNotificationAuthorizerAllowsAnActiveMemberWithTheGrant(t *testing.T) {
	authorizer := NewDeviceNotificationAuthorizer(
		&fakeDeviceMembers{member: activeMember()},
		&fakeDeviceGrants{grants: []*permission.ResourcePermission{notificationGrant()}},
		&fakeDevicePolicy{},
	)

	allowed, err := authorizer.CanReceiveDeviceNotification(context.Background(), "org-1", "u1")
	if err != nil || !allowed {
		t.Fatalf("allowed=%v err=%v, want true", allowed, err)
	}
}

func TestDeviceNotificationAuthorizerRefusesMissingMembership(t *testing.T) {
	authorizer := NewDeviceNotificationAuthorizer(
		&fakeDeviceMembers{err: domainorganization.ErrMemberNotFound},
		&fakeDeviceGrants{grants: []*permission.ResourcePermission{notificationGrant()}},
		&fakeDevicePolicy{},
	)

	allowed, err := authorizer.CanReceiveDeviceNotification(context.Background(), "org-1", "u1")
	if err != nil || allowed {
		t.Fatalf("allowed=%v err=%v, want false", allowed, err)
	}
}

func TestDeviceNotificationAuthorizerRefusesInactiveMembership(t *testing.T) {
	member := activeMember()
	member.Lifecycle = domainorganization.MemberLifecycleSuspended

	authorizer := NewDeviceNotificationAuthorizer(
		&fakeDeviceMembers{member: member},
		&fakeDeviceGrants{grants: []*permission.ResourcePermission{notificationGrant()}},
		&fakeDevicePolicy{},
	)

	allowed, err := authorizer.CanReceiveDeviceNotification(context.Background(), "org-1", "u1")
	if err != nil || allowed {
		t.Fatalf("allowed=%v err=%v, want false", allowed, err)
	}
}

func TestDeviceNotificationAuthorizerRefusesWhenTheCapabilityIsOff(t *testing.T) {
	authorizer := NewDeviceNotificationAuthorizer(
		&fakeDeviceMembers{member: activeMember()},
		&fakeDeviceGrants{grants: []*permission.ResourcePermission{notificationGrant()}},
		&fakeDevicePolicy{disabled: []string{string(permission.ActionDevicesNotificationsRead)}},
	)

	allowed, err := authorizer.CanReceiveDeviceNotification(context.Background(), "org-1", "u1")
	if err != nil || allowed {
		t.Fatalf("allowed=%v err=%v, want false", allowed, err)
	}
}

func TestDeviceNotificationAuthorizerFailsClosedOnReadError(t *testing.T) {
	want := errors.New("database unavailable")
	authorizer := NewDeviceNotificationAuthorizer(
		&fakeDeviceMembers{member: activeMember()},
		&fakeDeviceGrants{err: want},
		&fakeDevicePolicy{},
	)

	allowed, err := authorizer.CanReceiveDeviceNotification(context.Background(), "org-1", "u1")
	if allowed || !errors.Is(err, want) {
		t.Fatalf("allowed=%v err=%v, want false and the read error", allowed, err)
	}
}
