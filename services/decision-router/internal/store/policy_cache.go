package store

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/rules"
)

// PolicyLoader fetches the latest PolicyConfig from Redis.
type PolicyLoader func(ctx context.Context) (rules.PolicyConfig, error)

type cachedPolicy struct {
	cfg      rules.PolicyConfig
	loadedAt time.Time
}

// PolicyCache caches global PolicyConfig in memory using lock-free atomic reads and a short TTL.
type PolicyCache struct {
	ttl    time.Duration
	loader PolicyLoader
	now    func() time.Time
	ptr    atomic.Pointer[cachedPolicy]
	mu     sync.Mutex
}

// NewPolicyCache constructs a PolicyCache with the given TTL and loader.
func NewPolicyCache(ttl time.Duration, loader PolicyLoader) *PolicyCache {
	return &PolicyCache{
		ttl:    ttl,
		loader: loader,
		now:    time.Now,
	}
}

// Get returns the cached PolicyConfig if within TTL, refreshing single-flight on expiry.
func (c *PolicyCache) Get(ctx context.Context) (rules.PolicyConfig, error) {
	if cur := c.ptr.Load(); cur != nil && c.now().Sub(cur.loadedAt) < c.ttl {
		return cur.cfg, nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if cur := c.ptr.Load(); cur != nil && c.now().Sub(cur.loadedAt) < c.ttl {
		return cur.cfg, nil
	}

	cfg, err := c.loader(ctx)
	if err != nil {
		if stale := c.ptr.Load(); stale != nil {
			return stale.cfg, nil
		}
		return rules.DefaultPolicyConfig(), err
	}

	c.ptr.Store(&cachedPolicy{cfg: cfg, loadedAt: c.now()})
	return cfg, nil
}
