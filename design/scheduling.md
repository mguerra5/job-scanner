# Scheduling

## What it does

`.github/workflows/scan.yml` runs on a cron (`7,22,37,52 * * * *`, UTC) and on `workflow_dispatch`. One job builds and runs the Go scanner (`go run .`), commits `docs/jobs.json` and `state/seen.json` if they changed, and deploys `docs/` to GitHub Pages with `actions/deploy-pages`. A `concurrency` group makes overlapping runs queue instead of racing on state.

## GitHub's scheduler is unreliable here

- In the new repo the schedule never fired for more than a day while manual runs worked; this is a known GitHub issue for new repositories.
- Changing the cron line re-registers it. It was moved off `*/15` to minutes 7/22/37/52, since GitHub delays and drops the most runs at the top of the hour.
- After that it fired, but only about twice a day, hours late.
- The interval is not the problem: the minimum is 5 minutes and 15 is within limits.

## The fix: an external trigger

cron-job.org (free) calls GitHub's API every 15 minutes:

- `POST https://api.github.com/repos/mguerra5/job-scanner/actions/workflows/scan.yml/dispatches`
- Body `{"ref":"main"}`, headers `Authorization: Bearer <token>`, `Accept: application/vnd.github+json`, `X-GitHub-Api-Version: 2022-11-28`, `User-Agent`.
- The token is a fine-grained personal access token limited to this repo with Actions read and write. It expires within a year and must be renewed.

Keep the GitHub cron as a backup. Overlapping runs just queue.

## Other notes

- Public repo, so Actions minutes are free.
- Scheduled workflows in public repos are disabled after 60 days without repo activity; the bot's "Update jobs" commits keep it active.
- The "Restore cache failed… go.sum" warning is harmless: the module has no dependencies.
- The actions use Node 20 and GitHub forces Node 24; harmless for now.
