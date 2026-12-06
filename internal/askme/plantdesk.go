package askme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// plantDeskFiles are the Plant Desk inputs the knowledge pack reads. The
// public mirror may ship without pm/; the tests skip when any is missing.
var plantDeskFiles = []string{"pm/README.md", "pm/src/engine/sources.ts", "pm/src/engine/rules.ts", "pm/src/data/commercial.ts", "pm/public/data/sre-snapshot.json"}

// pst is the zone every time in the pack is shown in, all year round.
var pst = time.FixedZone("PST", -8*3600)

var sourceCall = regexp.MustCompile(`\b(sourced|assumption)\(`)

// ruleEntry matches one rule in pm/src/engine/rules.ts:
// NAME: r(value, "unit", "SOURCE_ID"),
var ruleEntry = regexp.MustCompile(`(?m)^\s*\w+: r\((-?[\d.]+), "([^"]+)", "(\w+)"\)`)

// plantDeskRules reads the engine's rule values from rules.ts, keyed by the
// source each cites. A rule of any other shape is an error.
func plantDeskRules(root string) (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "pm/src/engine/rules.ts"))
	if err != nil {
		return nil, err
	}
	src := string(raw)
	m := ruleEntry.FindAllStringSubmatch(src, -1)
	if n := strings.Count(src, ": r("); n != len(m) {
		return nil, fmt.Errorf("plant desk rules: %d rules in rules.ts, %d of a known shape", n, len(m))
	}
	vals := make(map[string]string, len(m))
	for _, r := range m {
		if _, dup := vals[r[3]]; dup {
			return nil, fmt.Errorf("plant desk rules: two rules cite %s", r[3])
		}
		vals[r[3]] = r[1] + " " + r[2]
	}
	return vals, nil
}

// plantDeskSources renders Plant Desk's source list, one line per entry in
// file order, read from the sourced(...) and assumption(...) calls in
// pm/src/engine/sources.ts. A call of any other shape is an error, so a
// change of format fails loudly instead of dropping entries.
func plantDeskSources(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "pm/src/engine/sources.ts"))
	if err != nil {
		return "", err
	}
	src := string(raw)
	start := strings.Index(src, "const list")
	if start < 0 {
		return "", fmt.Errorf("plant desk sources: no `const list` in sources.ts")
	}
	vals, err := plantDeskRules(root)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("Every constant Plant Desk's engine uses, its value, and where it comes from (generated from pm/src/engine/sources.ts and pm/src/engine/rules.ts). Entries with no value are assumptions the engine applies elsewhere. Sourced entries carry a date and link and are flagged unverified where nobody has checked them against the source; assumptions are the engine's own.\n\n")
	body := src[start:]
	for _, loc := range sourceCall.FindAllStringSubmatchIndex(body, -1) {
		kind := body[loc[2]:loc[3]]
		args, err := callArgs(body[loc[1]:])
		if err != nil {
			return "", fmt.Errorf("plant desk sources: %s call at offset %d: %w", kind, start+loc[0], err)
		}
		line, err := sourceLine(kind, args)
		if err != nil {
			return "", fmt.Errorf("plant desk sources: %s call at offset %d: %w", kind, start+loc[0], err)
		}
		id := args[0].s
		if v, ok := vals[id]; ok {
			line = strings.Replace(line, "- "+id+": ", "- "+id+": "+v+" — ", 1)
			delete(vals, id)
		}
		b.WriteString(line)
	}
	for id := range vals {
		return "", fmt.Errorf("plant desk sources: rule cites %s, which sources.ts does not list", id)
	}
	return b.String(), nil
}

// arg is one literal argument: a string, or a boolean when isBool is set.
type arg struct {
	s      string
	b      bool
	isBool bool
}

// callArgs reads the arguments of a call up to its closing parenthesis.
// Only double-quoted strings and true/false are accepted.
func callArgs(s string) ([]arg, error) {
	var out []arg
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ',':
			i++
		case c == ')':
			return out, nil
		case c == '"':
			var v strings.Builder
			j := i + 1
			for ; j < len(s) && s[j] != '"'; j++ {
				if s[j] == '\\' && j+1 < len(s) {
					j++
				}
				v.WriteByte(s[j])
			}
			if j >= len(s) {
				return nil, fmt.Errorf("unterminated string")
			}
			out = append(out, arg{s: v.String()})
			i = j + 1
		case strings.HasPrefix(s[i:], "true"):
			out = append(out, arg{b: true, isBool: true})
			i += 4
		case strings.HasPrefix(s[i:], "false"):
			out = append(out, arg{isBool: true})
			i += 5
		default:
			return nil, fmt.Errorf("unexpected %q in arguments", s[i:min(len(s), i+20)])
		}
	}
	return nil, fmt.Errorf("no closing parenthesis")
}

// sourceLine renders sourced(id, title, url, date, verified[, note]) or
// assumption(id, note[, title]).
func sourceLine(kind string, a []arg) (string, error) {
	strs := func(idx ...int) bool {
		for _, i := range idx {
			if a[i].isBool {
				return false
			}
		}
		return true
	}
	switch kind {
	case "sourced":
		if (len(a) != 5 && len(a) != 6) || !strs(0, 1, 2, 3) || !a[4].isBool || (len(a) == 6 && !strs(5)) {
			return "", fmt.Errorf("want sourced(id, title, url, date, verified[, note])")
		}
		line := fmt.Sprintf("- %s: sourced — %s (%s) %s", a[0].s, a[1].s, a[3].s, a[2].s)
		if !a[4].b {
			line += " — unverified"
		}
		if len(a) == 6 {
			line += " — " + a[5].s
		}
		return line + "\n", nil
	case "assumption":
		if (len(a) != 2 && len(a) != 3) || !strs(0, 1) || (len(a) == 3 && !strs(2)) {
			return "", fmt.Errorf("want assumption(id, note[, title])")
		}
		return fmt.Sprintf("- %s: assumption — %s\n", a[0].s, a[1].s), nil
	}
	return "", fmt.Errorf("unknown call %q", kind)
}

// plantDeskSnapshot is the part of pm/public/data/sre-snapshot.json the
// pack lists.
type plantDeskSnapshot struct {
	State struct {
		Meta struct {
			Name       string `json:"name"`
			Company    string `json:"company"`
			PlanAsOfMs int64  `json:"planAsOfMs"`
		} `json:"meta"`
		Sites []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Utility string `json:"utility"`
			Status  string `json:"status"`
		} `json:"sites"`
		Buildings []struct {
			ID            string  `json:"id"`
			SiteID        string  `json:"siteId"`
			Name          string  `json:"name"`
			ITLoadMW      float64 `json:"itLoadMW"`
			BessPowerMW   float64 `json:"bessPowerMW"`
			BessDurationH float64 `json:"bessDurationH"`
			Status        string  `json:"status"`
		} `json:"buildings"`
		PlanDesk struct {
			Sites map[string]struct {
				InterconnectMW float64 `json:"interconnectMW"`
				GridWaitMonths float64 `json:"gridWaitMonths"`
				Policy         string  `json:"policy"`
				Tariff         *struct {
					Name                string  `json:"name"`
					ThresholdMW         float64 `json:"thresholdMW"`
					MinDemandPct        float64 `json:"minDemandPct"`
					TermYears           float64 `json:"termYears"`
					FlexWaitMonthsSaved float64 `json:"flexWaitMonthsSaved"`
				} `json:"largeLoadTariff"`
			} `json:"sites"`
			Cooling   map[string]string `json:"cooling"`
			Tenancies []struct {
				TenantID   string `json:"tenantId"`
				BuildingID string `json:"buildingId"`
				Load       struct {
					FirmMW float64 `json:"firmMW"`
					FlexMW float64 `json:"flexMW"`
				} `json:"load"`
				UsedMW struct {
					FirmMW float64 `json:"firmMW"`
					FlexMW float64 `json:"flexMW"`
				} `json:"usedMW"`
				Chip            string  `json:"chip"`
				OpportunisticMW float64 `json:"opportunisticMW"`
			} `json:"tenancies"`
			CurtailmentEvents []struct {
				ID          string             `json:"id"`
				SiteID      string             `json:"siteId"`
				StartMs     int64              `json:"startMs"`
				RequestedMW float64            `json:"requestedMW"`
				DurationMin float64            `json:"durationMin"`
				Served      map[string]float64 `json:"served"`
			} `json:"curtailmentEvents"`
		} `json:"planDesk"`
	} `json:"state"`
}

var (
	tenantEntry   = regexp.MustCompile(`id: "([^"]+)",\s*name: "([^"]+)"`)
	tenantOpp     = regexp.MustCompile(`opportunistic: \{ mw: ([\d.]+), availabilityPct: ([\d.]+) \}`)
	prospectEntry = regexp.MustCompile(`id: "([^"]+)",\s*customer: "([^"]+)",\s*siteId: "([^"]+)",\s*itMW: (\d+)`)
)

// plantDeskSeed renders the plan every Plant Desk visitor starts from:
// sites, buildings, tenants, tenancies, prospects and curtailment events,
// one line each, sorted by ID. It reads the snapshot and commercial.ts, so
// it follows whatever numbers they hold.
func plantDeskSeed(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "pm/public/data/sre-snapshot.json"))
	if err != nil {
		return "", err
	}
	var snap plantDeskSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return "", fmt.Errorf("plant desk seed: %w", err)
	}
	comm, err := os.ReadFile(filepath.Join(root, "pm/src/data/commercial.ts"))
	if err != nil {
		return "", err
	}
	tenantsSrc, err := arrayBody(string(comm), "TENANTS")
	if err != nil {
		return "", err
	}
	prospectsSrc, err := arrayBody(string(comm), "PROSPECTS")
	if err != nil {
		return "", err
	}
	st := snap.State
	pd := st.PlanDesk

	var b strings.Builder
	fmt.Fprintf(&b, "The plan every Plant Desk visitor starts from (generated from pm/public/data/sre-snapshot.json and pm/src/data/commercial.ts): %s, %s, as of %s. Company, sites, utilities, tenants and prospects are fictional. Plant Desk keeps a visitor's edits in their browser: AskMe cannot see them.\n", st.Meta.Name, st.Meta.Company, pstTime(st.Meta.PlanAsOfMs))

	var lines []string
	section := func(title string) {
		sort.Strings(lines)
		fmt.Fprintf(&b, "\n## %s\n\n%s", title, strings.Join(lines, ""))
		lines = nil
	}

	for _, s := range st.Sites {
		line := fmt.Sprintf("- %s %s: %s, %s", s.ID, s.Name, s.Utility, s.Status)
		if p, ok := pd.Sites[s.ID]; ok {
			line += fmt.Sprintf("; interconnect %s MW, grid wait %s months, policy %s", num(p.InterconnectMW), num(p.GridWaitMonths), p.Policy)
			if tf := p.Tariff; tf != nil {
				line += fmt.Sprintf("; tariff %s: above %s MW, minimum demand %s%% for %s years, flexible load connects %s months sooner", tf.Name, num(tf.ThresholdMW), num(tf.MinDemandPct), num(tf.TermYears), num(tf.FlexWaitMonthsSaved))
			}
		}
		lines = append(lines, line+"\n")
	}
	section("Sites")

	contracted, opp := map[string]float64{}, map[string]float64{}
	for _, t := range pd.Tenancies {
		contracted[t.BuildingID] += t.Load.FirmMW + t.Load.FlexMW
		opp[t.BuildingID] += t.OpportunisticMW
	}
	for _, bl := range st.Buildings {
		line := fmt.Sprintf("- %s %s (%s): %s; IT load %s MW, battery %s MW for %s h", bl.ID, bl.Name, bl.SiteID, bl.Status, num(bl.ITLoadMW), num(bl.BessPowerMW), num(bl.BessDurationH))
		if c, ok := pd.Cooling[bl.ID]; ok {
			line += ", cooling " + c
		}
		if c, ok := contracted[bl.ID]; ok {
			line += fmt.Sprintf("; contracted %s MW firm and flexible, opportunistic %s MW", num(c), num(opp[bl.ID]))
		}
		lines = append(lines, line+"\n")
	}
	section("Buildings")

	names := map[string]string{}
	avail := map[string]string{}
	entries := tenantEntry.FindAllStringSubmatchIndex(tenantsSrc, -1)
	for i, ix := range entries {
		end := len(tenantsSrc)
		if i+1 < len(entries) {
			end = entries[i+1][0]
		}
		id := tenantsSrc[ix[2]:ix[3]]
		if o := tenantOpp.FindStringSubmatch(tenantsSrc[ix[0]:end]); o != nil {
			avail[id] = o[2]
		}
	}
	for _, m := range tenantEntry.FindAllStringSubmatch(tenantsSrc, -1) {
		names[m[1]] = m[2]
		lines = append(lines, fmt.Sprintf("- %s %s\n", m[1], m[2]))
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("plant desk seed: no tenants found in commercial.ts")
	}
	section("Tenants")

	for _, t := range pd.Tenancies {
		name := names[t.TenantID]
		if name == "" {
			name = t.TenantID
		}
		line := fmt.Sprintf("- %s %s in %s: firm %s MW (using %s), flexible %s MW (using %s), chip %s", t.TenantID, name, t.BuildingID, num(t.Load.FirmMW), num(t.UsedMW.FirmMW), num(t.Load.FlexMW), num(t.UsedMW.FlexMW), t.Chip)
		if t.OpportunisticMW > 0 {
			line += fmt.Sprintf(", opportunistic %s MW", num(t.OpportunisticMW))
			if a, ok := avail[t.TenantID]; ok {
				line += fmt.Sprintf(" at %s%% availability", a)
			}
		}
		lines = append(lines, line+"\n")
	}
	section("Tenancies (contracted and used MW)")

	for _, m := range prospectEntry.FindAllStringSubmatch(prospectsSrc, -1) {
		lines = append(lines, fmt.Sprintf("- %s %s: %s MW IT at %s\n", m[1], m[2], m[4], m[3]))
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("plant desk seed: no prospects found in commercial.ts")
	}
	section("Prospects")

	for _, e := range pd.CurtailmentEvents {
		keys := make([]string, 0, len(e.Served))
		for k := range e.Served {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%s %s", k, num(e.Served[k]))
		}
		lines = append(lines, fmt.Sprintf("- %s %s %s: requested %s MW for %s min; served (MW) %s\n", e.ID, e.SiteID, pstTime(e.StartMs), num(e.RequestedMW), num(e.DurationMin), strings.Join(parts, ", ")))
	}
	section("Curtailment events")
	return b.String(), nil
}

// arrayBody returns the source of `export const NAME ... = [ ... ];`.
func arrayBody(src, name string) (string, error) {
	i := strings.Index(src, "const "+name)
	if i < 0 {
		return "", fmt.Errorf("plant desk seed: no %s in commercial.ts", name)
	}
	j := strings.Index(src[i:], "\n];")
	if j < 0 {
		return "", fmt.Errorf("plant desk seed: %s array not closed", name)
	}
	return src[i : i+j], nil
}

func pstTime(ms int64) string {
	return time.UnixMilli(ms).In(pst).Format("2006-01-02 15:04 PST")
}

func num(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
