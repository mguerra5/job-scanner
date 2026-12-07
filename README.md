# job-scanner

Checks company job boards every 15 minutes for new grad mechanical and product design engineering roles in the Bay Area, Illinois and Michigan, pushes new ones to a phone with [ntfy](https://ntfy.sh), and publishes the list to GitHub Pages.

## Setup

1. Push this repo to a **public** GitHub repo.
2. **Settings → Pages → Source:** GitHub Actions.
3. **Notifications:** install the ntfy app (iOS / Android) and subscribe to a hard-to-guess topic, e.g. `me-jobs-<random-string>`. Anyone who knows the topic can read it, so treat it like a password.
4. **Adzuna:** register at <https://developer.adzuna.com> to get an app ID and key.
5. **Settings → Secrets and variables → Actions**, add:
   - `NTFY_TOPIC`
   - `ADZUNA_APP_ID`
   - `ADZUNA_APP_KEY`
6. **Actions → scan → Run workflow.** The first run records existing jobs without notifying. After that it runs every 15 minutes.

The page lives at `https://<user>.github.io/<repo>/`.

## How matching works

A job is kept when it is in the Bay Area, Illinois or Michigan and either

- the title is clearly mechanical (Mechanical, Product Design Engineer, Mechatronics, Electromechanical, Enclosure), or
- the title is an engineering role and the description asks for a Mechanical Engineering degree.

It is dropped when the title is senior / staff / lead / manager / II+, an internship or co-op, or ECE / software focused (PCB, layout, electrical, firmware, embedded, RF, ASIC, FPGA, software, data, ML…), or when the description requires 5+ years of experience. Matching favors recall: roles asking for 3–4 years are kept, notified and tagged `Stretch`, and roles asking for 2 are tagged `2 yrs exp`.

Filters are the regexes in `filter.go`, with table tests in `filter_test.go` (`go test ./...`).

## Rate limits

Every HTTP call runs in its own goroutine, but each host goes through a limiter in `fetch.go`. All Workday tenants share one limiter (3 in flight, 300ms between starts) because they sit behind the same edge; iCIMS, Adzuna and ntfy are throttled too. 429 and 5xx responses are retried with backoff, honoring `Retry-After`. A source that still fails keeps its last known jobs and shows its error at the bottom of the page.

## Adding companies

Add an entry to `sources.json`:

| ATS | Entry | Find the slug in |
|---|---|---|
| Greenhouse | `{"name": "X", "ats": "greenhouse", "slug": "x"}` | `boards.greenhouse.io/<slug>` |
| Lever | `{"name": "X", "ats": "lever", "slug": "x"}` | `jobs.lever.co/<slug>` |
| Ashby | `{"name": "X", "ats": "ashby", "slug": "x"}` | `jobs.ashbyhq.com/<slug>` |
| Workday | `{"name": "X", "ats": "workday", "host": "x.wd5.myworkdayjobs.com", "tenant": "x", "site": "Careers"}` | `<host>/en-US/<site>` |
| iCIMS | `{"name": "X", "ats": "icims", "host": "careers-x.icims.com"}` | the careers page's job search link |

Run `go run .` locally to test. Source health is listed at the bottom of the page.
