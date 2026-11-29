package wire

import (
	"context"
	"fmt"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"

	appnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
)

// memberAccessNotifier turns a membership change into a notification for the affected
// member. It lives in the wiring layer because it joins two applications that must not
// import each other: organization decides *that* access changed, notification decides
// *how* to reach the person.
type memberAccessNotifier struct {
	svc *appnotification.Service
	// actors resolves the account that made the change to a readable address, so the member
	// is told whom to ask rather than left guessing.
	actors audit.ActorLookup
}

// NewMemberAccessNotifier adapts the notification service to the member notifier.
func NewMemberAccessNotifier(svc *appnotification.Service, actors audit.ActorLookup) orgapplication.MemberNotifier {
	return &memberAccessNotifier{svc: svc, actors: actors}
}

// NotifyMemberAccessChanged sends the change over every channel the member has enabled.
// The reason is carried verbatim: it is the point of the notification existing at all.
func (n *memberAccessNotifier) NotifyMemberAccessChanged(ctx context.Context, change orgapplication.MemberAccessChange) error {
	if n.svc == nil {
		return nil
	}

	otp := change.OrganizationName
	if otp == "" {
		otp = "your organisation"
	}

	var subject, body string

	switch change.Trigger {
	case "suspended":
		subject = fmt.Sprintf("Your access to %s has been suspended", otp)
		body = fmt.Sprintf("Your access to %s has been suspended.", otp)
	case "reinstated":
		subject = fmt.Sprintf("Your access to %s has been restored", otp)
		body = fmt.Sprintf("Your access to %s has been restored.", otp)
	case "removed":
		subject = fmt.Sprintf("You have been removed from %s", otp)
		body = fmt.Sprintf("Your membership of %s has ended.", otp)
	case "role_changed":
		subject = fmt.Sprintf("Your role in %s has changed", otp)
		body = fmt.Sprintf("Your role in %s changed from %s to %s.", otp, change.PreviousRole, change.NewRole)
	default:
		subject = fmt.Sprintf("Your access to %s has changed", otp)
		body = fmt.Sprintf("Your access to %s has changed.", otp)
	}

	if change.Reason != "" {
		body += fmt.Sprintf("\n\nReason given: %s", change.Reason)
	}

	if change.ActorEmail == "" && change.ActorUserID != "" && n.actors != nil {
		if email, err := n.actors.EmailForUser(ctx, change.ActorUserID); err == nil {
			change.ActorEmail = email
		}
	}

	if change.ActorEmail == "" && change.ActorUserID != "" && n.actors != nil {
		if email, err := n.actors.EmailForUser(ctx, change.ActorUserID); err == nil {
			change.ActorEmail = email
		}
	}

	if change.ActorEmail != "" {
		body += fmt.Sprintf("\n\nThis was done by %s.", change.ActorEmail)
	}

	return n.svc.SendNotification(ctx, appnotification.EventData{
		EventType:      appnotification.EventTypeMemberAccessChanged,
		UserID:         change.UserID,
		UserEmail:      change.MemberEmail,
		UserName:       change.MemberName,
		OrganizationID: change.OrganizationID,
		AlertType:      subject,
		ErrorMessage:   body,
	})
}
