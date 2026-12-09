# job-scanner

A Go program that polls company job boards for new grad mechanical and product design engineering roles in 12 US metros, pushes new ones to a phone through ntfy, and publishes the list to GitHub Pages. It runs on GitHub Actions in a public repo.

- Live page: https://mguerra5.github.io/job-scanner/
- Repo: https://github.com/mguerra5/job-scanner

## Before changing a feature

Read its design note in `design/` first. Each one explains why the code works the way it does and what was already tried and dropped.

| Feature | Note |
|---|---|
| Job sources, ATS fetchers, `sources.json` | `design/sources.md` |
| Finding new companies | `design/discovery.md` |
| Goroutines, rate limits, retries | `design/rate-limits.md` |
| Which roles count | `design/filtering.md` |
| Metros and location parsing | `design/locations.md` |
| Posting dates | `design/dates.md` |
| ntfy notifications | `design/notifications.md` |
| State files and the page | `design/state-and-page.md` |
| Actions schedule | `design/scheduling.md` |

When a change alters a design choice, update its note in the same commit.

## Layout

| Path | What |
|---|---|
| `main.go` | run loop: fan out sources, filter, dedupe, notify, write state |
| `fetch.go` | HTTP client, per-host limiters, retries |
| `sources.go` | Greenhouse, Lever, Ashby, Workday, iCIMS fetchers |
| `sources_more.go` | SmartRecruiters, Workable, Recruitee, BambooHR, Breezy, and the shared two-stage helper |
| `filter.go` | role rules (`classify`) |
| `metros.go` | metro and location matching |
| `filter_test.go` | table tests for roles and locations |
| `sources_test.go` | Workday sort-order check |
| `sources.json` | companies to poll |
| `docs/` | the Pages site (`index.html`, bot-written `jobs.json`); everything here is public |
| `state/seen.json` | bot-written state |
| `design/` | feature design notes |

## Commands

```sh
go vet ./... && go test ./...
```

**Never run the scanner in the repo itself.** A local run rewrites `state/seen.json` and `docs/jobs.json`, marking jobs as seen so the live run never notifies for them. Test in a scratch copy:

```sh
S=$(mktemp -d) && cp -R *.go go.mod sources.json docs state "$S"/ && (cd "$S" && go run .)
```

Then check `$S/docs/status.json` for source errors and `$S/docs/jobs.json` for results. Run `git pull` first so the copy has the bot's latest state.

Trigger a live run with `gh workflow run scan.yml -R mguerra5/job-scanner` and watch it with `gh run watch`.

## Working rules

- **Never commit or push until the user has reviewed and said to.** Show what changed and ask.
- Ask before design choices that change behavior the user sees (which roles count, regions, notifications).
- Code comments are rare and short, plain lowercase phrases with no ending punctuation.
- Standard library only so far; small dependencies are allowed if they clearly simplify code.

## Privacy

The repo and page are public.

- No personal names, contact details or other identifying information about the person this is for, in code, docs, commit messages or the page.
- The ntfy topic is a secret (`NTFY_TOPIC` repo secret). Never write it into any file or commit.

## Gotchas

- **Bump `filterVersion` in `main.go`** whenever `filter.go` or `metros.go` changes behavior, or cached Workday and two-stage decisions keep the old result.
- **Workday rate-limits bursts.** All tenants share one limiter. Don't probe many Workday URLs in parallel; find real site URLs by web search and verify one at a time with a few seconds between requests.
- **Add a test case for every real posting or location the filters got wrong** before fixing the regex.
- **Overfiltering is as real as underfiltering.** When tightening a rule, audit what it rejects across all in-region postings.
- **GitHub's cron barely fires** in this repo; see `design/scheduling.md`.
- `docs/status.json` is deployed but gitignored on purpose.
