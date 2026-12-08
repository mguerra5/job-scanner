# Role filtering

## Goal

New grad Mechanical Engineering and Product Design Engineering roles, excluding ECE-type work (PCB, firmware, RF and similar). The user wants nothing that asks for 2 or more years of experience, and also no misses, so both overfiltering and underfiltering have been real bugs.

## How `classify` decides (`filter.go`)

1. **Title exclusions** (`titleExcluded`):
   - `levelRe`: senior, staff, lead, manager, II+, "Level 2+", experienced, specialist, intern, co-op, technician, trades, sales. Always excludes.
   - `fieldRe`: software, electrical, PCB, RF, firmware, support, data, ML and similar. Excludes only when the title is not clearly mechanical, so "Mechanical Engineer, RF Systems" stays.
   - `seasonalRe`: "Spring 2027" and similar mark internships and co-ops.
2. **Mechanical fit:** the title is strong (`strongTitleRe`: mechanical, product design engineer, mechatronics, electromechanical, enclosure), or a mechanical discipline plus "engineer" (`familyTitleRe`: thermal, structures, mechanisms, CAE, prototype, fixtures), or any "engineer" title whose description has a degree sentence naming mechanical (`meReqRe`).
3. **Experience:** dropped if any requirement starts at 2+ years (`requiredYears`), the description calls the role senior (`seniorRoleRe`) or asks for extensive or proven experience or deep knowledge (`seniorSignalRe`).
4. **Entry-level titles skip step 3** (`entryTitleRe`: entry level, new grad, early career, rotational, development program, "Engineer I", 2026/2027). Multi-level postings like "Entry Level or Associate" list years only for the higher level.

Tags: "New grad", "ME degree", "Product design".

## Why these choices

- **Highest minimum wins.** The first version used the smallest number of years in a posting, so "1+ years of aerospace experience… typically 2 or more years" passed. Now any requirement starting at 2+ drops the role. Ranges starting below 2 ("0-3 years") stay.
- **Years parsing** handles spelled-out numbers ("Three (3) years"), "2 or more years", ranges and non-ASCII hyphens. "N-year" adjectives ("two-year rotational program") are deliberately not counted.
- **Degree detection is loose on purpose.** Requiring the exact phrase "Mechanical Engineering" missed "BS in Mechanical, Aerospace or related engineering" and dropped real entry-level roles (Caterpillar's rotational program, Boeing's entry-level design role).
- **Senior wording ignores company blurbs.** "Our team combines deep expertise" (Skydio) and "develop deeper expertise" (Zipline, early career) were false positives, so `seniorSignalRe` only matches wording about the candidate.
- **"Structural" is not mechanical** here. "Structural Engineer" roles were civil engineering; "structures" stays.
- **Preferences count as requirements.** "At least 3 years preferred" drops the role. Known trade-off.

## Changing filters

- Add a table case to `filter_test.go` for every real posting that was wrong, then fix the regex.
- Bump `filterVersion` in `main.go`. Workday, iCIMS and the other two-stage sources cache their decisions (`rejected` set and stored jobs); a new version clears that cache so every job is rechecked once.
- Audit before trusting a change: fetch every in-region posting and tally which rule rejected each one. That audit is how the overfiltering above was found.
