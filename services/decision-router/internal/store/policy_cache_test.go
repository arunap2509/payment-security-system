package store

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/rules"
)

func TestPolicyCache(t *testing.T) {
	var nowUnix atomic.Int64
	nowUnix.Store(1000)

	var loads atomic.Int32
	cache := NewPolicyCache(5*time.Second, func(_ context.Context) (rules.PolicyConfig, error) {
		loads.Add(1)
		cfg := rules.DefaultPolicyConfig()
		cfg.MaxSwipes10Min = int64(loads.Load())
		return cfg, nil
	})
	cache.now = func() time.Time { return time.Unix(nowUnix.Load(), 0) }

	// 20 concurrent reads within TTL must only call loader once.
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cfg, err := cache.Get(context.Background())
			if err != nil || cfg.MaxSwipes10Min != 1 {
				t.Errorf("got MaxSwipes10Min=%d err=%v, want 1", cfg.MaxSwipes10Min, err)
			}
		}()
	}
	wg.Wait()
	if got := loads.Load(); got != 1 {
		t.Fatalf("loads within TTL = %d, want 1", got)
	}

	// Advance past 5s TTL -> next Get refreshes once.
	nowUnix.Store(1006)
	cfg2, err := cache.Get(context.Background())
	if err != nil || cfg2.MaxSwipes10Min != 2 {
		t.Fatalf("after TTL got MaxSwipes10Min=%d err=%v, want 2", cfg2.MaxSwipes10Min, err)
	}
	if got := loads.Load(); got != 2 {
		t.Fatalf("loads after TTL = %d, want 2", got)
	}
}
