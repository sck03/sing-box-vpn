package manage

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestSnapshotCacheInvalidationDuringLoad(t *testing.T) {
	var cache snapshotCache[uint64]
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	result := make(chan uint64, 1)
	load := func(_ context.Context, version uint64) (uint64, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return version, nil
	}
	go func() {
		value, err := cache.read(t.Context(), time.Minute, load)
		if err != nil {
			t.Error(err)
		}
		result <- value
	}()
	<-started
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := cache.read(ctx, time.Minute, load); !errors.Is(err, context.Canceled) {
		t.Fatal("waiter ignored cancellation", err)
	}
	cache.invalidate()
	close(release)
	if value := <-result; value != 1 {
		t.Fatal("returned stale sample", value)
	}
	for range 5 {
		if value, err := cache.read(t.Context(), time.Minute, load); err != nil || value != 1 {
			t.Fatal(value, err)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("cache failed to share samples", calls.Load())
	}
	if _, err := cache.read(t.Context(), 0, load); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatal("expired sample reused")
	}
}
