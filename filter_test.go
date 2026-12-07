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
		{"USA - Berkeley, MO", nil},
		{"Berkeley, CA", []string{"Bay Area"}},
		{"Fremont, California, United States", []string{"Bay Area"}},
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
		{"Mechanical Engineer", "1+ years of experience", true, ""},
		{"Mechanical Engineer", "Requires 5‑7 years of mechanical design", false, ""},
		{"Mechanical Journeyperson (Machine Repair)", "", false, ""},
		{"Experienced Mechanical Design Engineer", "", false, ""},
		{"CAE Engineer", "BS in Mechanical Engineering and Three (3) years of experience as a CAE Engineer", false, ""},
		{"Mechanical Engineer", "Two to five years of experience in CAD", false, ""},
		{"MP&P Engineer (Mechanical)", "1+ years of aerospace experience. Typically 2 or more years' related work experience", false, ""},
		{"Mechanical Engineer", "3+ years of experience in automotive, or MS with 1+ years of experience", false, ""},
		{"Mechanical Design Engineer", "As a Senior Mechanical Design Engineer, you will own designs", false, ""},
		{"Mechanical Engineer", "You will learn from senior engineers on the team", true, ""},
		{"Entry Level Mechanical Engineer", "", true, ""},
		{"Entry Level or Associate Design, Analysis and Test Engineer", "BS in Engineering (Mechanical or Aeronautical). Level 2: 2 or more years' related work experience", true, ""},
		{"Thermal Engineer", "Perform thermal analysis on spacecraft hardware", true, ""},
		{"Thermal Engineer", "3+ years of thermal analysis experience", false, ""},
		{"Prototype Engineer - 3D Printing", "", true, ""},
		{"Entry-Level Structural Engineer - Restoration", "", false, ""},
		{"Autonomy Engineer - Deep Learning Infrastructure", "", false, ""},
		{"Software Engineer, ML Infrastructure Platform", "", false, ""},
		{"Electrical Systems Analysis (CAE) Engineer", "", false, ""},
		{"Mechanical Engineer, RF Systems", "", true, ""},
		{"Mechanical Engineer, Electronics Packaging & RF Components", "", true, ""},
		{"Spacecraft Mechanical Ground Support Equipment Engineer", "", true, ""},
		{"Customer Support Engineer", "BS in Mechanical Engineering", false, ""},
		{"Entry Level or Associate Design, Analysis and Test Engineer", "Bachelor of Science degree in Engineering (Mechanical, Aerospace or Civil)", true, "ME degree"},
		{"Manufacturing Engineer", "BS in Mechanical, Industrial or Manufacturing Engineering", true, "ME degree"},
		{"Systems Engineer", "Work closely with the mechanical team on integration", false, ""},
		{"CAE Engineer", "Masters degree in mechanical engineering. Extensive experience in occupant safety CAE", false, ""},
		{"Softgoods Product Design Engineer", "Softgoods design expertise, deep hands-on knowledge of textiles", false, ""},
		{"Product Design Engineer (Early Career)", "The Skydio team combines deep expertise in AI. 0-3 years of experience", true, ""},
		{"Failure Analysis Engineer", "Suited to an early-career engineer who wants to develop deeper expertise. BS in Mechanical Engineering", true, ""},
		{"Mechanical Engineer", "Present results to the senior leadership team", true, ""},
		{"Mechanical Test Engineer", "The Senior Mechanical Test Engineer leads verification", false, ""},
		{"Product Design Engineer (Early Career)", "0-3 years of hands-on product experience", true, ""},
		{"Design Engineer, R&D - Mechanical", "BS in Mechanical Engineering, 0-2 Years of experience", true, ""},
		{"Casting Process Engineer", "BS in Mechanical Engineering. A structured two-year rotational experience", true, ""},
	}
	for _, c := range cases {
		tags, ok := classify(c.title, c.desc)
		if ok != c.ok || (c.tag != "" && !slices.Contains(tags, c.tag)) {
			t.Errorf("classify(%q, %q) = %v %v, want ok=%v tag %q", c.title, c.desc, tags, ok, c.ok, c.tag)
		}
	}
}
