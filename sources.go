package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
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
	ID, Title, URL, Posted, Desc string
	Locations                    []string
	Tags                         []string
	Cached                       bool
}

// known is reusable classified jobs, prev is every job on the page last run
type fetchCtx struct {
	known    map[string]Job
	prev     map[string]Job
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
	case "smartrecruiters":
		return smartrecruiters(ctx, s, fc)
	case "workable":
		return workable(ctx, s, fc)
	case "recruitee":
		return recruitee(ctx, s)
	case "bamboohr":
		return bamboohr(ctx, s, fc)
	case "breezy":
		return breezy(ctx, s, fc)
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
	if err := getJSON(ctx, "https://api.ashbyhq.com/posting-api/job-board/"+url.PathEscape(s.Slug), &d); err != nil {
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

// workday has no date filter, so read postings from today and yesterday off the listing and filter here
func workday(ctx context.Context, s Source, fc fetchCtx) ([]raw, error) {
	base := fmt.Sprintf("https://%s/wday/cxs/%s/%s", s.Host, s.Tenant, s.Site)
	const pageSize = 20
	type page struct {
		Total       int         `json:"total"`
		JobPostings []wdPosting `json:"jobPostings"`
	}
	list := func(off int) (page, error) {
		var p page
		err := postJSON(ctx, base+"/jobs", map[string]any{"appliedFacets": map[string]any{}, "limit": pageSize, "offset": off, "searchText": ""}, &p)
		return p, err
	}
	var postings []wdPosting
	// keep recent and undated postings, report whether the page reached older ones
	collect := func(p page) (older bool) {
		for _, j := range p.JobPostings {
			if age := postedAge(j.PostedOn); age <= 1 {
				postings = append(postings, j)
			} else {
				older = true
			}
		}
		return older || len(p.JobPostings) == 0
	}

	// only the first page reports the total
	first, err := list(0)
	if err != nil {
		return nil, err
	}
	total := first.Total
	if newestFirst(first.JobPostings) {
		// newest first, stop at the first page that reaches older postings
		for off, p := 0, first; !collect(p); {
			if off += pageSize; off >= total {
				break
			}
			if p, err = list(off); err != nil {
				return nil, err
			}
		}
	} else {
		// some tenants list in no date order, so read every page
		collect(first)
		var (
			mu    sync.Mutex
			wg    sync.WaitGroup
			pages []page
			perr  error
		)
		for off := pageSize; off < total; off += pageSize {
			wg.Add(1)
			go func(off int) {
				defer wg.Done()
				p, err := list(off)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					perr = err
					return
				}
				pages = append(pages, p)
			}(off)
		}
		wg.Wait()
		if perr != nil {
			return nil, perr
		}
		for _, p := range pages {
			collect(p)
		}
	}

	// candidate id -> detail path, new postings that pass the prefilter plus every job already on the page
	paths := map[string]string{}
	listed := map[string]bool{}
	for _, p := range postings {
		id := fmt.Sprintf("wd:%s:%s", s.Tenant, p.ExternalPath[strings.LastIndex(p.ExternalPath, "_")+1:])
		listed[id] = true
		loc := p.LocationsText
		if fc.rejected[id] || titleExcluded(p.Title) || (!strings.Contains(loc, "Locations") && len(metros([]string{loc})) == 0) {
			continue
		}
		paths[id] = p.ExternalPath
	}
	prefix := "wd:" + s.Tenant + ":"
	for id, k := range fc.prev {
		if i := strings.Index(k.URL, "/job/"); strings.HasPrefix(id, prefix) && i >= 0 {
			paths[id] = k.URL[i:]
		}
	}

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out []raw
	)
	cached := func(k Job) raw {
		return raw{ID: k.ID, Title: k.Title, Locations: strings.Split(k.Location, "; "), URL: k.URL, Posted: k.Posted, Tags: k.Tags, Cached: true}
	}
	for id, path := range paths {
		// listed and already classified, no detail call needed
		if k, ok := fc.known[id]; ok && listed[id] {
			out = append(out, cached(k))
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
			err := getJSON(ctx, base+path, &d)
			mu.Lock()
			defer mu.Unlock()
			if err != nil || d.Info.Title == "" {
				// keep a page job unless workday says it's gone
				var he httpError
				if k, ok := fc.prev[id]; ok && err != nil && !(errors.As(err, &he) && (he.code == 404 || he.code == 410)) {
					out = append(out, cached(k))
				}
				return
			}
			u := d.Info.ExternalURL
			if u == "" {
				u = fmt.Sprintf("https://%s/en-US/%s%s", s.Host, s.Site, path)
			}
			out = append(out, raw{ID: id, Title: d.Info.Title, Locations: append([]string{d.Info.Location}, d.Info.AdditionalLocations...),
				URL: u, Posted: d.Info.StartDate, Desc: plain(d.Info.JobDescription)})
		}(id, path)
	}
	wg.Wait()
	return out, nil
}

var daysAgoRe = regexp.MustCompile(`^Posted (\d+)\+? Days Ago$`)

type wdPosting struct {
	Title         string `json:"title"`
	ExternalPath  string `json:"externalPath"`
	LocationsText string `json:"locationsText"`
	PostedOn      string `json:"postedOn"`
}

// postedAge turns workday's "Posted N Days Ago" into days, -1 when there is no date
func postedAge(on string) int {
	switch on {
	case "Posted Today":
		return 0
	case "Posted Yesterday":
		return 1
	}
	if m := daysAgoRe.FindStringSubmatch(on); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return -1
}

// newestFirst checks a workday page is in date order, allowing today and yesterday to mix since workday labels them in a different time zone than it sorts
func newestFirst(ps []wdPosting) bool {
	dated, oldest := 0, 0
	for _, p := range ps {
		age := postedAge(p.PostedOn)
		if age < 0 {
			continue
		}
		dated++
		if age < oldest-1 {
			return false
		}
		oldest = max(oldest, age)
	}
	return dated > 0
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
		if fc.rejected[id] || titleExcluded(c[1]) || len(metros([]string{c[2]})) == 0 {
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
