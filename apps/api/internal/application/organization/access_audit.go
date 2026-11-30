// SPDX-License-Identifier: Apache-2.0
package organization

import (
	"context"
	"encoding/json"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

// writeAccessEvent records an access change against the organisation's audit log.
// Nil-safe: a service wired without an audit logger still works.
func writeAccessEvent(ctx context.Context, logger *audit.Logger, event audit.AccessEvent) {
	if logger == nil {
		return
	}
	event.ActorType = "user"
	logger.Access(ctx, event)
}

func memberAuditMetadata(member *organization.OrganizationMember) map[string]string {
	return map[string]string{
		"target_user_id": member.UserID,
		"target_email":   member.UserEmail,
		"target_name":    member.UserName,
	}
}

func roleJSON(role organization.OrganizationRole) string {
	encoded, _ := json.Marshal(map[string]string{"role": string(role)})
	return string(encoded)
}

func statusJSON(status organization.MemberLifecycle) string {
	encoded, _ := json.Marshal(map[string]string{"status": string(status)})
	return string(encoded)
}

func invitationStatusJSON(status organization.InvitationStatus) string {
	encoded, _ := json.Marshal(map[string]string{"status": string(status)})
	return string(encoded)
}

func ownerJSON(userID string) string {
	encoded, _ := json.Marshal(map[string]string{"owner_user_id": userID})
	return string(encoded)
}
