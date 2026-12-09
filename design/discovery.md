# Discovering companies

## What was done

The current `sources.json` came from a one-off discovery scan, December 2026:

1. Merged public lists of ATS boards: [storesignalhq/ats-job-boards](https://github.com/storesignalhq/ats-job-boards) (`boards.csv`, about 31k rows), [signalfeed/jobs](https://github.com/signalfeed/jobs) (`ats-companies.csv`) and [datakit457/ats-company-slugs](https://github.com/datakit457/ats-company-slugs).
2. Kept Greenhouse, Lever, Ashby, SmartRecruiters, Workable, Recruitee, BambooHR and Breezy (about 24,800 boards). Personio and Teamtailor were skipped as mostly European.
3. Fetched each board's job list once (titles and locations only) and counted roles that are mechanical by title (any level) and inside a metro, plus how many of those also pass the entry-level title rules.
4. Found 324 companies with such roles. The user kept those whose roles are mostly in the Bay Area or Chicago, plus the original hand-picked sources, giving 188 sources.

Workday is not in those lists. Workday sites were found by web searches like `site:myworkdayjobs.com "mechanical engineer" "early career" Seattle`, then verified one at a time with 2.5 seconds between requests.

## Workday additions, December 2026

After the Workday fetcher moved to reading recent postings, 23 large hardware employers were added: Northrop Grumman, RTX, Johnson & Johnson, Medtronic, NVIDIA, BD, Dexcom, Leidos, Blue Origin, KLA, Edwards Lifesciences, Sierra Space, GE Aerospace, Illumina, ResMed and Boston Dynamics, plus audio companies (audio is a strong plus for the user): Bose, Sony, Sonos, Logitech, Cochlear, GN Hearing and PlayStation (Greenhouse). Sites were found by web search and verified one at a time, 3 to 4 seconds apart, through the scanner's own client; plain curl and Python get 429 bot pages from Workday.

## Design choices

- **Count mechanical roles at any level** when discovering, so a company that hires seniors now and new grads later is still found.
- **Staffing agencies are dropped** (name patterns like "recruit", "staffing", "talent"), because they repost other companies' jobs.
- **Primary metro** for grouping is the metro with the most of a company's mechanical roles.

## Lessons

- **Give every system its own limiter.** A single global pool of 24 request slots stalled when Workable's 429 backoffs held every slot. See [rate-limits.md](rate-limits.md).
- **Greenhouse throttles bursts.** The first pass returned 3,565 Greenhouse errors, but 24 of 25 sampled boards worked when retried slowly. A gentle rescan (4 in flight, 150ms apart) was started and stopped partway, so many Greenhouse boards were never really checked.
- **Workable** mostly returned 429s even at 2 in flight; it was excluded from the rerun.
- **Save results as they're found** (one JSON line per hit) so a stopped run loses nothing.

## Not finished

- The full Greenhouse rescan and the Workable scan.
- Applied Materials and Intel (Workday, but their listings aren't date ordered; see [sources.md](sources.md)). Harman (site returned no postings), Dolby, Knowles, Meyer Sound and Sonova/Advanced Bionics (not on a supported system or not found).
- The discovery tool lived in a scratch folder and is not in the repo. To redo it, rebuild it from this description: reuse `fetch.go`, `filter.go` and `metros.go`, add one list fetcher per ATS, and write hits incrementally.
