# Posting dates

## What it does

Every job carries `posted` (UTC RFC3339) and the page and list are sorted newest posting first. `normalizeDate` in `main.go` parses each source's format.

| Source | Field | Precision |
|---|---|---|
| Greenhouse | `first_published` (falls back to `updated_at`) | exact |
| Lever | `createdAt` (milliseconds) | exact |
| Ashby | `publishedAt` | exact |
| iCIMS, Breezy | JSON-LD `datePosted` on the job page | exact or day |
| SmartRecruiters | `releasedDate` | exact |
| Workable | `published` (always midnight UTC) | day |
| Recruitee | `published_at` / `created_at` ("YYYY-MM-DD HH:MM:SS UTC") | exact |
| BambooHR | `datePosted` | day |
| Workday | detail `startDate` | day |

## Design choices

- **Normalize to UTC before sorting.** Raw values mix offsets ("-05:00", "Z") and formats, so comparing them as strings sorted wrong.
- **Day-only dates are flagged** (`posted_date_only`), including timestamps of exactly midnight UTC, which are day-only dates in disguise. The page shows them as a date with no time.
- **First seen beats a bare day.** When a day-only job is first seen on its posting day, `posted` becomes the first-seen time. The scanner runs every 15 minutes, so that's within about 15 minutes of the real posting, which keeps same-day jobs in a sensible order.
- **No date at all** falls back to the first-seen time.
- No HTML scraping was needed for dates; every source exposes one.
