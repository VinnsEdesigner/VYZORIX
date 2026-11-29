package organization

import "strings"

// NotificationSeverity is how urgent a notification is. The order is
// least-to-most severe, so a comparison answers "is this below the floor".
type NotificationSeverity string

const (
	SeverityInfo     NotificationSeverity = "info"
	SeverityWarning  NotificationSeverity = "warning"
	SeverityCritical NotificationSeverity = "critical"
)

// severityRank orders the severities for comparison. A higher number is more
// severe, so "deliver if rank >= floor" is the whole rule.
var severityRank = map[NotificationSeverity]int{
	SeverityInfo:     0,
	SeverityWarning:  1,
	SeverityCritical: 2,
}

// Rank returns the severity's position in the ordering. An unknown severity
// ranks as info, so a value the table does not list is never silently treated as
// critical.
func (s NotificationSeverity) Rank() int {
	if rank, ok := severityRank[s]; ok {
		return rank
	}

	return severityRank[SeverityInfo]
}

// IsKnownNotificationSeverity reports whether raw is one of the accepted values.
// It backs the policy schema's enum, so the setting and this package cannot
// disagree about what a severity is.
func IsKnownNotificationSeverity(raw string) bool {
	_, ok := severityRank[NotificationSeverity(strings.ToLower(strings.TrimSpace(raw)))]

	return ok
}

// eventSeverities is the explicit mapping. A key absent here has no entry, which
// is different from mapping to info: IsKnownEventType exists so a test can tell
// "deliberately info" from "nobody has classified this yet".
var eventSeverities = map[string]NotificationSeverity{
	"threshold_breach":     SeverityCritical,
	"device_offline":       SeverityCritical,
	"error":                SeverityCritical,
	"command_failed":       SeverityCritical,
	"update_available":     SeverityWarning,
	"registration_request": SeverityWarning,
	"device_online":        SeverityInfo,
	// A change to a person's own access is not a fleet alert that a severity floor is
	// meant to mute: it is addressed to them and they need it. Warning keeps it above a
	// "warning" floor, so an organisation that mutes routine chatter still tells the
	// person their access was suspended and why.
	"member_access_changed": SeverityWarning,
}

// IsKnownEventType reports whether eventType has an explicit severity entry.
//
// It is exported so the notification package's test can assert every EventType it
// defines is classified here. The domain cannot import that package (the
// dependency points the other way), so the strings are the contract and this is
// how drift is caught.
func IsKnownEventType(eventType string) bool {
	_, ok := eventSeverities[strings.ToLower(strings.TrimSpace(eventType))]

	return ok
}

// EventSeverity maps a notification event type to its severity.
//
// It lives here, next to the concept, rather than being judged at each call site:
// whether a device coming online is "info" is a decision about the product, and
// it should be made once so two channels cannot disagree about the same event.
//
// An event type with no entry is treated as info — the least severe — so an event
// added later is delivered by default rather than silently swallowed by a floor.
// IsKnownEventType is what lets a test catch an unclassified event rather than
// relying on the lenient default.
func EventSeverity(eventType string) NotificationSeverity {
	if severity, ok := eventSeverities[strings.ToLower(strings.TrimSpace(eventType))]; ok {
		return severity
	}

	return SeverityInfo
}

// MeetsSeverityFloor reports whether an event at eventSeverity should be delivered
// given a floor. An empty floor means no floor, so everything is delivered.
//
// The floor suppresses and never escalates: a critical floor does not make a
// warning critical, it drops it.
func MeetsSeverityFloor(eventSeverity NotificationSeverity, floor string) bool {
	if strings.TrimSpace(floor) == "" {
		return true
	}

	return eventSeverity.Rank() >= NotificationSeverity(strings.ToLower(strings.TrimSpace(floor))).Rank()
}
