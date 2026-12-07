package seedgen

import (
	"bytes"
	"encoding/json"
	"math"

	"gridrc/internal/model"
)

// SharedFact is one number or name both apps use. The file built from these is
// testdata/shared-facts.v1.json, and each app carries a generated copy.
type SharedFact struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Value   any    `json:"value"`
	Unit    string `json:"unit"`
	Source  string `json:"source"`
	IfWrong string `json:"ifWrong"`
}

// The single Go definition of the facts the seed does not carry.
const (
	TariffName                = "Tessel River Large Load Service (fictional)"
	tariffThresholdMW         = 20
	tariffMinDemandPct        = 80
	tariffTermYears           = 10
	tariffFlexWaitMonthsSaved = 9
	requestMaxDurationMin     = 240
	requestResponseWithinS    = 60
	opportunisticAvailMinPct  = 95
	opportunisticAvailMaxPct  = 99
	peakTrimShare             = 0.5
	peakTrimHours             = 4
	batteryReservePct         = 20
)

const (
	sourced = "sourced"
	assumed = "assumed"
)

func round3(x float64) float64 { return math.Round(x*1000) / 1000 }

// SharedFacts lists the shared facts in a fixed order.
func SharedFacts(st *model.State) []SharedFact {
	var out []SharedFact
	add := func(id, label string, v any, unit, source, ifWrong string) {
		out = append(out, SharedFact{ID: id, Label: label, Value: v, Unit: unit, Source: source, IfWrong: ifWrong})
	}
	for _, s := range st.Sites {
		add("site."+s.ID+".name", s.ID+" name", s.Name, "", assumed, "Only the label changes; no figure depends on a name.")
	}
	src := func(b *model.Building) string {
		if b.Status == "lab" {
			return assumed
		}
		return sourced
	}
	for _, b := range st.Buildings {
		add("building."+b.ID+".itMW", b.ID+" IT load", b.ITLoadMW, "MW", src(b),
			"The building's firm and flexible capacity, and every metric built on them, move with it.")
	}
	for _, b := range st.Buildings {
		add("building."+b.ID+".mechMW", b.ID+" other (mechanical) load", b.MechLoadMW, "MW", src(b),
			"The feed the building needs, and so the site's spare grid capacity, move with it.")
	}
	for _, b := range st.Buildings {
		add("building."+b.ID+".feedMW", b.ID+" grid feed (IT + other)", round3(b.ITLoadMW+b.MechLoadMW), "MW", src(b),
			"Whether a new request fits the grid connection changes.")
	}
	const batteryWrong = "How long a flexibility request can run on the battery alone, and the extra firm capacity from peak trimming, change."
	for _, b := range st.Buildings {
		add("battery."+b.ID+".mw", b.ID+" battery power", b.BESSPowerMW, "MW", src(b), batteryWrong)
		add("battery."+b.ID+".mwh", b.ID+" battery energy", round3(b.BESSPowerMW*b.BESSDurationH), "MWh", src(b), batteryWrong)
	}
	add("battery.reservePct", "Battery backup reserve held during a request", batteryReservePct, "%", assumed,
		"A larger reserve gives a request less battery and lowers the extra firm capacity from peak trimming; a smaller one weakens backup.")
	const tariffWrong = "Which requests carry the tariff's commitment, and how much sooner flexible load connects, change."
	add("tariff.SITE-2.name", "SITE-2 large-load tariff", TariffName, "", assumed, tariffWrong)
	add("tariff.SITE-2.thresholdMW", "Tariff applies above", tariffThresholdMW, "MW", assumed, tariffWrong)
	add("tariff.SITE-2.minDemandPct", "Tariff minimum demand", tariffMinDemandPct, "%", assumed, tariffWrong)
	add("tariff.SITE-2.termYears", "Tariff term", tariffTermYears, "years", assumed, tariffWrong)
	add("tariff.SITE-2.flexWaitMonthsSaved", "Grid wait saved for flexible load", tariffFlexWaitMonthsSaved, "months", assumed, tariffWrong)
	add("request.maxDurationMin", "Longest flexibility request", requestMaxDurationMin, "min", assumed,
		"Longer requests drain the battery further, so more of the work moves to cooling and server caps.")
	add("request.responseWithinS", "Time to cut grid draw after the utility signal", requestResponseWithinS, "s", sourced,
		"A shorter deadline makes the battery's ramp the limit; a longer one eases every test.")
	const oppWrong = "The opportunistic tier's promise changes; firm and flexible capacity do not."
	add("opportunistic.availabilityMinPct", "Opportunistic tier availability, low", opportunisticAvailMinPct, "%", assumed, oppWrong)
	add("opportunistic.availabilityMaxPct", "Opportunistic tier availability, high", opportunisticAvailMaxPct, "%", assumed, oppWrong)
	const trimWrong = "The extra firm capacity from peak trimming on every site changes."
	add("peakTrim.share", "Share of non-IT load the battery carries at the peak", peakTrimShare, "share", assumed, trimWrong)
	add("peakTrim.hours", "Hours the battery carries it", peakTrimHours, "h", assumed, trimWrong)
	return out
}

const (
	sharedFactsJSONPath = "testdata/shared-facts.v1.json"
	sharedFactsWebPath  = "web/src/sharedFacts.gen.ts"
	sharedFactsPMPath   = "pm/src/data/sharedFacts.gen.ts"
)

// SharedFactsFiles returns the three generated files, keyed by repo-relative path.
func SharedFactsFiles(st *model.State) (map[string][]byte, error) {
	file := struct {
		Schema string       `json:"schema"`
		Note   string       `json:"note"`
		Facts  []SharedFact `json:"facts"`
	}{
		Schema: "shared-facts.v1",
		Note:   "Facts the console and Plant Desk both use. Generated by make seed from internal/seedgen/sharedfacts.go; do not edit. Each app carries a copy, and a test fails if they disagree.",
		Facts:  SharedFacts(st),
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(file); err != nil {
		return nil, err
	}
	js := buf.Bytes() // ends with a newline
	ts := func() []byte {
		head := "// Generated by make seed from testdata/shared-facts.v1.json; do not edit.\nimport type { SharedFactsFile } from \"./sharedFacts\";\n\nexport const SHARED_FACTS: SharedFactsFile = "
		return []byte(head + string(bytes.TrimRight(js, "\n")) + ";\n")
	}
	return map[string][]byte{
		sharedFactsJSONPath: js,
		sharedFactsWebPath:  ts(),
		sharedFactsPMPath:   ts(),
	}, nil
}
