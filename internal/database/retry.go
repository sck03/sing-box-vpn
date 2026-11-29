package database

import (
	"context"
	"errors"
	"time"

	sqlite "modernc.org/sqlite/lib"
)

// Transient recognizes contention and expired operation budgets, not damaged
// databases, permission failures or constraint violations.
func Transient(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var coded interface{ Code() int }
	if errors.As(err, &coded) {
		switch coded.Code() & 0xff {
		case sqlite.SQLITE_BUSY, sqlite.SQLITE_LOCKED:
			return true
		}
	}
	return false
}

// Retry is only for rolled-back transactions or idempotent statements. Never
// wrap task execution: a lost completion response must not replay mutations.
func Retry(ctx context.Context, operation func(context.Context) error) error {
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		child, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := operation(child)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !Transient(err) || attempt == 3 {
			return err
		}
		timer := time.NewTimer(50 * time.Millisecond << attempt)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
