package main

import (
	"regexp"
	"strings"
)

// metro lists the places that count as one region
// core cities count unless a different state is named, suburbs need one of the metro's states
// because names like Aurora, Arlington or Vancouver exist in several states
type metro struct {
	Label   string
	States  []string
	Core    []string
	Suburbs []string
	Aliases []string
}

var metroList = []metro{
	{Label: "Bay Area", States: []string{"ca"},
		Core: []string{"san francisco", "south san francisco", "emeryville", "san leandro", "san mateo", "foster city",
			"redwood city", "menlo park", "palo alto", "east palo alto", "mountain view", "sunnyvale", "santa clara",
			"san jose", "cupertino", "milpitas", "los gatos", "los altos", "san carlos", "burlingame", "san bruno",
			"millbrae", "livermore", "san ramon", "walnut creek"},
		Suburbs: []string{"oakland", "berkeley", "alameda", "hayward", "fremont", "newark", "union city", "campbell",
			"belmont", "brisbane", "pleasanton", "dublin", "richmond", "half moon bay", "morgan hill", "gilroy", "concord", "pleasant hill"},
		Aliases: []string{"bay area", "silicon valley"}},
	{Label: "Chicago", States: []string{"il"},
		Core: []string{"chicago", "evanston", "skokie", "schaumburg", "naperville", "deerfield", "northbrook",
			"des plaines", "rosemont", "elk grove village", "hoffman estates", "arlington heights", "buffalo grove",
			"downers grove", "bolingbrook", "vernon hills", "abbott park", "north chicago", "mundelein", "waukegan",
			"oak brook", "itasca", "wood dale", "bedford park", "melrose park", "tinley park", "orland park"},
		Suburbs: []string{"niles", "glenview", "lincolnshire", "libertyville", "lake forest", "lake bluff", "lombard",
			"lisle", "elgin", "aurora", "west chicago", "addison", "franklin park", "oak park", "wheeling", "palatine",
			"rolling meadows", "mount prospect", "park ridge", "round lake", "northfield", "bannockburn", "gurnee",
			"wheaton", "warrenville", "woodridge", "romeoville", "joliet", "cicero", "st. charles", "st charles",
			"batavia", "geneva", "carol stream", "bensenville", "burr ridge", "westmont", "hinsdale", "glendale heights", "mettawa"},
		Aliases: []string{"chicagoland", "greater chicago"}},
	{Label: "Seattle", States: []string{"wa"},
		Core:    []string{"seattle", "bellevue", "redmond", "kirkland", "bothell", "tukwila", "issaquah", "woodinville", "sammamish", "seatac"},
		Suburbs: []string{"kent", "renton", "everett", "lynnwood", "auburn", "federal way", "tacoma", "mukilteo", "mercer island", "burien", "kenmore"},
		Aliases: []string{"puget sound"}},
	{Label: "Los Angeles", States: []string{"ca"},
		Core: []string{"los angeles", "el segundo", "santa monica", "culver city", "torrance", "irvine", "playa vista",
			"van nuys", "chatsworth", "costa mesa", "newport beach", "huntington beach", "anaheim", "santa clarita",
			"thousand oaks", "westlake village", "simi valley", "manhattan beach", "redondo beach", "marina del rey"},
		Suburbs: []string{"hawthorne", "long beach", "burbank", "pasadena", "glendale", "gardena", "carson", "inglewood",
			"lakewood", "downey", "valencia", "camarillo", "ontario", "fullerton", "tustin", "lake forest", "orange",
			"cypress", "sylmar", "northridge", "compton"},
		Aliases: []string{"greater los angeles", "orange county"}},
	{Label: "San Diego", States: []string{"ca"},
		Core:    []string{"san diego", "la jolla", "sorrento valley", "poway", "escondido", "chula vista", "encinitas", "rancho bernardo"},
		Suburbs: []string{"carlsbad", "oceanside", "vista", "san marcos", "el cajon", "santee", "national city"}},
	{Label: "Boston", States: []string{"ma"},
		Core: []string{"boston", "waltham", "woburn", "billerica", "chelmsford", "marlborough", "framingham", "natick",
			"needham", "wellesley", "watertown", "brookline", "dedham", "norwood", "devens", "westford", "maynard"},
		Suburbs: []string{"cambridge", "somerville", "burlington", "bedford", "lexington", "newton", "quincy", "medford",
			"malden", "andover", "wilmington", "lowell", "beverly", "danvers", "peabody", "salem", "canton", "westwood",
			"braintree", "acton", "concord", "littleton", "hudson", "wakefield", "reading", "everett", "chelsea",
			"foxborough", "mansfield", "lynnfield", "boxborough", "bedford"},
		Aliases: []string{"greater boston"}},
	{Label: "New York", States: []string{"ny", "nj"},
		// plain "new york" is also the state, so the city needs ", ny" or "new york, new york"
		Core:    []string{"new york city", "new york, ny", "new york, new york", "nyc", "manhattan", "brooklyn", "queens", "bronx", "staten island", "long island city", "jersey city", "hoboken"},
		Suburbs: []string{"newark", "yonkers", "white plains", "secaucus", "harrison", "edison"}},
	{Label: "Austin", States: []string{"tx"},
		Core:    []string{"austin", "round rock", "cedar park", "pflugerville", "leander"},
		Suburbs: []string{"georgetown", "kyle", "buda", "manor", "hutto", "bastrop"}},
	{Label: "Denver", States: []string{"co"},
		Core: []string{"denver", "boulder", "broomfield", "longmont", "arvada", "thornton", "highlands ranch", "lone tree",
			"greenwood village", "commerce city"},
		Suburbs: []string{"golden", "louisville", "lafayette", "westminster", "aurora", "englewood", "centennial",
			"littleton", "lakewood", "castle rock", "superior", "erie", "parker", "wheat ridge"}},
	{Label: "Portland", States: []string{"or", "wa"},
		Core:    []string{"beaverton", "tigard", "lake oswego", "tualatin", "wilsonville", "gresham"},
		Suburbs: []string{"portland", "hillsboro", "vancouver", "camas", "milwaukie", "oregon city", "clackamas", "sherwood"}},
	{Label: "Washington DC", States: []string{"dc", "va", "md"},
		Core: []string{"reston", "herndon", "mclean", "tysons", "chantilly", "falls church", "dulles", "ashburn",
			"manassas", "bethesda", "rockville", "gaithersburg", "silver spring", "greenbelt", "beltsville", "lanham",
			"annapolis junction", "fort meade", "crystal city", "national harbor", "hyattsville"},
		Suburbs: []string{"arlington", "alexandria", "fairfax", "vienna", "sterling", "leesburg", "springfield",
			"college park", "laurel", "columbia", "hanover", "germantown", "frederick", "linthicum", "baltimore", "woodbridge"},
		Aliases: []string{"washington, dc", "washington dc", "washington, d.c.", "washington d.c.", "district of columbia", "dc metro"}},
	{Label: "Salt Lake City", States: []string{"ut"},
		Core: []string{"salt lake city", "lehi", "draper", "orem", "south jordan", "west jordan", "midvale",
			"west valley city", "ogden", "layton", "bountiful", "american fork", "pleasant grove", "cottonwood heights",
			"millcreek", "herriman", "bluffdale", "north salt lake", "salt lake"},
		Suburbs: []string{"provo", "sandy", "murray", "park city", "riverton", "saratoga springs", "clearfield", "holladay", "springville"}},
}

var stateNames = map[string]string{
	"alabama": "al", "alaska": "ak", "arizona": "az", "arkansas": "ar", "california": "ca", "colorado": "co",
	"connecticut": "ct", "delaware": "de", "florida": "fl", "georgia": "ga", "hawaii": "hi", "idaho": "id",
	"illinois": "il", "indiana": "in", "iowa": "ia", "kansas": "ks", "kentucky": "ky", "louisiana": "la",
	"maine": "me", "maryland": "md", "massachusetts": "ma", "michigan": "mi", "minnesota": "mn",
	"mississippi": "ms", "missouri": "mo", "montana": "mt", "nebraska": "ne", "nevada": "nv",
	"new hampshire": "nh", "new jersey": "nj", "new mexico": "nm", "new york": "ny", "north carolina": "nc",
	"north dakota": "nd", "ohio": "oh", "oklahoma": "ok", "oregon": "or", "pennsylvania": "pa",
	"rhode island": "ri", "south carolina": "sc", "south dakota": "sd", "tennessee": "tn", "texas": "tx",
	"utah": "ut", "vermont": "vt", "virginia": "va", "washington": "wa", "west virginia": "wv",
	"wisconsin": "wi", "wyoming": "wy",
}

type compiledMetro struct {
	metro
	states                 map[string]bool
	core, suburbs, aliases *regexp.Regexp
}

var (
	compiledMetros []compiledMetro
	// codes only count after a comma or dash so words like "in" or "or" aren't read as states
	stateCodeRe = regexp.MustCompile(`(?:,|-)\s*(al|ak|az|ar|ca|co|ct|dc|de|fl|ga|hi|id|il|in|ia|ks|ky|la|me|md|ma|mi|mn|ms|mo|mt|ne|nv|nh|nj|nm|ny|nc|nd|oh|ok|or|pa|ri|sc|sd|tn|tx|ut|vt|va|wa|wv|wi|wy)\b`)
	stateNameRe = wordsRe(keys(stateNames))
	dcRe        = regexp.MustCompile(`washington,?\s*d\.?\s?c\.?|district of columbia`)
	foreignRe   = regexp.MustCompile(`\b(israel|tel aviv|haifa|herzliya|jerusalem|italy|italia|milan|milano|india|china|germany|` +
		`brazil|canada|mexico|costa rica|philippines|ireland|australia|united kingdom|uk|england|scotland|london|` +
		`british columbia|ontario|quebec|japan|korea|taiwan|singapore|france|netherlands|switzerland|poland|spain)\b`)
	// icims style "IN-Telangana-Hyderabad", a non US country code first
	countryPrefixRe = regexp.MustCompile(`^([a-z]{2})-`)
)

func init() {
	for _, m := range metroList {
		cm := compiledMetro{metro: m, states: map[string]bool{}, core: wordsRe(m.Core), suburbs: wordsRe(m.Suburbs)}
		for _, s := range m.States {
			cm.states[s] = true
		}
		if len(m.Aliases) > 0 {
			cm.aliases = wordsRe(m.Aliases)
		}
		compiledMetros = append(compiledMetros, cm)
	}
}

func wordsRe(list []string) *regexp.Regexp {
	q := make([]string, len(list))
	for i, s := range list {
		q[i] = regexp.QuoteMeta(s)
	}
	return regexp.MustCompile(`\b(` + strings.Join(q, "|") + `)\b`)
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// statesIn returns the state codes a location string names
func statesIn(l string) map[string]bool {
	found := map[string]bool{}
	if dcRe.MatchString(l) {
		found["dc"] = true
		l = dcRe.ReplaceAllString(l, " ")
	}
	for _, m := range stateCodeRe.FindAllStringSubmatch(l, -1) {
		found[m[1]] = true
	}
	for _, n := range stateNameRe.FindAllString(l, -1) {
		found[stateNames[n]] = true
	}
	return found
}

func metros(locations []string) []string {
	found := map[string]bool{}
	for _, loc := range locations {
		l := strings.ToLower(strings.TrimSpace(loc))
		if l == "" || foreignRe.MatchString(l) {
			continue
		}
		if m := countryPrefixRe.FindStringSubmatch(l); m != nil && m[1] != "us" && strings.Count(l, "-") >= 2 {
			continue
		}
		states := statesIn(l)
		for _, m := range compiledMetros {
			inState := false
			for s := range states {
				inState = inState || m.states[s]
			}
			switch {
			case (m.core.MatchString(l) || (m.aliases != nil && m.aliases.MatchString(l))) && (len(states) == 0 || inState):
			case m.suburbs.MatchString(l) && inState:
			default:
				continue
			}
			found[m.Label] = true
		}
	}
	var out []string
	for _, m := range metroList {
		if found[m.Label] {
			out = append(out, m.Label)
		}
	}
	return out
}
