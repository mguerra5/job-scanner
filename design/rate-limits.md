# Concurrency and rate limits

## What it does

Every HTTP call runs in its own goroutine, and every call goes through `do()` in `fetch.go`, which waits on a per-host limiter before sending.

Three layers:

1. `main.go` starts one goroutine per source and collects results on a channel. Filtering, dedupe and writing happen on the main goroutine, so they need no locks.
2. Inside a fetcher, each extra call gets its own goroutine: detail fetches and iCIMS pages. Workday list pages of date-sorted tenants are fetched one after another, since each page decides whether to read the next; unsorted tenants fetch all pages in parallel. Shared results are guarded by a mutex.
3. `limiter` caps in-flight requests per host (a buffered channel used as a semaphore) and spaces out request starts by reserving the next start time under a mutex.

## Limits

| Hosts | In flight | Gap between starts | Why |
|---|---|---|---|
| `*.myworkdayjobs.com` (all tenants share one) | 3 | 300ms | Workday sits behind one edge; about 300 parallel requests across tenants got HTTP 429 |
| `*.icims.com` | 2 | 500ms | HTML pages, be gentle |
| `boards-api.greenhouse.io` | 4 | 150ms | bursts across many boards got throttled during discovery |
| `apply.workable.com` | 2 | 400ms | returns 429 readily |
| `api.smartrecruiters.com` | 4 | 100ms | |
| `ntfy.sh` | 1 | 500ms | public server, don't burst notifications |
| everything else | 6 per host | none | |

Hosts match by suffix, so all hosts under a rule share one limiter.

## Retries

On a network error, 429 or 5xx, `do()` releases its slot, sleeps (`Retry-After` if under 120 seconds, otherwise 5s, 10s, 15s) and retries up to 3 times. Releasing the slot while sleeping keeps other requests moving.

## Timeouts

- 30 seconds per request (`http.Client`).
- 20 minutes per run (`context.WithTimeout` in `main.go`), raised from 8 because a first run after adding many companies fetches every new job's details once. Steady-state runs take about 2 minutes, mostly reading every page of the unsorted Workday tenants.

## Lesson

Never hold a global slot while waiting on a per-host limiter. A slow host then starves every other host. Per-host limiters alone are enough.
