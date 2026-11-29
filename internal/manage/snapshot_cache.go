package manage

import (
	"context"
	"sync"
	"time"
)

// snapshotCache owns a bounded, on-demand sample shared by all readers. A
// mutation during loading invalidates that sample before it can be returned.
type snapshotCache[T any] struct {
	mu      sync.Mutex
	version uint64
	at      time.Time
	value   T
	valid   bool
	loading chan struct{}
}

func (c *snapshotCache[T]) invalidate() {
	c.mu.Lock()
	c.valid = false
	c.version++
	c.mu.Unlock()
}

func (c *snapshotCache[T]) read(ctx context.Context, ttl time.Duration, load func(context.Context, uint64) (T, error)) (T, error) {
	for {
		var zero T
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		c.mu.Lock()
		if c.valid && time.Since(c.at) < ttl {
			value := c.value
			c.mu.Unlock()
			return value, nil
		}
		if pending := c.loading; pending != nil {
			c.mu.Unlock()
			select {
			case <-pending:
				continue
			case <-ctx.Done():
				return zero, ctx.Err()
			}
		}
		pending, version := make(chan struct{}), c.version
		c.loading = pending
		c.mu.Unlock()
		child, cancel := context.WithTimeout(ctx, 10*time.Second)
		value, err := load(child, version)
		if err == nil {
			err = ctx.Err()
		}
		cancel()
		c.mu.Lock()
		current := version == c.version
		if err == nil && current {
			c.value, c.at, c.valid = value, time.Now(), true
		}
		c.loading = nil
		close(pending)
		c.mu.Unlock()
		if err != nil || current {
			return value, err
		}
	}
}
