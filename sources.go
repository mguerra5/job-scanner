package main

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Source struct {
	Name   string `json:"name"`
	ATS    string `json:"ats"`
	Slug   string `json:"slug,omitempty"`
	Host   string `json:"host,omitempty"`
	Tenant string `json:"tenant,omitempty"`
	Site   string `json:"site,omitempty"`
}

// raw is a posting before filtering, tags is set when it comes from cache already classified
type raw struct {
	ID, Title, Company, URL, Posted, Desc string
	Locations                             []string
	Tags                                  []string
	Cached                                bool
}

type fetchCtx struct {
	known    map[string]Job
	rejected map[string]bool
}

func fetchSource(ctx context.Context, s Source, fc fetchCtx) ([]raw, error) {
	switch s.ATS {
	case "greenhouse":
		return greenhouse(ctx, s)
	case "lever":
		return lever(ctx, s)
	case "ashby":
		return ashby(ctx, s)
	case "workday":
		return workday(ctx, s, fc)
	case "icims":
		return icims(ctx, s, fc)
	case "adzuna":
		return adzuna(ctx)
	}
	return nil, fmt.Errorf("unknown ats %q", s.ATS)
}

func greenhouse(ctx context.Context, s Source) ([]raw, error) {
	var d struct {
		Jobs []struct {
			ID             int64                             `json:"id"`
			Title          string                            `json:"title"`
			AbsoluteURL    string                            `json:"absolute_url"`
			FirstPublished string                            `json:"first_published"`
			UpdatedAt      string                            `json:"updated_at"`
			Content        string                            `json:"content"`
			Location       struct{ Name string }             `json:"location"`
			Offices        []struct{ Name, Location string } `json:"offices"`
		} `json:"jobs"`
	}
	if err := getJSON(ctx, "https://boards-api.greenhouse.io/v1/boards/"+s.Slug+"/jobs?content=true", &d); err != nil {
		return nil, err
	}
	var out []raw
	for _, j := range d.Jobs {
		locs := []string{j.Location.Name}
		for _, o := range j.Offices {
			locs = append(locs, o.Location, o.Name)
		}
		posted := j.FirstPublished
		if posted == "" {
			posted = j.UpdatedAt
		}
		out = append(out, raw{ID: fmt.Sprintf("gh:%s:%d", s.Slug, j.ID), Title: j.Title, Locations: locs,
			URL: j.AbsoluteURL, Posted: posted, Desc: plain(j.Content)})
	}
	return out, nil
}

func lever(ctx context.Context, s Source) ([]raw, error) {
	var d []struct {
		ID               string                           `json:"id"`
		Text             string                           `json:"text"`
		HostedURL        string                           `json:"hostedUrl"`
		CreatedAt        int64                            `json:"createdAt"`
		DescriptionPlain string                           `json:"descriptionPlain"`
		AdditionalPlain  string                           `json:"additionalPlain"`
		Lists            []struct{ Text, Content string } `json:"lists"`
		Categories       struct {
			Commitment   string   `json:"commitment"`
			Location     string   `json:"location"`
			AllLocations []string `json:"allLocations"`
		} `json:"categories"`
	}
	if err := getJSON(ctx, "https://api.lever.co/v0/postings/"+s.Slug+"?mode=json", &d); err != nil {
		return nil, err
	}
	var out []raw
	for _, j := range d {
		if strings.Contains(strings.ToLower(j.Categories.Commitment), "intern") {
			continue
		}
		desc := []string{j.DescriptionPlain, j.AdditionalPlain}
		for _, l := range j.Lists {
			desc = append(desc, l.Text, plain(l.Content))
		}
		out = append(out, raw{ID: "lever:" + s.Slug + ":" + j.ID, Title: j.Text,
			Locations: append([]string{j.Categories.Location}, j.Categories.AllLocations...),
			URL:       j.HostedURL, Posted: time.UnixMilli(j.CreatedAt).UTC().Format(time.RFC3339),
			Desc: strings.Join(desc, "\n")})
	}
	return out, nil
}

func ashby(ctx context.Context, s Source) ([]raw, error) {
	var d struct {
		Jobs []struct {
			ID                 string                      `json:"id"`
			Title              string                      `json:"title"`
			Location           string                      `json:"location"`
			SecondaryLocations []struct{ Location string } `json:"secondaryLocations"`
			JobURL             string                      `json:"jobUrl"`
			PublishedAt        string                      `json:"publishedAt"`
			DescriptionPlain   string                      `json:"descriptionPlain"`
			EmploymentType     string                      `json:"employmentType"`
			IsListed           *bool                       `json:"isListed"`
		} `json:"jobs"`
	}
	if err := getJSON(ctx, "https://api.ashbyhq.com/posting-api/job-board/"+s.Slug, &d); err != nil {
		return nil, err
	}
	var out []raw
	for _, j := range d.Jobs {
		if (j.IsListed != nil && !*j.IsListed) || j.EmploymentType == "Intern" {
			continue
		}
		locs := []string{j.Location}
		for _, l := range j.SecondaryLocations {
			locs = append(locs, l.Location)
		}
		out = append(out, raw{ID: "ashby:" + s.Slug + ":" + j.ID, Title: j.Title, Locations: locs,
			URL: j.JobURL, Posted: j.PublishedAt, Desc: j.DescriptionPlain})
	}
	return out, nil
}

// workday searches server side, then fetches details only for unseen candidates
func workday(ctx context.Context, s Source, fc fetchCtx) ([]raw, error) {
	base := fmt.Sprintf("https://%s/wday/cxs/%s/%s", s.Host, s.Tenant, s.Site)
	type posting struct {
		Title         string `json:"title"`
		ExternalPath  string `json:"externalPath"`
		LocationsText string `json:"locationsText"`
	}
	type page struct {
		Total       int       `json:"total"`
		JobPostings []posting `json:"jobPostings"`
	}
	const pageSize, maxPages = 20, 5
	var (
		mu       sync.Mutex
		postings = map[string]posting{}
		firstErr error
		wg       sync.WaitGroup
	)
	search := func(q string, offset int) (page, error) {
		var p page
		err := postJSON(ctx, base+"/jobs", map[string]any{"appliedFacets": map[string]any{}, "limit": pageSize, "offset": offset, "searchText": q}, &p)
		return p, err
	}
	collect := func(p page, err error) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		for _, j := range p.JobPostings {
			postings[j.ExternalPath] = j
		}
	}
	for _, q := range []string{"mechanical engineer", "product design engineer", "design engineer"} {
		wg.Add(1)
		go func(q string) {
			defer wg.Done()
			first, err := search(q, 0)
			collect(first, err)
			if err != nil {
				return
			}
			var pw sync.WaitGroup
			for off := pageSize; off < first.Total && off < pageSize*maxPages; off += pageSize {
				pw.Add(1)
				go func(off int) {
					defer pw.Done()
					collect(search(q, off))
				}(off)
			}
			pw.Wait()
		}(q)
	}
	wg.Wait()
	if len(postings) == 0 && firstErr != nil {
		return nil, firstErr
	}

	var out []raw
	for path, p := range postings {
		id := fmt.Sprintf("wd:%s:%s", s.Tenant, path[strings.LastIndex(path, "_")+1:])
		loc := p.LocationsText
		if fc.rejected[id] || excludeRe.MatchString(p.Title) || (!strings.Contains(loc, "Locations") && len(metros([]string{loc})) == 0) {
			continue
		}
		if k, ok := fc.known[id]; ok {
			mu.Lock()
			out = append(out, raw{ID: id, Title: k.Title, Locations: strings.Split(k.Location, "; "), URL: k.URL, Posted: k.Posted, Tags: k.Tags, Cached: true})
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(id, path string) {
			defer wg.Done()
			var d struct {
				Info struct {
					Title               string   `json:"title"`
					Location            string   `json:"location"`
					AdditionalLocations []string `json:"additionalLocations"`
					JobDescription      string   `json:"jobDescription"`
					StartDate           string   `json:"startDate"`
					ExternalURL         string   `json:"externalUrl"`
				} `json:"jobPostingInfo"`
			}
			if err := getJSON(ctx, base+path, &d); err != nil {
				return
			}
			u := d.Info.ExternalURL
			if u == "" {
				u = fmt.Sprintf("https://%s/en-US/%s%s", s.Host, s.Site, path)
			}
			mu.Lock()
			out = append(out, raw{ID: id, Title: d.Info.Title, Locations: append([]string{d.Info.Location}, d.Info.AdditionalLocations...),
				URL: u, Posted: d.Info.StartDate, Desc: plain(d.Info.JobDescription)})
			mu.Unlock()
		}(id, path)
	}
	wg.Wait()
	return out, nil
}

var (
	icimsCardRe  = regexp.MustCompile(`(?s)<li class="iCIMS_JobCardItem">(.*?)</li>`)
	icimsLinkRe  = regexp.MustCompile(`href="(https://[^"]+/jobs/(\d+)/[^"]*/job)[^"]*"`)
	icimsTitleRe = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	icimsLocRe   = regexp.MustCompile(`(?s)Job Locations</span>.*?<dd class="iCIMS_JobHeaderData"><span\s*>(.*?)</span>`)
	ldDescRe     = regexp.MustCompile(`(?s)"description"\s*:\s*"((?:[^"\\]|\\.)*)"`)
	ldPostedRe   = regexp.MustCompile(`"datePosted"\s*:\s*"([^"]+)"`)
)

// icims has no json api, so parse the iframe search page and the detail page's json-ld
func icims(ctx context.Context, s Source, fc fetchCtx) ([]raw, error) {
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		cards = map[string][3]string{} // id -> url, title, location
		errs  []error
	)
	for _, q := range []string{"engineer", "mechanical", "product design"} {
		for pr := 0; pr < 3; pr++ {
			wg.Add(1)
			go func(q string, pr int) {
				defer wg.Done()
				u := fmt.Sprintf("https://%s/jobs/search?ss=1&in_iframe=1&pr=%d&searchKeyword=%s", s.Host, pr, url.QueryEscape(q))
				body, err := do(ctx, "GET", u, nil, nil)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					errs = append(errs, err)
					return
				}
				for _, c := range icimsCardRe.FindAllStringSubmatch(string(body), -1) {
					l, t := icimsLinkRe.FindStringSubmatch(c[1]), icimsTitleRe.FindStringSubmatch(c[1])
					if l == nil || t == nil {
						continue
					}
					loc := ""
					if m := icimsLocRe.FindStringSubmatch(c[1]); m != nil {
						loc = strings.TrimSpace(html.UnescapeString(m[1]))
					}
					cards[l[2]] = [3]string{l[1], strings.TrimSpace(html.UnescapeString(t[1])), loc}
				}
			}(q, pr)
		}
	}
	wg.Wait()
	if len(cards) == 0 && len(errs) > 0 {
		return nil, errs[0]
	}

	var out []raw
	for jid, c := range cards {
		id := "icims:" + s.Host + ":" + jid
		if fc.rejected[id] || excludeRe.MatchString(c[1]) || len(metros([]string{c[2]})) == 0 {
			continue
		}
		if k, ok := fc.known[id]; ok {
			mu.Lock()
			out = append(out, raw{ID: id, Title: k.Title, Locations: []string{k.Location}, URL: k.URL, Posted: k.Posted, Tags: k.Tags, Cached: true})
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(id string, c [3]string) {
			defer wg.Done()
			body, err := do(ctx, "GET", c[0]+"?in_iframe=1", nil, nil)
			if err != nil {
				return
			}
			r := raw{ID: id, Title: c[1], Locations: []string{c[2]}, URL: c[0]}
			if m := ldDescRe.FindSubmatch(body); m != nil {
				r.Desc = plain(strings.NewReplacer(`\n`, "\n", `\"`, `"`, `\/`, "/").Replace(string(m[1])))
			}
			if m := ldPostedRe.FindSubmatch(body); m != nil {
				r.Posted = string(m[1])
			}
			mu.Lock()
			out = append(out, r)
			mu.Unlock()
		}(id, c)
	}
	wg.Wait()
	return out, nil
}

func adzuna(ctx context.Context) ([]raw, error) {
	appID, key := os.Getenv("ADZUNA_APP_ID"), os.Getenv("ADZUNA_APP_KEY")
	if appID == "" || key == "" {
		return nil, fmt.Errorf("ADZUNA_APP_ID / ADZUNA_APP_KEY not set")
	}
	type result struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		RedirectURL string `json:"redirect_url"`
		Created     string `json:"created"`
		Description string `json:"description"`
		Company     struct {
			DisplayName string `json:"display_name"`
		} `json:"company"`
		Location struct {
			DisplayName string   `json:"display_name"`
			Area        []string `json:"area"`
		} `json:"location"`
	}
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		out      []raw
		firstErr error
	)
	for _, where := range [][2]string{{"Illinois", ""}, {"Michigan", ""}, {"San Francisco, California", "80"}} {
		for _, title := range []string{"mechanical", "product design"} {
			wg.Add(1)
			go func(where [2]string, title string) {
				defer wg.Done()
				q := url.Values{"app_id": {appID}, "app_key": {key}, "results_per_page": {"50"}, "title_only": {title},
					"where": {where[0]}, "max_days_old": {"3"}, "sort_by": {"date"}}
				if where[1] != "" {
					q.Set("distance", where[1])
				}
				var d struct{ Results []result }
				err := getJSON(ctx, "https://api.adzuna.com/v1/api/jobs/us/search/1?"+q.Encode(), &d)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					return
				}
				for _, j := range d.Results {
					locs := []string{j.Location.DisplayName}
					if n := len(j.Location.Area); n > 0 {
						locs = append(locs, strings.Join(j.Location.Area, ", "))
					}
					out = append(out, raw{ID: "adzuna:" + j.ID, Title: html.UnescapeString(j.Title), Company: j.Company.DisplayName,
						Locations: locs, URL: j.RedirectURL, Posted: j.Created, Desc: plain(j.Description)})
				}
			}(where, title)
		}
	}
	wg.Wait()
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}
