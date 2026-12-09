package main

import "testing"

func TestNewestFirst(t *testing.T) {
	page := func(on ...string) []wdPosting {
		var ps []wdPosting
		for _, o := range on {
			ps = append(ps, wdPosting{PostedOn: o})
		}
		return ps
	}
	cases := []struct {
		name string
		ps   []wdPosting
		want bool
	}{
		{"boeing", page("Posted Today", "Posted Today", "Posted Yesterday", "Posted 2 Days Ago"), true},
		// today and yesterday interleave and some postings have no date
		{"edwards", page("Posted Today", "Posted Yesterday", "Posted Today", "", "Posted Yesterday"), true},
		{"quiet tenant", page("Posted 5 Days Ago", "Posted 9 Days Ago", "Posted 30+ Days Ago"), true},
		{"medline", page("Posted 5 Days Ago", "Posted 21 Days Ago", "Posted 30+ Days Ago", "Posted Today"), false},
		{"stryker", page("Posted Yesterday", "Posted 2 Days Ago", "Posted 6 Days Ago", "Posted Today"), false},
		{"no dates", page("", "", ""), false},
	}
	for _, c := range cases {
		if got := newestFirst(c.ps); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
