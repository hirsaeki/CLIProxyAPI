package helps

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"
)

// VertexRegionCooldownFork coordinates capacity cooldowns across executor
// snapshots. Normal traffic is not serialized. After a known cooldown,
// a single probe can enter until its response status is classified.
type VertexRegionCooldownFork struct {
	mu       sync.Mutex
	states   map[VertexRegionKeyFork]*vertexRegionStateFork
	overflow time.Time
}

type VertexRegionKeyFork struct {
	Project, Model, Location, Tier string
}

func normalizeVertexRegionKeyFork(key VertexRegionKeyFork) VertexRegionKeyFork {
	if key.Tier == "" {
		key.Tier = "standard"
	}
	return key
}

type vertexRegionStateFork struct {
	probe bool
	until time.Time
}

const maxVertexRegionCooldownsFork = 4096

// Ready conservatively estimates the earliest permitted regional attempt.
// Claim must still be used atomically before dispatch.
func (c *VertexRegionCooldownFork) Ready(key VertexRegionKeyFork, now time.Time) time.Time {
	key = normalizeVertexRegionKeyFork(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready(key, now)
}

func (c *VertexRegionCooldownFork) ready(key VertexRegionKeyFork, now time.Time) time.Time {
	if state := c.states[key]; state != nil {
		if state.until.After(now) {
			return state.until
		}
		if state.probe {
			return now.Add(100 * time.Millisecond)
		}
		return now
	}
	// Overflow is only set if a known capacity error could not be stored
	// because the bounded map is full. Fail closed for untracked keys.
	if c.overflow.After(now) {
		return c.overflow
	}
	return now
}

// Claim admits an attempt, or returns the active cooldown. A recovering
// admission is the single probe following a recorded capacity cooldown.
// Call finish once; a zero time does not create a cooldown.
func (c *VertexRegionCooldownFork) Claim(key VertexRegionKeyFork, now time.Time) (finish func(time.Time), until time.Time, recovering bool) {
	key = normalizeVertexRegionKeyFork(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	if ready := c.ready(key, now); ready.After(now) {
		return nil, ready, false
	}
	probe := c.states[key]
	if probe != nil {
		probe.probe = true
	}
	return func(until time.Time) {
		c.mu.Lock()
		defer c.mu.Unlock()
		state := c.states[key]
		if probe != nil && state == probe {
			state.probe = false
		}
		if until.IsZero() {
			if probe != nil && state == probe && !state.until.After(now) {
				delete(c.states, key)
			}
			return
		}
		if state == nil {
			if len(c.states) >= maxVertexRegionCooldownsFork {
				for k, candidate := range c.states {
					if !candidate.probe && !candidate.until.After(now) {
						delete(c.states, k)
					}
				}
				if len(c.states) >= maxVertexRegionCooldownsFork {
					if until.After(c.overflow) {
						c.overflow = until
					}
					return
				}
			}
			if c.states == nil {
				c.states = make(map[VertexRegionKeyFork]*vertexRegionStateFork)
			}
			state = &vertexRegionStateFork{}
			c.states[key] = state
		}
		// Earlier successful attempts and shorter overlapping errors must
		// not erase a later Retry-After.
		if until.After(state.until) {
			state.until = until
		}
	}, time.Time{}, probe != nil
}

// VertexRegionWaitFork waits without introducing an HTTP read deadline after
// a generation starts.
func VertexRegionWaitFork(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// VertexRegionBackoffFork uses equal jitter over a capped exponential schedule.
func VertexRegionBackoffFork(retry int) time.Duration {
	window := time.Duration(1<<min(retry, 3)) * time.Second
	half := window / 2
	return half + time.Duration(rand.Int64N(int64(half)+1))
}

// VertexPayGoBreakerKeyFork identifies a (project, model) pair for short-lived
// Standard PayGo congestion tracking in priority_on_429 mode.
type VertexPayGoBreakerKeyFork struct {
	Project, Model string
}

const maxVertexPayGoBreakersFork = 4096

// VertexPayGoBreakerFork tracks short-lived Standard PayGo congestion windows
// so subsequent requests can route directly to Priority PayGo without repeating
// a 429 round-trip.
type VertexPayGoBreakerFork struct {
	mu     sync.Mutex
	states map[VertexPayGoBreakerKeyFork]time.Time
}

func (b *VertexPayGoBreakerFork) IsCongested(key VertexPayGoBreakerKeyFork, now time.Time) bool {
	if b == nil || key.Project == "" || key.Model == "" {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	until, ok := b.states[key]
	if !ok {
		return false
	}
	if !until.After(now) {
		delete(b.states, key)
		return false
	}
	return true
}

func (b *VertexPayGoBreakerFork) MarkCongested(key VertexPayGoBreakerKeyFork, until time.Time) {
	if b == nil || key.Project == "" || key.Model == "" || until.IsZero() {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.states == nil {
		b.states = make(map[VertexPayGoBreakerKeyFork]time.Time)
	}
	if existing, ok := b.states[key]; ok && !until.After(existing) {
		return
	}
	if len(b.states) >= maxVertexPayGoBreakersFork {
		now := time.Now()
		for k, exp := range b.states {
			if !exp.After(now) {
				delete(b.states, k)
			}
		}
		if len(b.states) >= maxVertexPayGoBreakersFork {
			return
		}
	}
	b.states[key] = until
}
