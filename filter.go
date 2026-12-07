package main

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// --- location ---

var bayCities = []string{
	"san francisco", "south san francisco", "oakland", "berkeley", "emeryville",
	"alameda", "san leandro", "hayward", "fremont", "newark, ca", "union city, ca",
	"san mateo", "foster city", "redwood city", "menlo park", "palo alto",
	"mountain view", "sunnyvale", "santa clara", "san jose", "cupertino", "milpitas",
	"campbell", "los gatos", "san carlos", "belmont, ca", "burlingame", "san bruno",
	"brisbane, ca", "millbrae", "pleasanton", "livermore", "dublin, ca", "san ramon",
	"walnut creek", "richmond, ca", "east palo alto", "los altos", "bay area",
}

// cities that sometimes appear without a state
var ilCities = []string{"chicago", "peoria", "naperville", "schaumburg", "evanston", "champaign", "rockford", "moline", "deerfield", "skokie", "niles, il"}
var miCities = []string{"detroit", "ann arbor", "dearborn", "grand rapids", "kalamazoo", "auburn hills", "zeeland", "holland, mi", "benton harbor", "warren, mi", "livonia", "novi", "southfield", "farmington hills"}

func wordsRe(list []string) *regexp.Regexp {
	q := make([]string, len(list))
	for i, s := range list {
		q[i] = regexp.QuoteMeta(s)
	}
	return regexp.MustCompile(`\b(` + strings.Join(q, "|") + `)\b`)
}

var (
	bayRe     = wordsRe(bayCities)
	ilCityRe  = wordsRe(ilCities)
	miCityRe  = wordsRe(miCities)
	notCARe   = regexp.MustCompile(`\b(costa rica|philippines|texas|tx|ireland|australia|virginia|va|mexico)\b`)
	foreignRe = regexp.MustCompile(`\b(israel|tel aviv|haifa|herzliya|jerusalem|italy|italia|milan|milano|india|china|germany|brazil|canada|mexico)\b`)
	// icims style "IN-Telangana-Hyderabad", a non US country code first
	countryPrefixRe = regexp.MustCompile(`^([a-z]{2})-`)
)

func metros(locations []string) []string {
	found := map[string]bool{}
	for _, loc := range locations {
		l := strings.ToLower(strings.TrimSpace(loc))
		if l == "" {
			continue
		}
		if bayRe.MatchString(l) && !notCARe.MatchString(l) {
			found["Bay Area"] = true
		}
		if foreignRe.MatchString(l) {
			continue
		}
		if m := countryPrefixRe.FindStringSubmatch(l); m != nil && m[1] != "us" && strings.Count(l, "-") >= 2 {
			continue
		}
		tokens := map[string]bool{}
		for _, t := range strings.FieldsFunc(l, func(r rune) bool { return !unicode.IsLetter(r) }) {
			tokens[t] = true
		}
		if tokens["illinois"] || tokens["il"] || ilCityRe.MatchString(l) {
			found["Illinois"] = true
		}
		if tokens["michigan"] || tokens["mi"] || miCityRe.MatchString(l) {
			found["Michigan"] = true
		}
	}
	var out []string
	for _, m := range []string{"Bay Area", "Illinois", "Michigan"} {
		if found[m] {
			out = append(out, m)
		}
	}
	return out
}

// --- role ---

var (
	strongTitleRe = regexp.MustCompile(`(?i)mechanical|product design engineer|mechatronic|electro-?mechanical|enclosure`)
	weakTitleRe   = regexp.MustCompile(`(?i)\bengineer`)
	excludeRe     = regexp.MustCompile(`(?i)\b(senior|sr\.?|staff|principal|lead|manager|director|head|vp|chief|architect|` +
		`dir|ii|iii|iv|2|3|4|intern|internship|co-?op|technician|journeyperson|mechanic|apprentice|repair|fellow|support|sales|` +
		`pcba?|layout|electrical|electronics?|firmware|embedded|rf|asic|fpga|analog|silicon|semiconductor|` +
		`power electronics|signal integrity|software|data|machine learning|ml|ai|perception|` +
		`autonomy|web|frontend|backend|full[- ]?stack|security|network|cloud|devops|sre)\b`)
	seasonalRe = regexp.MustCompile(`(?i)(winter|spring|summer|fall)\s*'?(20)?\d\d`)
	meReqRe    = regexp.MustCompile(`(?i)(degree|b\.?s\.?|bachelor'?s?|m\.?s\.?|master'?s?)[^.\n]{0,100}mechanical engineering` +
		`|mechanical engineering[^.\n]{0,50}(degree|or related|or equivalent|or similar)|\bbsme\b`)
	yearsRe = regexp.MustCompile(`(?i)(\d{1,2})\s*(?:\+|(?:-|–|‑|to)\s*\d{1,2}\s*\+?)\s*years?` +
		`|(?:minimum|at least)\s+(?:of\s+)?(\d{1,2})\s+years?` +
		`|(\d{1,2})\s+years?\s+(?:of\s+)?[^.\n]{0,40}experience`)
	newGradRe = regexp.MustCompile(`(?i)new grad|new college grad|university grad|recent grad|early career|entry[- ]level|` +
		`\bengineer i\b|\b0\s*(?:-|–|to)\s*[12]\s*years|class of 202[67]|graduat\w+ (?:in|by) 202[67]`)
)

// classify returns tags and whether the role fits, recall first so borderline roles stay in with a tag
func classify(title, desc string) ([]string, bool) {
	if excludeRe.MatchString(title) || seasonalRe.MatchString(title) {
		return nil, false
	}
	strong := strongTitleRe.MatchString(title)
	meReq := meReqRe.MatchString(desc)
	if !strong && !(weakTitleRe.MatchString(title) && meReq) {
		return nil, false
	}
	minYears := -1
	for _, m := range yearsRe.FindAllStringSubmatch(desc, -1) {
		for _, g := range m[1:] {
			if n, err := strconv.Atoi(g); err == nil && (minYears < 0 || n < minYears) {
				minYears = n
			}
		}
	}
	if minYears >= 5 {
		return nil, false
	}
	tags := []string{}
	if newGradRe.MatchString(title + " " + desc) {
		tags = append(tags, "New grad")
	}
	switch {
	case minYears >= 3:
		tags = append(tags, "Stretch: "+strconv.Itoa(minYears)+"+ yrs")
	case minYears == 2:
		tags = append(tags, "2 yrs exp")
	}
	if meReq {
		tags = append(tags, "ME degree")
	}
	if strings.Contains(strings.ToLower(title), "product design") {
		tags = append(tags, "Product design")
	}
	return tags, true
}

var (
	breakRe = regexp.MustCompile(`(?i)<(br|/p|/li|/h\d|/div)[^>]*>`)
	tagRe   = regexp.MustCompile(`<[^>]+>`)
)

func plain(s string) string {
	s = html.UnescapeString(s)
	s = breakRe.ReplaceAllString(s, "\n")
	return html.UnescapeString(tagRe.ReplaceAllString(s, " "))
}
