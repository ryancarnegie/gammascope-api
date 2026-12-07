package limiter

import (
	"sync"
	"time"
)

// Bucket hands out "tickets" (tokens). Each request uses one.
// It holds at most `capacity` tokens and refills `refillRate` per second.
type Bucket struct {
	mu         sync.Mutex // the lock: only one request at a time may change the bucket
	tokens     float64
	capacity   float64
	refillRate float64
	last       time.Time // when we last topped the bucket up
}

func NewBucket(capacity, refillRate float64) *Bucket {
	return &Bucket{tokens: capacity, capacity: capacity, refillRate: refillRate, last: time.Now()}
}

// Allow returns true if the request may go through, false if it must be turned away.
func (b *Bucket) Allow() bool {
	b.mu.Lock()         // take the lock
	defer b.mu.Unlock() // and always give it back when we leave

	// Refill: add the tokens that "dripped in" since last time, but never above capacity.
	now := time.Now()
	b.tokens = min(b.capacity, b.tokens+now.Sub(b.last).Seconds()*b.refillRate)
	b.last = now

	if b.tokens >= 1 {
		b.tokens-- // spend a ticket
		return true
	}
	return false
}