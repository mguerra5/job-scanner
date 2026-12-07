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
	"regexp"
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
	Posted    string   `json:"posted,omitempty"`
	Tags      []string `json:"tags"`
	Source    string   `json:"source"`
	FirstSeen string   `json:"first_seen"`
}

type State struct {
	Seen     []string `json:"seen"`
	Rejected []string `json:"rejected"`
	AdzunaAt int64    `json:"adzuna_at"`
}

type SourceStatus struct {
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
	rejected := toSet(state.Rejected)
	seen := toSet(state.Seen)
	adzunaDue := now.Unix()-state.AdzunaAt >= 29*60

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	type result struct {
		src  Source
		raws []raw
		err  error
	}
	results := make(chan result)
	var wg sync.WaitGroup
	fc := fetchCtx{known: known, rejected: rejected}
	for _, s := range sources {
		if s.ATS == "adzuna" && !adzunaDue {
			continue
		}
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
		if r.src.ATS == "adzuna" {
			name = "Adzuna"
		}
		if r.err != nil {
			// keep last known jobs so a flaky source doesn't drop listings
			keepOld(name)
			status[name] = SourceStatus{Error: r.err.Error()}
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
				if strings.HasPrefix(j.ID, "wd:") || strings.HasPrefix(j.ID, "icims:") {
					rejected[j.ID] = true
				}
				continue
			}
			company := j.Company
			if company == "" {
				company = r.src.Name
			}
			jobs = append(jobs, Job{ID: j.ID, Company: company, Title: strings.TrimSpace(j.Title),
				Location: joinLocations(j.Locations), Metros: m, URL: j.URL, Posted: j.Posted,
				Tags: tags, Source: name})
			n++
		}
		status[name] = SourceStatus{OK: true, Matches: n}
	}
	if !adzunaDue {
		keepOld("Adzuna")
	} else if status["Adzuna"].OK {
		state.AdzunaAt = now.Unix()
	}

	jobs = dedupe(jobs)
	var fresh []Job
	for i := range jobs {
		if k, ok := known[jobs[i].ID]; ok && k.FirstSeen != "" {
			jobs[i].FirstSeen = k.FirstSeen
		} else {
			jobs[i].FirstSeen = now.Format(time.RFC3339)
		}
		if !seen[jobs[i].ID] {
			seen[jobs[i].ID] = true
			fresh = append(fresh, jobs[i])
		}
	}
	sort.SliceStable(jobs, func(a, b int) bool {
		if jobs[a].FirstSeen != jobs[b].FirstSeen {
			return jobs[a].FirstSeen > jobs[b].FirstSeen
		}
		return jobs[a].Posted > jobs[b].Posted
	})

	if firstRun {
		log.Printf("%d matching jobs, first run so %d recorded without notifying", len(jobs), len(fresh))
	} else {
		log.Printf("%d matching jobs, %d new", len(jobs), len(fresh))
		notify(ctx, fresh)
	}

	state.Seen, state.Rejected = fromSet(seen), fromSet(rejected)
	must(writeJSON(stateFile, state))
	must(writeJSON(jobsFile, map[string]any{"jobs": jobs}))
	must(writeJSON(statusFile, map[string]any{"checked": now.Format(time.RFC3339), "sources": status}))
}

var normRe = regexp.MustCompile(`[^a-z0-9]`)

func norm(s string) string { return normRe.ReplaceAllString(strings.ToLower(s), "") }

// dedupe drops repeated ids and adzuna copies of jobs a direct feed already has
func dedupe(jobs []Job) []Job {
	direct := map[string]bool{}
	for _, j := range jobs {
		if j.Source != "Adzuna" {
			direct[norm(j.Company)+"|"+norm(j.Title)] = true
		}
	}
	ids := map[string]bool{}
	var out []Job
	for _, j := range jobs {
		if ids[j.ID] || (j.Source == "Adzuna" && direct[norm(j.Company)+"|"+norm(j.Title)]) {
			continue
		}
		ids[j.ID] = true
		out = append(out, j)
	}
	return out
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
		send(j.Title+" @ "+j.Company, j.Location+"\n"+strings.Join(j.Tags, " · "), j.URL)
	}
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
