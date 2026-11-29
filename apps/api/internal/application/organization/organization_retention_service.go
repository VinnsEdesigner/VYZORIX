package organization

import (
	"context"
	"log/slog"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
)

// RetentionStore deletes aged rows for one organisation.
//
// Declared as an interface so this package does not depend on the storage layer,
// and so the service can be tested against a fake that records what it was asked
// to delete.
type RetentionStore interface {
	// OrganizationIDs returns every organisation whose retention may apply.
	OrganizationIDs(ctx context.Context) ([]string, error)
	// DeleteTelemetryBefore removes the organisation's telemetry older than cutoff.
	DeleteTelemetryBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// DeleteDeviceLogsBefore removes the organisation's device logs older than cutoff.
	DeleteDeviceLogsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// DeleteAuditLogsBefore removes the organisation's audit entries older than cutoff.
	DeleteAuditLogsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
}

// RetentionService applies each organisation's retention policy.
//
// Retention is a policy, not a preference: an organisation sets how long its data
// is kept, and the setting is only real if something actually deletes. Before
// this, audit cleanup existed but was never called, so the setting would have
// been a number nobody acted on.
type RetentionService struct {
	store  RetentionStore
	policy *PolicyService
	logger *slog.Logger
	now    func() time.Time
}

// NewRetentionService creates a new RetentionService.
func NewRetentionService(store RetentionStore, policySvc *PolicyService, logger *slog.Logger) *RetentionService {
	return &RetentionService{store: store, policy: policySvc, logger: logger, now: time.Now}
}

// RetentionResult is what one organisation's run removed, for the log line and
// for the tests.
type RetentionResult struct {
	Telemetry  int64
	DeviceLogs int64
	AuditLogs  int64
}

// Total is the number of rows removed across all tables.
func (r RetentionResult) Total() int64 {
	return r.Telemetry + r.DeviceLogs + r.AuditLogs
}

// RunOnce applies every organisation's retention policy exactly once.
//
// A failure for one organisation is logged and the run continues: one tenant's
// bad state must not stop every other tenant's cleanup.
func (s *RetentionService) RunOnce(ctx context.Context) (int, error) {
	orgIDs, err := s.store.OrganizationIDs(ctx)
	if err != nil {
		return 0, err
	}

	processed := 0

	for _, orgID := range orgIDs {
		if ctx.Err() != nil {
			return processed, ctx.Err()
		}

		removed, runErr := s.runForOrganization(ctx, orgID)
		if runErr != nil {
			s.logger.Error("retention run failed for organisation", "org_id", orgID, "error", runErr)

			continue
		}

		processed++

		// One line per organisation per run, not per row: a reader needs "removed
		// N rows older than D days", and per-row logging would flood the trail with
		// the cleanup's own output.
		if removed.Total() > 0 {
			s.logger.Info("retention removed rows",
				"org_id", orgID,
				"telemetry", removed.Telemetry,
				"device_logs", removed.DeviceLogs,
				"audit_logs", removed.AuditLogs)
		}
	}

	return processed, nil
}

// runForOrganization applies one organisation's three retention settings.
//
// A zero value means "keep forever" and skips that table entirely, which is
// today's behaviour and must stay the default.
func (s *RetentionService) runForOrganization(ctx context.Context, orgID string) (RetentionResult, error) {
	resolved, err := s.policy.Effective(ctx, orgID)
	if err != nil {
		return RetentionResult{}, err
	}

	var out RetentionResult

	if days, _ := PolicyInt(resolved, policy.KeyTelemetryRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.DeleteTelemetryBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.Telemetry = n
	}

	if days, _ := PolicyInt(resolved, policy.KeyLogRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.DeleteDeviceLogsBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.DeviceLogs = n
	}

	if days, _ := PolicyInt(resolved, policy.KeyAuditRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.DeleteAuditLogsBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.AuditLogs = n
	}

	return out, nil
}
