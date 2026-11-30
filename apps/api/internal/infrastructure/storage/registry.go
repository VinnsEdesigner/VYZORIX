// Package migrations owns the database schema. Every table lives in exactly one
// group file next to this one, so a schema change is made where the table is
// declared rather than in a numbered migration file.
package storage

import (
	"database/sql"
	"sort"
)

// Step is one schema change. ID is the stable identity recorded in
// schema_migrations, so a step is applied once per database however the code is
// later reorganised. Seq is the order the step runs in: it is the version number
// the step used to carry. A new step leaves Seq at zero and runs after every
// existing step, in group declaration order.
type Step struct {
	Apply func(*sql.Tx) error
	ID    string
	Seq   int
}

// Group is the steps that own one domain's schema. A group is declared in the
// file that owns the domain, so adding a table to an existing domain appends a
// step rather than creating a migration file.
type Group struct {
	Name  string
	Steps []Step
}

// Groups is every group, in declaration order. Group order only breaks ties
// between steps that share a Seq, which is why it is alphabetical: it is stable
// and easy to keep that way.
var Groups = []Group{
	groupAlerting,
	groupAnnotations,
	groupAPIKeys,
	groupAudit,
	groupAuth,
	groupCommands,
	groupDeviceDeploy,
	groupDeviceEvents,
	groupDevices,
	groupEmail,
	groupEvents,
	groupIdempotency,
	groupInbox,
	groupKnownDevices,
	groupLoginSecurity,
	groupMessageQueue,
	groupMFA,
	groupNotifications,
	groupOAuth,
	groupOrganizations,
	groupPasswordReset,
	groupPermissions,
	groupPostV41,
	groupProvisioning,
	groupSecrets,
	groupServiceAccounts,
	groupSettings,
	groupTelemetry,
	groupUpdates,
	groupUsers,
	groupHistory,
}

// Steps returns every step ordered by Seq. A step declared with Seq zero is
// placed after every existing step, in group then declaration order.
func Steps() []Step {
	maxSeq := 0
	for _, g := range Groups {
		for _, s := range g.Steps {
			if s.Seq > maxSeq {
				maxSeq = s.Seq
			}
		}
	}

	next := maxSeq + 1
	out := make([]Step, 0, 128)
	for _, g := range Groups {
		for _, s := range g.Steps {
			if s.Seq == 0 {
				s.Seq = next
				next++
			}
			out = append(out, s)
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })

	return out
}

// ByID returns the step with the given ID. It reports false when no step has it.
func ByID(id string) (Step, bool) {
	for _, g := range Groups {
		for _, s := range g.Steps {
			if s.ID == id {
				return s, true
			}
		}
	}

	return Step{}, false
}
