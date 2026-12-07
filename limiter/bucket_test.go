package limiter

import (
	"sync"
	"testing"
	"time"
)

// 3 tickets: the first 3 requests get in, the 4th is turned away.
func TestBurstThenBlock(t *testing.T) {
	b := NewBucket(3, 1)
	for i := 1; i <= 3; i++ {
		if !b.Allow() {
			t.Fatalf("request %d should be allowed", i)
		}
	}
	if b.Allow() {
		t.Fatal("request 4 should be blocked")
	}
}

// After waiting, a ticket should have refilled.
func TestRefill(t *testing.T) {
	b := NewBucket(1, 10) // 10 per second = one every 100ms
	b.Allow()
	time.Sleep(120 * time.Millisecond)
	if !b.Allow() {
		t.Fatal("a ticket should have refilled after 120ms")
	}
}

// 1,000 requests at the same moment against 100 tickets: exactly 100 must get in.
func TestConcurrentSafety(t *testing.T) {
	b := NewBucket(100, 0) // no refill
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func() { // "go" starts this as a separate, simultaneous goroutine
			defer wg.Done()
			if b.Allow() {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait() // wait for all 1,000 to finish
	if allowed != 100 {
		t.Fatalf("expected exactly 100 allowed, got %d", allowed)
	}
}