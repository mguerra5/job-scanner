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
	bayRe    = wordsRe(bayCities)
	ilCityRe = wordsRe(ilCities)
	miCityRe = wordsRe(miCities)
	notCARe  = regexp.MustCompile(`\b(costa rica|philippines|ireland|australia|mexico)\b`)
	caRe     = regexp.MustCompile(`(,|-)\s*ca\b|\bcalifornia\b`)
	// another state after a comma or dash, e.g. "Berkeley, MO", means the city name is a coincidence
	otherStateRe = regexp.MustCompile(`(,|-)\s*(al|ak|az|ar|co|ct|de|fl|ga|hi|id|in|ia|ks|ky|la|me|md|ma|mn|ms|mo|mt|ne|nv|nh|nj|nm|ny|nc|nd|oh|ok|or|pa|ri|sc|sd|tn|tx|ut|vt|va|wa|wv|wi|wy)\b` +
		`|\b(alabama|alaska|arizona|arkansas|colorado|connecticut|delaware|florida|georgia|hawaii|idaho|indiana|iowa|kansas|kentucky|louisiana|maine|maryland|massachusetts|minnesota|mississippi|missouri|montana|nebraska|nevada|new hampshire|new jersey|new mexico|new york|north carolina|north dakota|ohio|oklahoma|oregon|pennsylvania|rhode island|south carolina|south dakota|tennessee|texas|utah|vermont|virginia|washington|west virginia|wisconsin|wyoming)\b`)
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
		if bayRe.MatchString(l) && !notCARe.MatchString(l) && (caRe.MatchString(l) || !otherStateRe.MatchString(l)) {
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
	// mechanical disciplines that count as a fit but don't override the other-field exclusions
	familyTitleRe = regexp.MustCompile(`(?i)\b(thermal|structures|mechanisms?|cae|prototype|fixtures?)\b`)
	// titles that say the role is entry level, multi-level postings like "Entry Level or Associate" list years only for the higher level
	entryTitleRe = regexp.MustCompile(`(?i)entry[- ]level|new grad|new college grad|early career|university grad|recent grad|` +
		`rotational|development program|\bengineer i\b|\b20(26|27)\b`)
	weakTitleRe = regexp.MustCompile(`(?i)\bengineer`)
	// seniority, internships and trades are never a fit
	levelRe = regexp.MustCompile(`(?i)\b(senior|sr\.?|staff|principal|lead|manager|director|dir|head|vp|chief|architect|` +
		`ii|iii|iv|2|3|4|experienced|specialist|expert|level [2-9]|intern|internship|co-?op|technician|journeyperson|mechanic|apprentice|repair|fellow|sales)\b`)
	// other fields, ignored when the title is clearly mechanical like "Mechanical Engineer, RF Systems"
	fieldRe = regexp.MustCompile(`(?i)\b(support|pcba?|layout|electrical|electronics?|firmware|embedded|rf|asic|fpga|analog|silicon|semiconductor|` +
		`power electronics|signal integrity|software|data|machine learning|ml|ai|perception|` +
		`autonomy|web|frontend|backend|full[- ]?stack|security|network|cloud|devops|sre)\b`)
	seasonalRe = regexp.MustCompile(`(?i)(winter|spring|summer|fall)\s*'?(20)?\d\d`)
	// a degree sentence that names mechanical, e.g. "BS in Mechanical, Aerospace or related engineering"
	meReqRe = regexp.MustCompile(`(?i)\b(degree|b\.?s\.?c?|bachelor'?s?|m\.?s\.?|master'?s?|engineering discipline)\b[^.\n]{0,150}\bmechanical\b` +
		`|\bmechanical\b[^.\n]{0,60}\b(degree|or related|or equivalent|or similar|field|discipline)\b|\bbsme\b`)
	// every pattern captures the lowest years a requirement accepts, "n-year" adjectives like "two-year program" are skipped
	yearsRe = regexp.MustCompile(`(\d{1,2})\s*\+\s*years?` +
		`|(\d{1,2})\s*(?:-|–|‑|to)\s*\d{1,2}\s*\+?\s*years?` +
		`|(\d{1,2})\s+or\s+more\s+years?` +
		`|(\d{1,2})\s+years?\s+or\s+more` +
		`|(?:minimum|at least|min\.?)\s+(?:of\s+)?(\d{1,2})\s+years?` +
		`|(\d{1,2})\s+years?\W{0,2}\s+(?:of\s+)?[^.\n]{0,60}?experience`)
	numberWordRe = regexp.MustCompile(`\b(one|two|three|four|five|six|seven|eight|nine|ten)\b`)
	parenNumRe   = regexp.MustCompile(`(\d{1,2})\s*\(\d{1,2}\)`)
	// the posting describing its own role as senior, "learn from senior engineers" stays fine
	seniorRoleRe = regexp.MustCompile(`(?i:\b(?:as an?|seeking an?|looking for an?|hiring an?|join us as an?)\s+(?:senior|sr\.?|staff|principal|lead)\b)` +
		`|(?:^|[.\n]\s*)The\s+(?:Senior|Sr\.?|Staff|Principal|Lead)(?:\s+[\w&/-]+){0,4}\s+(?:Engineer|Designer|Scientist)\b` +
		`|\bSenior(?: [A-Z][\w&/-]*| and| of)+ (?:Engineer|Designer|Scientist)\b`)
	// wording that asks the candidate for seniority, company blurbs like "our team's deep expertise" don't count
	seniorSignalRe = regexp.MustCompile(`(?i)\b(extensive|significant|substantial|proven|seasoned)\s+(hands-on\s+|industry\s+|professional\s+)?(experience|track record)` +
		`|\bdeep\s+(hands-on\s+)?knowledge\b|\bdemonstrated (track record|history)`)
	newGradRe = regexp.MustCompile(`(?i)new grad|new college grad|university grad|recent grad|early career|entry[- ]level|` +
		`\bengineer i\b|\b0\s*(?:-|–|to)\s*[12]\s*years|class of 202[67]|graduat\w+ (?:in|by) 202[67]`)
)

// classify returns tags and whether the role fits, any role asking for 2+ years is out
func classify(title, desc string) ([]string, bool) {
	if titleExcluded(title) || seasonalRe.MatchString(title) {
		return nil, false
	}
	strong := strongTitleRe.MatchString(title) || (familyTitleRe.MatchString(title) && weakTitleRe.MatchString(title))
	meReq := meReqRe.MatchString(desc)
	if !strong && !(weakTitleRe.MatchString(title) && meReq) {
		return nil, false
	}
	if !entryTitleRe.MatchString(title) && (requiredYears(desc) >= 2 || seniorRoleRe.MatchString(desc) || seniorSignalRe.MatchString(desc)) {
		return nil, false
	}
	tags := []string{}
	if newGradRe.MatchString(title + " " + desc) {
		tags = append(tags, "New grad")
	}
	if meReq {
		tags = append(tags, "ME degree")
	}
	if strings.Contains(strings.ToLower(title), "product design") {
		tags = append(tags, "Product design")
	}
	return tags, true
}

func titleExcluded(title string) bool {
	return levelRe.MatchString(title) || (fieldRe.MatchString(title) && !strongTitleRe.MatchString(title))
}

var numberWords = map[string]string{"one": "1", "two": "2", "three": "3", "four": "4", "five": "5",
	"six": "6", "seven": "7", "eight": "8", "nine": "9", "ten": "10"}

// requiredYears returns the highest minimum across all experience requirements, -1 if none
func requiredYears(desc string) int {
	d := numberWordRe.ReplaceAllStringFunc(strings.ToLower(desc), func(w string) string { return numberWords[w] })
	d = parenNumRe.ReplaceAllString(d, "$1")
	most := -1
	for _, m := range yearsRe.FindAllStringSubmatch(d, -1) {
		for _, g := range m[1:] {
			if n, err := strconv.Atoi(g); err == nil && n > most {
				most = n
			}
		}
	}
	return most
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
