# gammascope-api

A Go backend for [GammaScope](https://github.com/ryancarnegie/GammaScope), my options-flow scanner. It's being built in stages. So far it has a **distributed rate limiter** that sits in front of every API request and enforces one shared limit across multiple server instances using Redis.

## What it does

- **Token-bucket algorithm.** Each client gets a bucket of tokens, and each request spends one. Tokens refill at a steady rate, so short bursts are allowed but sustained spam isn't.
- **Lazy refill.** No background timers. The bucket works out how many tokens have dripped in since it was last used, at the moment a request arrives.
- **Per-client limits.** Each client gets its own bucket, keyed by `X-API-Key` header if present, otherwise by IP address.
- **Concurrency-safe.** Both the client map and each bucket are guarded by a `sync.Mutex`, so simultaneous requests can't double-spend a token.
- **Standard HTTP behaviour.** Over-limit requests get `429 Too Many Requests` with a `Retry-After` header.
- **Distributed mode (Redis).** Buckets live in Redis, so every server instance shares the same count. The read-refill-spend-save sequence runs as one atomic **Lua script**, which does across servers what the mutex does inside one process. It uses Redis's clock so servers never disagree on time.
- **Automatic cleanup.** Each bucket gets an `EXPIRE`, so idle clients are deleted instead of piling up in memory.
- **Fails open.** If Redis is unreachable, requests are allowed through and the error is logged, so a limiter outage doesn't take down the API.

## The bug Redis fixes

With in-memory buckets, two server instances each keep their own count. A client spreading requests across both gets **double** the limit:

| Store  | 10 requests, alternating between :8080 and :8081, limit 5 |
|--------|------------------------------------------------------------|
| memory | 10 × `200`, nothing blocked                                |
| redis  | 5 × `200`, then 5 × `429`                                  |

## Project layout

```
limiter/
  bucket.go            token bucket (Allow, lazy refill, mutex)
  bucket_test.go       burst, refill, and 1,000-goroutine concurrency tests
  middleware.go        per-client limiter + net/http middleware
  middleware_test.go   httptest: 429 after the limit, clients isolated
  redis.go             distributed limiter: atomic Lua token bucket in Redis
main.go                demo server: burst of 5, then 1 req/sec (-port, -store, -redis flags)
```

## Run it

Requires Go 1.22+ and Docker (for Redis).

```
go test ./... -v
docker run -d --name redis -p 6379:6379 redis:7
go run . -port 8080
go run . -port 8081          # second instance, in another terminal
go run . -store memory       # in-memory mode, to compare
```

Then hit `http://localhost:8080/ping` repeatedly. The first 5 requests return `200`, and after that you get `429` until tokens refill.

```
for /L %i in (1,1,10) do @curl -s -o nul -w "%{http_code}\n" http://localhost:8080/ping
```

## Testing

The concurrency test fires 1,000 goroutines at a bucket holding 100 tokens and asserts that **exactly** 100 succeed. Removing the mutex makes it fail, which demonstrates the race condition the lock prevents.

## Roadmap

- [x] **Stage 1:** in-memory token bucket, per-client middleware, tests
- [x] **Stage 2a:** distributed limiting with Redis, atomic Lua script, automatic expiry of idle clients
- [ ] **Stage 2b:** Docker Compose (Redis + multiple instances behind one command), load testing
- [ ] **Stage 3:** GammaScope backend: Postgres, REST endpoints for scan results, WebSocket live updates, API-key auth
