package main

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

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
