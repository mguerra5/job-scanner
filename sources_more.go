package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
)

// listing is one row from a job list that needs a second call for its description
type listing struct {
	ID, Title, URL, Posted string
	Locations              []string
	detail                 func(ctx context.Context) (desc, posted string, err error)
}

// twoStage skips listings that can't fit, reuses cached ones, and fetches details for the rest in parallel
func twoStage(ctx context.Context, fc fetchCtx, ls []listing) []raw {
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out []raw
	)
	for _, l := range ls {
		if fc.rejected[l.ID] || titleExcluded(l.Title) || len(metros(l.Locations)) == 0 {
			continue
		}
		if k, ok := fc.known[l.ID]; ok {
			mu.Lock()
			out = append(out, raw{ID: l.ID, Title: k.Title, Locations: strings.Split(k.Location, "; "), URL: k.URL, Posted: k.Posted, Tags: k.Tags, Cached: true})
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(l listing) {
			defer wg.Done()
			desc, posted, err := l.detail(ctx)
			if err != nil {
				return
			}
			if posted == "" {
				posted = l.Posted
			}
			mu.Lock()
			out = append(out, raw{ID: l.ID, Title: l.Title, Locations: l.Locations, URL: l.URL, Posted: posted, Desc: desc})
			mu.Unlock()
		}(l)
	}
	wg.Wait()
	return out
}

func joinNonEmpty(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

func smartrecruiters(ctx context.Context, s Source, fc fetchCtx) ([]raw, error) {
	base := "https://api.smartrecruiters.com/v1/companies/" + url.PathEscape(s.Slug) + "/postings"
	var ls []listing
	for off := 0; off < 1000; off += 100 {
		var d struct {
			TotalFound int `json:"totalFound"`
			Content    []struct {
				ID           string `json:"id"`
				Name         string `json:"name"`
				ReleasedDate string `json:"releasedDate"`
				Location     struct {
					City, Region, FullLocation string
				} `json:"location"`
			} `json:"content"`
		}
		if err := getJSON(ctx, fmt.Sprintf("%s?limit=100&offset=%d", base, off), &d); err != nil {
			if off == 0 {
				return nil, err
			}
			break
		}
		for _, j := range d.Content {
			id := j.ID
			ls = append(ls, listing{ID: "sr:" + s.Slug + ":" + id, Title: j.Name, Posted: j.ReleasedDate,
				URL:       "https://jobs.smartrecruiters.com/" + s.Slug + "/" + id,
				Locations: []string{joinNonEmpty(j.Location.City, j.Location.Region), j.Location.FullLocation},
				detail: func(ctx context.Context) (string, string, error) {
					var p struct {
						JobAd struct {
							Sections map[string]struct{ Text string } `json:"sections"`
						} `json:"jobAd"`
					}
					if err := getJSON(ctx, base+"/"+id, &p); err != nil {
						return "", "", err
					}
					var parts []string
					for _, k := range []string{"jobDescription", "qualifications", "additionalInformation"} {
						parts = append(parts, plain(p.JobAd.Sections[k].Text))
					}
					return strings.Join(parts, "\n"), "", nil
				}})
		}
		if off+100 >= d.TotalFound {
			break
		}
	}
	return twoStage(ctx, fc, ls), nil
}

func workable(ctx context.Context, s Source, fc fetchCtx) ([]raw, error) {
	acct := url.PathEscape(s.Slug)
	var ls []listing
	token := ""
	for page := 0; page < 10; page++ {
		var d struct {
			Results []struct {
				Shortcode, Title, Published string
				Location                    struct{ City, Region string }
				Locations                   []struct{ City, Region string }
			} `json:"results"`
			NextPage string `json:"nextPage"`
		}
		body := map[string]any{"query": "", "location": []any{}, "department": []any{}, "worktype": []any{}, "remote": []any{}}
		if token != "" {
			body["token"] = token
		}
		if err := postJSON(ctx, "https://apply.workable.com/api/v3/accounts/"+acct+"/jobs", body, &d); err != nil {
			if page == 0 {
				return nil, err
			}
			break
		}
		for _, j := range d.Results {
			code := j.Shortcode
			locs := []string{joinNonEmpty(j.Location.City, j.Location.Region)}
			for _, l := range j.Locations {
				locs = append(locs, joinNonEmpty(l.City, l.Region))
			}
			ls = append(ls, listing{ID: "wk:" + s.Slug + ":" + code, Title: j.Title, Posted: j.Published, Locations: locs,
				URL: "https://apply.workable.com/" + s.Slug + "/j/" + code + "/",
				detail: func(ctx context.Context) (string, string, error) {
					var p struct{ Description, Requirements string }
					if err := getJSON(ctx, "https://apply.workable.com/api/v2/accounts/"+acct+"/jobs/"+code, &p); err != nil {
						return "", "", err
					}
					return plain(p.Description) + "\n" + plain(p.Requirements), "", nil
				}})
		}
		if token = d.NextPage; token == "" {
			break
		}
	}
	return twoStage(ctx, fc, ls), nil
}

// recruitee includes descriptions in the list, so one call is enough
func recruitee(ctx context.Context, s Source) ([]raw, error) {
	var d struct {
		Offers []struct {
			ID                                 int64
			Title, Location, City, Description string
			Requirements                       string
			CareersURL                         string `json:"careers_url"`
			CreatedAt                          string `json:"created_at"`
			StateName                          string `json:"state_name"`
			CountryCode                        string `json:"country_code"`
			PublishedAt                        string `json:"published_at"`
		} `json:"offers"`
	}
	if err := getJSON(ctx, "https://"+s.Slug+".recruitee.com/api/offers/", &d); err != nil {
		return nil, err
	}
	var out []raw
	for _, j := range d.Offers {
		if j.CountryCode != "" && !strings.EqualFold(j.CountryCode, "us") {
			continue
		}
		posted := j.PublishedAt
		if posted == "" {
			posted = j.CreatedAt
		}
		out = append(out, raw{ID: fmt.Sprintf("rc:%s:%d", s.Slug, j.ID), Title: j.Title,
			Locations: []string{j.Location, joinNonEmpty(j.City, j.StateName)}, URL: j.CareersURL,
			Posted: strings.Replace(strings.Replace(posted, " UTC", "Z", 1), " ", "T", 1), Desc: plain(j.Description) + "\n" + plain(j.Requirements)})
	}
	return out, nil
}

func bamboohr(ctx context.Context, s Source, fc fetchCtx) ([]raw, error) {
	base := "https://" + s.Slug + ".bamboohr.com/careers"
	var d struct {
		Result []struct {
			ID             string `json:"id"`
			JobOpeningName string `json:"jobOpeningName"`
			Location       struct{ City, State string }
		} `json:"result"`
	}
	if err := getJSON(ctx, base+"/list", &d); err != nil {
		return nil, err
	}
	var ls []listing
	for _, j := range d.Result {
		id := j.ID
		ls = append(ls, listing{ID: "bh:" + s.Slug + ":" + id, Title: j.JobOpeningName, URL: base + "/" + id,
			Locations: []string{joinNonEmpty(j.Location.City, j.Location.State)},
			detail: func(ctx context.Context) (string, string, error) {
				var p struct {
					Result struct {
						JobOpening struct{ Description, DatePosted string } `json:"jobOpening"`
					} `json:"result"`
				}
				if err := getJSON(ctx, base+"/"+id+"/detail", &p); err != nil {
					return "", "", err
				}
				return plain(p.Result.JobOpening.Description), p.Result.JobOpening.DatePosted, nil
			}})
	}
	return twoStage(ctx, fc, ls), nil
}

// breezy's list has no descriptions, the job page carries them as json-ld like icims
func breezy(ctx context.Context, s Source, fc fetchCtx) ([]raw, error) {
	var d []struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		URL           string `json:"url"`
		PublishedDate string `json:"published_date"`
		Location      struct {
			City  string `json:"city"`
			State struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"state"`
		} `json:"location"`
	}
	if err := getJSON(ctx, "https://"+s.Slug+".breezy.hr/json", &d); err != nil {
		return nil, err
	}
	var ls []listing
	for _, j := range d {
		page := j.URL
		ls = append(ls, listing{ID: "bz:" + s.Slug + ":" + j.ID, Title: j.Name, URL: page, Posted: j.PublishedDate,
			Locations: []string{joinNonEmpty(j.Location.City, j.Location.State.ID), joinNonEmpty(j.Location.City, j.Location.State.Name)},
			detail: func(ctx context.Context) (string, string, error) {
				body, err := do(ctx, "GET", page, nil, nil)
				if err != nil {
					return "", "", err
				}
				desc, posted := "", ""
				if m := ldDescRe.FindSubmatch(body); m != nil {
					desc = plain(strings.NewReplacer(`\n`, "\n", `\"`, `"`, `\/`, "/").Replace(string(m[1])))
				}
				if m := ldPostedRe.FindSubmatch(body); m != nil {
					posted = string(m[1])
				}
				return desc, posted, nil
			}})
	}
	return twoStage(ctx, fc, ls), nil
}
