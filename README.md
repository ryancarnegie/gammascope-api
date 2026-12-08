# gammascope-api

A Go backend for [GammaScope](https://github.com/ryancarnegie/GammaScope), my options-flow scanner. It's being built in stages. So far it has a **distributed rate limiter** that sits in front of every API request and enforces one shared limit across multiple server instances using Redis.

```mermaid
flowchart LR
    C["Clients<br/>(by API key or IP)"] --> A1["Go API server :8080"]
    C --> A2["Go API server :8081"]
    A1 <-->|"atomic Lua script:<br/>refill + spend 1 token"| R[("Redis<br/>one shared bucket per client")]
    A2 <--> R
    A1 --> OK["Under limit<br/>200 OK"]
    A2 --> NO["Over limit<br/>429 Too Many Requests"]
```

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

## Database

Postgres 17 stores the scanner's output. Each refresh is one row in `scans`, and each ticker in it is one row in `scan_results`.

- **Typed columns** for the fields that get filtered and sorted: ticker, price, % change, pop score, relative volume, halt flag and the AI catalyst tag.
- **A `metrics` JSONB column** for every other indicator (coil, GEX, call wall, options flow...). The scanner can add a new indicator without a database migration.
- **Indexes** cover the two common lookups: the latest scan, and one ticker's history.
- **Constraints** keep the data clean: every result belongs to a real scan, and a ticker appears only once per scan.
- **A named Docker volume** keeps the data when containers are recreated (`docker compose down`). Only `down -v` deletes it.

## Load test

10,000 requests from 50 concurrent goroutines against one instance, with Redis and the API running in Docker Compose on a laptop (`cmd/loadtest`):

| Scenario | Throughput | Allowed / blocked | p50 | p95 | p99 |
|---|---|---|---|---|---|
| 1 client hammering the API | ~27,000 req/s | 5 / 9,995 | 1.3 ms | 2.7 ms | 3.9 ms |
| 2,000 clients, 5 requests each | ~32,000 req/s | 9,998 / 2 | 1.1 ms | 2.3 ms | 3.2 ms |

Every request includes a Redis round trip for the atomic Lua script. The 2 blocked requests in the second run are expected: client `load-0` had just been exhausted by the first run, and Redis still held its partly refilled bucket.

## Project layout

```
limiter/
  bucket.go            token bucket (Allow, lazy refill, mutex)
  bucket_test.go       burst, refill, and 1,000-goroutine concurrency tests
  middleware.go        per-client limiter + net/http middleware
  middleware_test.go   httptest: 429 after the limit, clients isolated
  redis.go             distributed limiter: atomic Lua token bucket in Redis
cmd/loadtest/main.go   concurrent load tester: throughput, status codes, p50/p95/p99 latency
main.go                demo server: burst of 5, then 1 req/sec (-port, -store, -redis flags)
Dockerfile             multi-stage build into a ~10 MB distroless image
compose.yaml           Postgres + Redis (with health checks) + two API instances
db/init.sql            database schema: scans and per-ticker scan results
.env.example           template for the Postgres password (copy to .env)
```

## Run it

Requires Docker. Starts Postgres, Redis and two API instances (ports 8080 and 8081).

First, copy `.env.example` to `.env` and set a password (`.env` is git-ignored):

```
copy .env.example .env
docker compose up -d --build
```

Load test it from another terminal (requires Go 1.22+):

```
go run ./cmd/loadtest -n 10000 -c 50              # one client
go run ./cmd/loadtest -n 10000 -c 50 -keys 2000   # many clients
```

Or run without Docker Compose:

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
- [x] **Stage 2b:** Docker Compose (Redis + multiple instances in one command), load testing
- [ ] **Stage 3:** GammaScope backend
  - [x] Postgres in Docker Compose: schema for scans and per-ticker results, persistent volume
  - [ ] REST endpoints: `POST /scans` (scanner saves a scan), `GET /scans/latest`, ticker history
  - [ ] Connect the Python scanner to the API
  - [ ] API-key auth (the rate limiter already keys on `X-API-Key`)
  - [ ] WebSocket live updates

## Acknowledgments

Thanks to [Christian Fenn](https://github.com/ChristianFenn), whose teaching got me into Go, Docker, Postgres and Redis, and is a big part of why this project exists.
