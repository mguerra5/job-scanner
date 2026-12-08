# Notifications

## What it does

`notify` in `main.go` posts new jobs to ntfy.sh, a free push service with a phone app and no account. The topic name comes from the `NTFY_TOPIC` repo secret.

- 5 or fewer new jobs: one push each, titled "Title @ Company", body with location, posted date and tags, tapping opens the job.
- More than 5: one summary push listing up to 15, tapping opens the page (`PAGE_URL`).

## Design choices

- **The topic is a secret.** Anyone who knows an ntfy topic can read it, so it lives only in the repo secret and on the phone. Never put it in code, docs or commit messages; this repo is public.
- **First run seeds silently.** With no `state/seen.json`, every current job is recorded without notifying, so subscribing doesn't start with a flood.
- **Only jobs posted in the last 7 days notify.** Adding companies or loosening a filter makes old postings newly match; they go on the page without a ping. The ping is for fresh openings.
- **Notify once per job id.** `state/seen.json` keeps every id ever matched, so a job that disappears and comes back doesn't re-notify. Reposts with a new id do notify; there is no cross-id dedupe yet.
- **Recall over precision for pings** was the original goal; experience filtering was later tightened at the user's request (see [filtering.md](filtering.md)).
- ntfy requests go through the limiter (1 at a time, 500ms apart).
