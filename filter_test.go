package main

import (
	"slices"
	"testing"
)

func TestMetros(t *testing.T) {
	cases := []struct {
		loc  string
		want []string
	}{
		{"Chicago, IL", []string{"Illinois"}},
		{"United States - Illinois - Abbott Park", []string{"Illinois"}},
		{"US-IL-Niles", []string{"Illinois"}},
		{"Warren, Michigan, United States of America", []string{"Michigan"}},
		{"Auburn Hills - Michigan - USA", []string{"Michigan"}},
		{"Zeeland, MI", []string{"Michigan"}},
		{"South San Francisco, CA", []string{"Bay Area"}},
		{"Palo Alto, California, United States", []string{"Bay Area"}},
		{"IL-Tel Aviv", nil},
		{"IN-Telangana-Hyderabad", nil},
		{"Milano MI, Italy", nil},
		{"Brazil", nil},
		{"Austin, TX", nil},
		{"San Jose, Costa Rica", nil},
	}
	for _, c := range cases {
		if got := metros([]string{c.loc}); !slices.Equal(got, c.want) {
			t.Errorf("metros(%q) = %v, want %v", c.loc, got, c.want)
		}
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		title, desc string
		ok          bool
		tag         string
	}{
		{"Mechanical Engineer", "", true, ""},
		{"Product Design Engineer (Early Career)", "", true, "Product design"},
		{"Senior Mechanical Engineer", "", false, ""},
		{"PCB Layout Engineer", "BS in Mechanical Engineering", false, ""},
		{"Mechanical Engineer Intern", "", false, ""},
		{"Mechanical Associate Engineer (Spring 2027)", "", false, ""},
		{"Test Engineer", "BS in Mechanical Engineering or related field", true, "ME degree"},
		{"Test Engineer", "BS in Electrical Engineering", false, ""},
		{"Mechanical Engineer", "3+ years of experience", false, ""},
		{"Mechanical Engineer", "2+ years of experience", false, ""},
		{"Mechanical Engineer", "BS with 2+ years of experience, or MS with 0 years of experience", true, ""},
		{"Mechanical Engineer", "1+ years of experience", true, ""},
		{"Mechanical Engineer", "Requires 5‑7 years of mechanical design", false, ""},
		{"Mechanical Journeyperson (Machine Repair)", "", false, ""},
	}
	for _, c := range cases {
		tags, ok := classify(c.title, c.desc)
		if ok != c.ok || (c.tag != "" && !slices.Contains(tags, c.tag)) {
			t.Errorf("classify(%q, %q) = %v %v, want ok=%v tag %q", c.title, c.desc, tags, ok, c.ok, c.tag)
		}
	}
}
