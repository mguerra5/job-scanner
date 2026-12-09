# Job sources

## What it does

`sources.json` lists every company board the scanner polls. Each entry names an ATS (applicant tracking system) and how to address the company on it. `fetchSource` in `sources.go` dispatches on `ats` and returns `raw` postings (id, title, locations, url, posted date, description) for `main.go` to filter.

| ATS | Fetcher | Calls per company | Description comes from |
|---|---|---|---|
| Greenhouse | `greenhouse` | 1 (`?content=true`) | list response |
| Lever | `lever` | 1 | list response |
| Ashby | `ashby` | 1 | list response |
| Recruitee | `recruitee` | 1 | list response |
| Workday | `workday` | newest-first pages back to yesterday (usually 1 to 8), then 1 per new candidate and 1 per Workday job on the page | detail call |
| iCIMS | `icims` | 3 keywords × 3 pages of HTML, then 1 per new candidate | JSON-LD on the job page |
| SmartRecruiters | `smartrecruiters` | list pages, then 1 per new candidate | detail call |
| Workable | `workable` | list pages, then 1 per new candidate | detail call |
| BambooHR | `bamboohr` | 1 list, then 1 per new candidate | detail call |
| Breezy | `breezy` | 1 list, then 1 per new candidate | JSON-LD on the job page |

## Design choices

**Per-company feeds only.** None of these systems offers a cross-company search, so coverage is exactly the companies in `sources.json`. Growing coverage means adding entries (see [discovery.md](discovery.md)).

**Two-stage fetching for systems without descriptions in their lists.** `twoStage` in `sources_more.go` (and the same logic inline in `workday` and `icims`) pre-filters each listing on title (`titleExcluded`) and location (`metros`) before fetching details, reuses jobs already in `docs/jobs.json` (`fc.known`), and skips ids in the `rejected` set from state. That keeps steady-state runs cheap: details are fetched once per job, ever.

**Workday walks the newest postings instead of searching.** The CXS endpoint is `POST https://{tenant}.{wdN}.myworkdayjobs.com/wday/cxs/{tenant}/{site}/jobs`. With empty `searchText` it lists newest first, so `workday` pages back until it reaches a posting older than "Posted Yesterday" and filters titles and locations in Go. Yesterday is included so midnight and missed runs leave no gap. Each tenant posts about 10 to 150 jobs over two days, 1 to 8 pages. Workday's `locationsText` can be "N Locations", which forces a detail fetch to learn the real cities.

**Workday jobs already on the page are rechecked every run.** The walk no longer re-lists older postings, so each Workday job in `docs/jobs.json` gets one detail call per run (`fc.prev`). A 404 means the posting is gone and it drops off; any other error keeps it.

A job published with an older start date than yesterday is missed. That was accepted: the goal is catching new postings.

**Workday sites are found, not guessed.** Tenant, `wdN` and site name all vary. Guessing burns requests and triggered a 429 storm once. Find the real URL by searching the web for `site:myworkdayjobs.com "<company>"`, then verify with one request.

**Shure is iCIMS.** Its careers page links to `careers-shure.icims.com`. iCIMS has no JSON API, so `icims` parses `<li class="iCIMS_JobCardItem">` cards from the `in_iframe=1` search page.

**Ashby slugs can contain spaces** ("Merge Labs"), so the URL uses `url.PathEscape`.

**Errors keep old data.** If a source fails, `main.go` keeps that source's jobs from the previous `docs/jobs.json` and records the error in `docs/status.json`, so a flaky board never empties the page.

## Tried and dropped

- **Workday keyword searches** ("mechanical engineer", "product design engineer", "design engineer", 5 pages of 20 each): results come back by relevance, not date, and most tenants had 250 to 530 hits, so new postings past result 100 were never seen.
- **Adzuna API:** the free tier allows about 25 calls, far too few for 15-minute polling.
- **SimplifyJobs New-Grad-Positions list:** its "Hardware" category is almost all chips, electrical and software infrastructure. One mechanical-type role among 3,105 active listings.
- **The Muse API:** blocked by a Cloudflare challenge (HTTP 403) for scripted clients.
- **LinkedIn and Indeed:** block scrapers, and scraping is against their terms.
- **Apple, Google, Tesla, Meta:** custom career sites with no public API.

## Adding a company

Add an entry to `sources.json` (formats are in the top-level README), run the scanner in a scratch copy (see CLAUDE.md) and check `docs/status.json` for errors.
