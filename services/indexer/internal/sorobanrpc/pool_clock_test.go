package sorobanrpc

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestProviderPool_UsesInjectedClockForProbeAndRecovery(t *testing.T) {
	var clock atomic.Int64
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clock.Store(start.UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()).UTC() }

	pool := NewProviderPool([]ProviderEndpoint{
		{URL: "https://primary.example", Weight: 10000},
		{URL: "https://secondary.example", Weight: 1},
	})
	pool.now = now

	for i := 0; i < 3; i++ {
		pool.RecordResult("https://primary.example", time.Millisecond, errors.New("fail"))
	}

	stateOf := func(url string) string {
		t.Helper()
		for _, m := range pool.Metrics() {
			if m.URL == url {
				return m.State
			}
		}
		t.Fatalf("no metrics for %s", url)
		return ""
	}

	if got := stateOf("https://primary.example"); got != "tripped" {
		t.Fatalf("just after trip state = %q, want tripped", got)
	}
	client, err := pool.SelectBestClient(0)
	if err != nil {
		t.Fatalf("select before recovery: %v", err)
	}
	if client.Endpoint() != "https://secondary.example" {
		t.Fatalf("selected %q before recovery, want secondary", client.Endpoint())
	}

	clock.Store(start.Add(probeInterval + time.Nanosecond).UnixNano())
	if got := stateOf("https://primary.example"); got != "probing" {
		t.Fatalf("just after recovery interval state = %q, want probing", got)
	}
	client, err = pool.SelectBestClient(0)
	if err != nil {
		t.Fatalf("select while probing: %v", err)
	}
	if client.Endpoint() != "https://primary.example" {
		t.Fatalf("selected %q while probing, want primary", client.Endpoint())
	}

	pool.RecordResult("https://primary.example", 0, nil)
	if got := stateOf("https://primary.example"); got != "healthy" {
		t.Fatalf("after successful probe state = %q, want healthy", got)
	}
}

func TestProviderPoolConcurrentSelectionAndClock(t *testing.T) {
	var clock atomic.Int64
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clock.Store(start.UnixNano())

	pool := NewProviderPool([]ProviderEndpoint{
		{URL: "https://one.example", Weight: 3},
		{URL: "https://two.example", Weight: 2},
	})
	pool.now = func() time.Time { return time.Unix(0, clock.Load()).UTC() }

	for i := 0; i < 3; i++ {
		pool.RecordResult("https://one.example", time.Millisecond, errors.New("fail"))
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%4 == 0 {
				clock.Store(start.Add(time.Duration(i) * time.Second).UnixNano())
			}
			if i%3 == 0 {
				pool.RecordResult("https://one.example", 0, nil)
			}
			if _, err := pool.SelectBestClient(0); err != nil {
				t.Errorf("select: %v", err)
			}
			_ = pool.Metrics()
		}(i)
	}
	wg.Wait()
}
