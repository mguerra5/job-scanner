// Command job-scanner polls job boards for new grad mechanical and product design roles,
// pushes new matches to ntfy and writes docs/jobs.json for the GitHub Pages site.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	sourcesFile = "sources.json"
	stateFile   = "state/seen.json"
	jobsFile    = "docs/jobs.json"
	statusFile  = "docs/status.json"
)

type Job struct {
	ID        string   `json:"id"`
	Company   string   `json:"company"`
	Title     string   `json:"title"`
	Location  string   `json:"location"`
	Metros    []string `json:"metros"`
	URL       string   `json:"url"`
	Posted    string   `json:"posted"`
	DateOnly  bool     `json:"posted_date_only,omitempty"`
	Tags      []string `json:"tags"`
	Source    string   `json:"source"`
	FirstSeen string   `json:"first_seen"`
}

type State struct {
	Seen          []string `json:"seen"`
	Rejected      []string `json:"rejected"`
	FilterVersion int      `json:"filter_version"`
}

type SourceStatus struct {
	ATS     string `json:"ats"`
	OK      bool   `json:"ok"`
	Matches int    `json:"matches"`
	Error   string `json:"error,omitempty"`
}

func main() {
	log.SetFlags(0)
	now := time.Now().UTC()

	var sources []Source
	must(readJSON(sourcesFile, &sources))
	var state State
	firstRun := readJSON(stateFile, &state) != nil
	var old struct{ Jobs []Job }
	_ = readJSON(jobsFile, &old)

	known := map[string]Job{}
	for _, j := range old.Jobs {
		known[j.ID] = j
	}
	// bump filterVersion whenever classify or metros change so cached decisions get redone
	const filterVersion = 7
	rejected := toSet(state.Rejected)
	cached := known
	if state.FilterVersion != filterVersion {
		rejected, cached = map[string]bool{}, map[string]Job{}
		state.FilterVersion = filterVersion
	}
	seen := toSet(state.Seen)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	type result struct {
		src  Source
		raws []raw
		err  error
	}
	results := make(chan result)
	var wg sync.WaitGroup
	fc := fetchCtx{known: cached, prev: known, rejected: rejected}
	for _, s := range sources {
		wg.Add(1)
		go func(s Source) {
			defer wg.Done()
			raws, err := fetchSource(ctx, s, fc)
			results <- result{s, raws, err}
		}(s)
	}
	go func() { wg.Wait(); close(results) }()

	var jobs []Job
	status := map[string]SourceStatus{}
	keepOld := func(source string) {
		for _, j := range old.Jobs {
			if j.Source == source {
				jobs = append(jobs, j)
			}
		}
	}
	for r := range results {
		name := r.src.Name
		if r.err != nil {
			// keep last known jobs so a flaky source doesn't drop listings
			keepOld(name)
			status[name] = SourceStatus{ATS: r.src.ATS, Error: r.err.Error()}
			log.Printf("[warn] %s: %v", name, r.err)
			continue
		}
		n := 0
		for _, j := range r.raws {
			m := metros(j.Locations)
			tags, ok := j.Tags, true
			if !j.Cached {
				tags, ok = classify(j.Title, j.Desc)
			}
			if len(m) == 0 || !ok {
				// two stage sources remember rejections so their details aren't fetched again
				if !strings.HasPrefix(j.ID, "gh:") && !strings.HasPrefix(j.ID, "lever:") && !strings.HasPrefix(j.ID, "ashby:") && !strings.HasPrefix(j.ID, "rc:") {
					rejected[j.ID] = true
				}
				continue
			}
			posted, dateOnly := normalizeDate(j.Posted)
			jobs = append(jobs, Job{ID: j.ID, Company: r.src.Name, Title: strings.TrimSpace(j.Title),
				Location: joinLocations(j.Locations), Metros: m, URL: j.URL, Posted: posted, DateOnly: dateOnly,
				Tags: tags, Source: name})
			n++
		}
		status[name] = SourceStatus{ATS: r.src.ATS, OK: true, Matches: n}
	}
	jobs = dedupe(jobs)
	var fresh []Job
	for i := range jobs {
		if k, ok := known[jobs[i].ID]; ok && k.FirstSeen != "" {
			jobs[i].FirstSeen = k.FirstSeen
		} else {
			jobs[i].FirstSeen = now.Format(time.RFC3339)
		}
		// no date, or only a day that matches our first sighting, first sighting is the closer estimate
		if jobs[i].Posted == "" || (jobs[i].DateOnly && jobs[i].Posted[:10] == jobs[i].FirstSeen[:10]) {
			jobs[i].Posted = jobs[i].FirstSeen
		}
		if !seen[jobs[i].ID] {
			seen[jobs[i].ID] = true
			fresh = append(fresh, jobs[i])
		}
	}
	// newest posting first, all dates are utc rfc3339 so strings compare in time order
	sort.SliceStable(jobs, func(a, b int) bool {
		if jobs[a].Posted != jobs[b].Posted {
			return jobs[a].Posted > jobs[b].Posted
		}
		return jobs[a].FirstSeen > jobs[b].FirstSeen
	})

	if firstRun {
		log.Printf("%d matching jobs, first run so %d recorded without notifying", len(jobs), len(fresh))
	} else {
		// older postings that only now match, from a new source or filter change, go on the page without a ping
		var recent []Job
		for _, j := range fresh {
			if p, err := time.Parse(time.RFC3339, j.Posted); err == nil && now.Sub(p) <= 7*24*time.Hour {
				recent = append(recent, j)
			}
		}
		log.Printf("%d matching jobs, %d new, %d posted in the last week", len(jobs), len(fresh), len(recent))
		notify(ctx, recent)
	}

	state.Seen, state.Rejected = fromSet(seen), fromSet(rejected)
	must(writeJSON(stateFile, state))
	must(writeJSON(jobsFile, map[string]any{"jobs": jobs}))
	must(writeJSON(statusFile, map[string]any{"checked": now.Format(time.RFC3339), "sources": status}))
}

func dedupe(jobs []Job) []Job {
	ids := map[string]bool{}
	var out []Job
	for _, j := range jobs {
		if !ids[j.ID] {
			ids[j.ID] = true
			out = append(out, j)
		}
	}
	return out
}

var dateLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999Z0700", "2006-01-02T15:04:05", "2006-01-02"}

// normalizeDate turns any source date into utc rfc3339, dateOnly marks sources that only give a day
func normalizeDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			// a timestamp of exactly midnight utc is a day only date in disguise
			midnight := t.UTC().Equal(t.UTC().Truncate(24 * time.Hour))
			return t.UTC().Format(time.RFC3339), layout == "2006-01-02" || midnight
		}
	}
	return "", false
}

func notify(ctx context.Context, fresh []Job) {
	topic := os.Getenv("NTFY_TOPIC")
	if topic == "" || len(fresh) == 0 {
		return
	}
	send := func(title, body, click string) {
		_, err := do(ctx, "POST", "https://ntfy.sh/"+topic, []byte(body), map[string]string{
			"Title": title, "Click": click, "Tags": "briefcase", "Content-Type": "text/plain"})
		if err != nil {
			log.Printf("[warn] ntfy: %v", err)
		}
	}
	if len(fresh) > 5 {
		var lines []string
		for i, j := range fresh {
			if i == 15 {
				lines = append(lines, fmt.Sprintf("…and %d more", len(fresh)-15))
				break
			}
			lines = append(lines, "• "+j.Title+" @ "+j.Company)
		}
		send(fmt.Sprintf("%d new jobs", len(fresh)), strings.Join(lines, "\n"), os.Getenv("PAGE_URL"))
		return
	}
	for _, j := range fresh {
		body := j.Location + "\nPosted " + postedLabel(j)
		if len(j.Tags) > 0 {
			body += "\n" + strings.Join(j.Tags, " · ")
		}
		send(j.Title+" @ "+j.Company, body, j.URL)
	}
}

func postedLabel(j Job) string {
	t, err := time.Parse(time.RFC3339, j.Posted)
	if err != nil {
		return "unknown"
	}
	if j.DateOnly {
		return t.Format("Jan 2")
	}
	return t.In(time.FixedZone("CT", -6*3600)).Format("Jan 2, 3:04 PM") + " CT"
}

func joinLocations(locs []string) string {
	seen := map[string]bool{}
	var out []string
	for _, l := range locs {
		l = strings.TrimSpace(l)
		if l != "" && !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	s := strings.Join(out, "; ")
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

func toSet(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, s := range list {
		m[s] = true
	}
	return m
}

func fromSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for s := range m {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// writeJSON writes via a temp file so a crash never leaves half a file
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
