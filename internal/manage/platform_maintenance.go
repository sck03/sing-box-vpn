package manage

import (
	"context"
	"time"

	"github.com/sck03/sing-box-vpn/internal/database"
)

// Maintenance has one bounded worker. Host transitions still share the service
// lock, but receipt checks, scheduling and idle retries do not delay task claims.
func (s *PlatformService) runMaintenance(ctx context.Context) error {
	timer := time.NewTimer(0)
	defer timer.Stop()
	nextHost, nextSchedules, nextCredentials := time.Time{}, time.Time{}, time.Time{}
	credentialDelay := 5 * time.Second
	scheduleDelay := 5 * time.Second
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
		if time.Now().After(nextSchedules) {
			if s.checkScheduledWork(ctx) {
				nextSchedules = time.Now().Add(scheduleDelay)
				scheduleDelay = min(scheduleDelay*2, time.Minute)
			} else {
				scheduleDelay = 5 * time.Second
				nextSchedules = time.Now().Add(time.Minute)
			}
		}
		if time.Now().After(nextCredentials) {
			reconcile, stop := context.WithTimeout(ctx, 60*time.Second)
			pending, err := s.Accounts.HasUnpublishedCredentials(reconcile)
			if err == nil && pending {
				err = withServiceLock(reconcile, s.Root, func() error { return s.reconcileCredentials(reconcile) })
			}
			stop()
			s.backgroundResult("credential-publication", err)
			if err != nil {
				credentialDelay = min(credentialDelay*2, 5*time.Minute)
			} else {
				credentialDelay = 5 * time.Second
			}
			nextCredentials = time.Now().Add(credentialDelay)
		}
		if !s.NoSystem && time.Now().After(nextHost) {
			maintenance, stop := context.WithTimeout(ctx, 30*time.Second)
			s.schedulerResult(maintenance, "tunnel-sync", s.syncTunnel(maintenance))
			s.schedulerResult(maintenance, "certificate-schedule", s.scheduleCertificates(maintenance))
			stop()
			nextHost = time.Now().Add(30 * time.Second)
		}
		next := nextCredentials
		if nextSchedules.Before(next) {
			next = nextSchedules
		}
		if !s.NoSystem && nextHost.Before(next) {
			next = nextHost
		}
		timer.Reset(max(0, time.Until(next)))
	}
}

// Independent budgets prevent a slow receipt check from cancelling unrelated
// maintenance. Failures stay visible and retry without shutting down the panel.
func (s *PlatformService) checkScheduledWork(ctx context.Context) bool {
	jobs := []struct {
		name string
		run  func(context.Context) error
	}{
		{"panel-restart", s.reconcilePanelRestart},
		{"program-upgrade", s.reconcileProgramUpgrade},
		{"external-task-expiry", func(ctx context.Context) error {
			return database.Retry(ctx, func(query context.Context) error {
				return s.Store.ExpireExternal(query, time.Now().Add(-upgradeWaitBudget))
			})
		}},
		{"subscription-schedule", s.scheduleSubscriptions},
	}
	failed := false
	for _, job := range jobs {
		if ctx.Err() != nil {
			return true
		}
		child, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := job.run(child)
		cancel()
		s.schedulerResult(ctx, job.name, err)
		failed = failed || err != nil
	}
	return failed
}
