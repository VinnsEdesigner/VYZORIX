package wire

import (
	"context"
	"errors"
	"time"

	domainorganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

// DeviceNotificationAuthorizer checks the organisation permission that gates
// device lifecycle notifications. Delivery and history are personal surfaces,
// but the resource that produces them belongs to the organisation, so the
// recipient must hold devices.notifications.read there and the organisation
// must not have switched the capability off.
type deviceNotificationMembers interface {
	FindByUserAndOrg(ctx context.Context, userID, orgID string) (*domainorganization.OrganizationMember, error)
}

type deviceNotificationGrants interface {
	ListEffective(ctx context.Context, userID, orgID string) ([]*permission.ResourcePermission, error)
}

type deviceNotificationPolicy interface {
	DisabledCapabilitiesAt(ctx context.Context, orgID string, now time.Time) ([]string, error)
}

type DeviceNotificationAuthorizer struct {
	members deviceNotificationMembers
	grants  deviceNotificationGrants
	policy  deviceNotificationPolicy
}

// NewDeviceNotificationAuthorizer builds the authorizer from the membership,
// grant, and policy stores.
func NewDeviceNotificationAuthorizer(
	members deviceNotificationMembers,
	grants deviceNotificationGrants,
	policy deviceNotificationPolicy,
) *DeviceNotificationAuthorizer {
	return &DeviceNotificationAuthorizer{members: members, grants: grants, policy: policy}
}

// CanReceiveDeviceNotification reports whether userID may receive device
// lifecycle notifications for orgID. A missing or inactive membership is a
// denial, not an error; the notification service logs real read failures and
// skips delivery.
func (a *DeviceNotificationAuthorizer) CanReceiveDeviceNotification(ctx context.Context, orgID, userID string) (bool, error) {
	if a == nil || orgID == "" || userID == "" {
		return false, nil
	}

	member, err := a.members.FindByUserAndOrg(ctx, userID, orgID)
	if errors.Is(err, domainorganization.ErrMemberNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if member == nil || !member.IsActive() {
		return false, nil
	}

	grants, err := a.grants.ListEffective(ctx, userID, orgID)
	if err != nil {
		return false, err
	}
	if !permission.NewEvaluator(string(member.Role), grants).
		Grants(permission.ActionDevicesNotificationsRead, permission.WildcardScope(permission.ScopeOrg)) {
		return false, nil
	}

	if a.policy != nil {
		disabled, err := a.policy.DisabledCapabilitiesAt(ctx, orgID, time.Now())
		if err != nil {
			return false, err
		}
		for _, capability := range disabled {
			if capability == string(permission.ActionDevicesNotificationsRead) {
				return false, nil
			}
		}
	}

	return true, nil
}
