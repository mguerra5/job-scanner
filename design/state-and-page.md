# State files and the web page

## Files

| File | Committed | Contents |
|---|---|---|
| `state/seen.json` | yes, by the bot | every job id ever matched (`seen`), two-stage ids rejected by the filter (`rejected`), `filter_version` |
| `docs/jobs.json` | yes, by the bot | current matching jobs, the page's data and the cache for two-stage sources |
| `docs/status.json` | no (gitignored) | last check time and per-source job system, match count or error, deployed to Pages only |
| `docs/index.html` | yes | the page |

Writes go through a temp file and rename (`writeJSON`), so a crash never leaves half a file.

## Design choices

- **`status.json` is deployed, not committed.** Its timestamp changes every run; committing it would add a commit every 15 minutes. The workflow uploads `docs/` as the Pages artifact on every run and commits only `jobs.json` and `seen.json` when they change.
- **`filter_version` invalidates caches.** When it differs from the constant in `main.go`, the `rejected` set and cached two-stage jobs are ignored for one run.
- **Static page, no backend.** `index.html` fetches `jobs.json` and `status.json`. Region chips are built from the jobs present (with counts, in the `METROS` order), plus search, a "New" badge on jobs found in the last 24 hours that haven't been opened, a dimmed "Visited" state on jobs whose link was clicked (browser localStorage), posted dates, and a collapsible "Companies we scan" grid at the bottom (every source with its job system and current match count, failing boards outlined in red with the error on hover, and a filter box).
- **New lasts 24 hours or until opened.** It used to mean "found since your last visit", but every page load reset that, so a quick reload cleared the badge on jobs never looked at.
- **Visited jobs use localStorage, not cookies.** A cookie caps at about 4KB (roughly 100 job ids) and rides along on every request; localStorage has neither problem. Ids are pruned to the current `jobs.json` on each load so the list stays small. Visited jobs stay in the list, dimmed, and lose the "New" badge, unless the remembered "Hide visited" checkbox is on.
- **No personal information on the page or in the repo.** The page is public.
- **Experience filtering lives in the scanner, not the page.** The user asked for 2+ year roles to be removed entirely rather than hidden with a checkbox.
