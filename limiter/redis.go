package limiter

import (
	"context"
	"log"
	"math"
	"net/http"

	"github.com/redis/go-redis/v9"
)

// The same token-bucket logic as bucket.go, but run inside Redis as one uninterruptible step.
var tokenBucketScript = redis.NewScript(`
local key      = KEYS[1]
local capacity = tonumber(ARGV[1])
local rate     = tonumber(ARGV[2])
local ttl      = tonumber(ARGV[3])

-- use Redis's clock so every server agrees on the time
local t   = redis.call('TIME')
local now = tonumber(t[1]) + tonumber(t[2]) / 1000000

local data   = redis.call('HMGET', key, 'tokens', 'last')
local tokens = tonumber(data[1])
local last   = tonumber(data[2])
if tokens == nil then          -- first visit: full bucket
  tokens = capacity
  last = now
end

tokens = math.min(capacity, tokens + (now - last) * rate)  -- lazy refill

local allowed = 0
if tokens >= 1 then
  tokens = tokens - 1
  allowed = 1
end

redis.call('HSET', key, 'tokens', tostring(tokens), 'last', tostring(now))
redis.call('EXPIRE', key, ttl)  -- idle clients get deleted automatically
return allowed
`)

type RedisLimiter struct {
	rdb      *redis.Client
	capacity float64
	rate     float64
	ttl      int // seconds until an idle client's bucket is deleted
}

func NewRedisLimiter(rdb *redis.Client, capacity, rate float64) *RedisLimiter {
	ttl := 60
	if rate > 0 {
		ttl = int(math.Ceil(capacity/rate)) + 1 // after this long, the bucket would be full anyway
	}
	return &RedisLimiter{rdb: rdb, capacity: capacity, rate: rate, ttl: ttl}
}

func (l *RedisLimiter) Allow(ctx context.Context, key string) (bool, error) {
	n, err := tokenBucketScript.Run(ctx, l.rdb, []string{"ratelimit:" + key},
		l.capacity, l.rate, l.ttl).Int()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (l *RedisLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, err := l.Allow(r.Context(), clientKey(r))
		if err != nil {
			// Redis is down: let the request through rather than take the whole site down ("fail open")
			log.Printf("rate limiter unavailable, allowing request: %v", err)
			next.ServeHTTP(w, r)
			return
		}
		if !ok {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "429 Too Many Requests - slow down", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
