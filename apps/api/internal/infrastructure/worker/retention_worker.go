package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/serverlock"
)

// RetentionWorker applies each organisation's data-retention policy on an
// interval.
//
// Before this worker existed, audit cleanup existed as a repository method but
// nothing ever called it, so a retention setting would have been a stored number
// with no effect. The worker is what makes the setting real.
type RetentionWorker struct {
	service  *organization.RetentionService
	lockSvc  *serverlock.Service
	logger   *slog.Logger
	stopCh   chan struct{}
	doneCh   chan struct{}
	interval time.Duration
}

// NewRetentionWorker creates a new RetentionWorker.
func NewRetentionWorker(service *organization.RetentionService, lockSvc *serverlock.Service, logger *slog.Logger, interval time.Duration) *RetentionWorker {
	return &RetentionWorker{
		service:  service,
		lockSvc:  lockSvc,
		logger:   logger,
		interval: interval,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

// Start begins the worker loop.
func (w *RetentionWorker) Start() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				if w.logger != nil {
					w.logger.Error("retention worker panicked, restarting", "panic", r)
				}
				w.Start()
			}
		}()
		w.run()
	}()
	w.logger.Info("retention worker started", "interval", w.interval.String())
}

// Stop halts the worker and waits for its loop to exit.
func (w *RetentionWorker) Stop() {
	close(w.stopCh)
	<-w.doneCh
	w.logger.Info("retention worker stopped")
}

func (w *RetentionWorker) run() {
	defer close(w.doneCh)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.apply()
		}
	}
}

func (w *RetentionWorker) apply() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if w.lockSvc != nil {
		acquired, err := w.lockSvc.Acquire(ctx, "retention-worker", "primary", w.interval)
		if err != nil || !acquired {
			return
		}
		defer func() { _ = w.lockSvc.Release(ctx, "retention-worker", "primary") }()
	}

	processed, err := w.service.RunOnce(ctx)
	if err != nil {
		w.logger.Error("retention run failed", "error", err, "organizations_processed", processed)

		return
	}

	if processed > 0 {
		w.logger.Info("retention run complete", "organizations_processed", processed)
	}
}

// Healthy reports whether the worker has not yet been stopped.
func (w *RetentionWorker) Healthy() bool {
	select {
	case <-w.doneCh:
		return false
	default:
		return true
	}
}
