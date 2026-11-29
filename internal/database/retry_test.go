package database

import (
	"context"
	"errors"
	"testing"

	sqlite "modernc.org/sqlite/lib"
)

type retryError int

func (e retryError) Error() string { return "test SQLite failure" }
func (e retryError) Code() int     { return int(e) }

func TestRetryContentionWithoutReplayingPermanentFailures(t *testing.T) {
	calls := 0
	err := Retry(t.Context(), func(context.Context) error {
		calls++
		if calls < 3 {
			return retryError(sqlite.SQLITE_BUSY_SNAPSHOT)
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatal(calls, err)
	}
	for _, code := range []int{sqlite.SQLITE_CORRUPT, sqlite.SQLITE_CONSTRAINT_UNIQUE} {
		calls = 0
		err = Retry(t.Context(), func(context.Context) error { calls++; return retryError(code) })
		if err == nil || calls != 1 {
			t.Fatal("permanent error was retried", calls, err)
		}
	}
	calls = 0
	err = Retry(t.Context(), func(context.Context) error { calls++; return retryError(sqlite.SQLITE_LOCKED) })
	if err == nil || calls != 4 {
		t.Fatal("retry budget was not bounded", calls, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	err = Retry(ctx, func(context.Context) error { cancel(); return retryError(sqlite.SQLITE_BUSY) })
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
}
