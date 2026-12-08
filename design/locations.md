# Locations and metros

## What it does

`metros(locations)` in `metros.go` returns which of the 12 metros a job is in: Bay Area, Chicago (metro area only), Seattle, Los Angeles, San Diego, Boston, New York, Austin, Denver, Portland, Washington DC and Salt Lake City. A job with no metro is dropped. Michigan and the rest of Illinois were removed on purpose.

## How a location string matches

Each metro has:

- **States:** for example `wa`, or `dc`/`va`/`md` for Washington DC.
- **Core cities:** count unless the string names a different state ("Seattle" counts, "Portland, ME" doesn't).
- **Suburbs:** only count when one of the metro's states is named, because the names repeat across states (Aurora IL vs CO, Lake Forest IL vs CA, Arlington VA vs TX, Vancouver WA vs BC, Kent WA vs OH).
- **Aliases:** "Bay Area", "Greater Boston", "Washington, DC". They follow the same state rule as core cities, so "Tampa Bay Area, FL" doesn't match.

`statesIn` finds state codes only after a comma or dash (so "in" and "or" aren't read as states), plus full state names. "Washington, DC" is handled before names so it isn't read as Washington state.

Strings are skipped entirely when they name a foreign country or start with a non-US iCIMS prefix like "IN-Telangana-Hyderabad".

## Bugs this design fixed

- "Berkeley, MO" was matched as the Bay Area by bare city name.
- "Medina, New York" and "Rochester, NY" matched New York City because the state name equals the city name. NYC now requires "New York, NY", "New York, New York", "New York City" or a borough.
- Israel's country code is IL, and "Milano MI" is Italy, so bare `il`/`mi` tokens were unsafe.

## Formats seen in the wild

"Chicago, IL", "Deerfield, Illinois", "United States - Illinois - Abbott Park", "US-IL-Niles", "USA - El Segundo, CA", "Seattle/Bellevue Area, WA", "San Francisco Bay Area, CA", "2 Locations" (Workday, needs a detail fetch).

## Changing metros

Edit `metroList`, add cases to `TestMetros`, update `METROS` in `docs/index.html` (chip order) and bump `filterVersion` in `main.go`.
