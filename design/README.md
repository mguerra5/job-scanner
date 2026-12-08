# Design notes

One file per feature: what it does, why it works that way, and what was tried and dropped. Read the one for the feature you're changing before touching its code.

| Feature | File | Code |
|---|---|---|
| Job sources and ATS fetchers | [sources.md](sources.md) | `sources.go`, `sources_more.go`, `sources.json` |
| Finding new companies | [discovery.md](discovery.md) | not in the repo, see the doc |
| Concurrency and rate limits | [rate-limits.md](rate-limits.md) | `fetch.go` |
| Role filtering | [filtering.md](filtering.md) | `filter.go`, `filter_test.go` |
| Locations and metros | [locations.md](locations.md) | `metros.go`, `filter_test.go` |
| Posting dates | [dates.md](dates.md) | `main.go` (`normalizeDate`) |
| Notifications | [notifications.md](notifications.md) | `main.go` (`notify`) |
| State files and the web page | [state-and-page.md](state-and-page.md) | `main.go`, `docs/index.html` |
| Scheduling | [scheduling.md](scheduling.md) | `.github/workflows/scan.yml` |
