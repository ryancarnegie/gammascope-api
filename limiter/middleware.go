package limiter

import (
	"net"
	"net/http"
	"sync"
)

// ClientLimiter keeps a separate bucket for every client.
type ClientLimiter struct {
	mu       sync.Mutex         // protects the map (maps aren't safe for simultaneous writes)
	buckets  map[string]*Bucket // client key -> that client's bucket
	capacity float64
	rate     float64
}

func NewClientLimiter(capacity, rate float64) *ClientLimiter {
	return &ClientLimiter{buckets: make(map[string]*Bucket), capacity: capacity, rate: rate}
}

// bucketFor finds this client's bucket, or creates one on their first visit.
func (c *ClientLimiter) bucketFor(key string) *Bucket {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.buckets[key]
	if !ok {
		b = NewBucket(c.capacity, c.rate)
		c.buckets[key] = b
	}
	return b
}

// Middleware wraps any handler: check the bucket first, then pass the request on or reject it.
func (c *ClientLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.bucketFor(clientKey(r)).Allow() {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "429 Too Many Requests - slow down", http.StatusTooManyRequests)
			return // stop here, the real handler never runs
		}
		next.ServeHTTP(w, r) // allowed: hand off to the real handler
	})
}

// clientKey identifies the caller: by API key if they sent one, otherwise by IP address.
func clientKey(r *http.Request) string {
	if k := r.Header.Get("X-API-Key"); k != "" {
		return "key:" + k
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return "ip:" + host
}