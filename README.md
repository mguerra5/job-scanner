# job-scanner

Checks company job boards every 15 minutes for new grad mechanical and product design engineering roles in 12 US metros (Bay Area, Chicago, Seattle, Los Angeles, San Diego, Boston, New York, Austin, Denver, Portland, Washington DC and Salt Lake City), pushes new ones to a phone with [ntfy](https://ntfy.sh), and publishes the list to GitHub Pages.

**Live list:** https://mguerra5.github.io/job-scanner/

## Setup

1. Push this repo to a **public** GitHub repo.
2. **Settings → Pages → Source:** GitHub Actions.
3. **Notifications:** install the ntfy app (iOS / Android) and subscribe to a hard-to-guess topic, e.g. `me-jobs-<random-string>`. Anyone who knows the topic can read it, so treat it like a password.
4. **Settings → Secrets and variables → Actions**, add `NTFY_TOPIC`.
5. **Actions → scan → Run workflow.** The first run records existing jobs without notifying. After that it runs every 15 minutes.

The page lives at `https://<user>.github.io/<repo>/`.

## How matching works

A job is kept when it is in one of the metros in `metros.go` and either

- the title is clearly mechanical (Mechanical, Product Design Engineer, Mechatronics, Electromechanical, Enclosure), or
- the title is an engineering role and the description asks for a Mechanical Engineering degree.

It is dropped when

- the title is senior, staff, lead, manager, experienced, specialist, II+ or "Level 2+", an internship or co-op, a trade role, or ECE / software focused (PCB, layout, electrical, firmware, embedded, RF, ASIC, FPGA, semiconductor, software, data, ML…)
- any experience requirement in the description starts at 2 or more years. Spelled-out numbers ("Three (3) years"), "2 or more years" and ranges are understood, and ranges starting below 2 ("0-3 years") are kept
- the description calls the role senior ("As a Senior Mechanical Engineer…") or asks for "extensive", "proven" or "significant" experience or "deep knowledge"
- the location is outside every metro. Each metro has core cities, suburbs that only count with the right state (Aurora, IL vs Aurora, CO), and aliases like "Greater Boston"

Filters are the regexes in `filter.go`, with table tests in `filter_test.go` (`go test ./...`).

## Posting dates

Jobs are sorted newest posting first. Greenhouse, Lever, Ashby and iCIMS give a full timestamp. Workday only gives the day, so when a Workday job is first seen on its posting day, the time it was first seen (within about 15 minutes of posting) is used instead. All dates are stored in UTC.

## Rate limits

Every HTTP call runs in its own goroutine, but each host goes through a limiter in `fetch.go`. All Workday tenants share one limiter (3 in flight, 300ms between starts) because they sit behind the same edge; iCIMS and ntfy are throttled too. 429 and 5xx responses are retried with backoff, honoring `Retry-After`. A source that still fails keeps its last known jobs and shows its error at the bottom of the page.

## Adding companies

Add an entry to `sources.json`:

| ATS | Entry | Find the slug in |
|---|---|---|
| Greenhouse | `{"name": "X", "ats": "greenhouse", "slug": "x"}` | `boards.greenhouse.io/<slug>` |
| Lever | `{"name": "X", "ats": "lever", "slug": "x"}` | `jobs.lever.co/<slug>` |
| Ashby | `{"name": "X", "ats": "ashby", "slug": "x"}` | `jobs.ashbyhq.com/<slug>` |
| Workday | `{"name": "X", "ats": "workday", "host": "x.wd5.myworkdayjobs.com", "tenant": "x", "site": "Careers"}` | `<host>/en-US/<site>` |
| iCIMS | `{"name": "X", "ats": "icims", "host": "careers-x.icims.com"}` | the careers page's job search link |
| SmartRecruiters | `{"name": "X", "ats": "smartrecruiters", "slug": "X"}` | `jobs.smartrecruiters.com/<slug>` |
| Workable | `{"name": "X", "ats": "workable", "slug": "x"}` | `apply.workable.com/<slug>` |
| Recruitee | `{"name": "X", "ats": "recruitee", "slug": "x"}` | `<slug>.recruitee.com` |
| BambooHR | `{"name": "X", "ats": "bamboohr", "slug": "x"}` | `<slug>.bamboohr.com/careers` |
| Breezy | `{"name": "X", "ats": "breezy", "slug": "x"}` | `<slug>.breezy.hr` |

Run `go run .` locally to test. Source health is listed at the bottom of the page.
