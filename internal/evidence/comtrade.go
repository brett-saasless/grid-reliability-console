package evidence

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"gridrc/internal/model"
)

// COMTRADE writes a trace as IEEE C37.111-2013 ASCII (.cfg and .dat), the
// way fault-recorder data is exchanged (brief R28, Q1-EN-06). Analog
// channels are stored as scaled integers: value = a*raw + b. Timestamps in
// the .dat are microseconds since the first sample.
func COMTRADE(t *model.Trace, station string, startUTC string) (cfg, dat string) {
	chs := make([]string, 0, len(t.Channels))
	for c := range t.Channels {
		chs = append(chs, c)
	}
	sort.Strings(chs)
	type scale struct{ a, b float64 }
	sc := make([]scale, len(chs))
	for i, c := range chs {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, v := range t.Channels[c] {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
		a := (hi - lo) / 60000
		if a == 0 {
			a = 1e-6
		}
		sc[i] = scale{a: a, b: (hi + lo) / 2}
	}
	var cb strings.Builder
	fmt.Fprintf(&cb, "%s,%s,2013\r\n", station, t.ID)
	fmt.Fprintf(&cb, "%d,%dA,0D\r\n", len(chs), len(chs))
	for i, c := range chs {
		fmt.Fprintf(&cb, "%d,%s,,,%s,%.9g,%.9g,0,-99999,99999,1,1,P\r\n", i+1, c, t.Units[c], sc[i].a, sc[i].b)
	}
	cb.WriteString("60\r\n0\r\n0,")
	fmt.Fprintf(&cb, "%d\r\n", t.Len())
	fmt.Fprintf(&cb, "%s\r\n%s\r\nASCII\r\n1\r\n0,0\r\n0,0\r\n", startUTC, startUTC)
	var db strings.Builder
	t0 := t.T[0]
	for i, ms := range t.T {
		fmt.Fprintf(&db, "%d,%d", i+1, (ms-t0)*1000)
		for k, c := range chs {
			raw := math.Round((t.Channels[c][i] - sc[k].b) / sc[k].a)
			fmt.Fprintf(&db, ",%d", int64(raw))
		}
		db.WriteString("\r\n")
	}
	return cb.String(), db.String()
}

// ParseCOMTRADE reads the analog channels of an ASCII COMTRADE pair.
func ParseCOMTRADE(cfg, dat string) (*model.Trace, error) {
	lines := splitLines(cfg)
	if len(lines) < 3 {
		return nil, fmt.Errorf("cfg too short")
	}
	counts := strings.Split(lines[1], ",")
	if len(counts) < 2 {
		return nil, fmt.Errorf("cfg line 2: want total,nA,nD")
	}
	na, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(counts[1]), "A"))
	if err != nil || na < 1 || len(lines) < 2+na {
		return nil, fmt.Errorf("cfg line 2: bad analog channel count %q", counts[1])
	}
	type ch struct {
		name, unit string
		a, b       float64
	}
	chans := make([]ch, na)
	units := map[string]string{}
	for i := 0; i < na; i++ {
		f := strings.Split(lines[2+i], ",")
		if len(f) < 7 {
			return nil, fmt.Errorf("cfg channel %d: too few fields", i+1)
		}
		a, err1 := strconv.ParseFloat(strings.TrimSpace(f[5]), 64)
		b, err2 := strconv.ParseFloat(strings.TrimSpace(f[6]), 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("cfg channel %d: bad scale", i+1)
		}
		unit := strings.TrimSpace(f[4])
		if unit == "" {
			return nil, fmt.Errorf("cfg channel %d (%s): no unit", i+1, f[1])
		}
		chans[i] = ch{name: strings.TrimSpace(f[1]), unit: unit, a: a, b: b}
		units[chans[i].name] = unit
	}
	tr := model.NewTrace("import", units)
	for n, l := range splitLines(dat) {
		f := strings.Split(l, ",")
		if len(f) < 2+na {
			return nil, fmt.Errorf("dat line %d: want %d fields", n+1, 2+na)
		}
		us, err := strconv.ParseInt(strings.TrimSpace(f[1]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("dat line %d: bad timestamp", n+1)
		}
		vals := map[string]float64{}
		for i, c := range chans {
			raw, err := strconv.ParseFloat(strings.TrimSpace(f[2+i]), 64)
			if err != nil {
				return nil, fmt.Errorf("dat line %d channel %s: bad value", n+1, c.name)
			}
			vals[c.name] = c.a*raw + c.b
		}
		tr.Append(us/1000, vals)
	}
	return tr, nil
}

// ParseTraceCSV reads a CSV with a header "t_ms,<channel> [unit],...".
func ParseTraceCSV(data string) (*model.Trace, error) {
	recs, err := csv.NewReader(bytes.NewReader([]byte(data))).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) < 2 || len(recs[0]) < 2 || strings.TrimSpace(recs[0][0]) != "t_ms" {
		return nil, fmt.Errorf("first column must be t_ms, then channels named \"name [unit]\"")
	}
	names := make([]string, len(recs[0])-1)
	units := map[string]string{}
	for i, h := range recs[0][1:] {
		name, unit, ok := strings.Cut(strings.TrimSpace(h), " [")
		if !ok || !strings.HasSuffix(unit, "]") {
			return nil, fmt.Errorf("column %q has no unit; write it as \"name [unit]\"", h)
		}
		names[i] = name
		units[name] = strings.TrimSuffix(unit, "]")
	}
	tr := model.NewTrace("import", units)
	for n, r := range recs[1:] {
		ms, err := strconv.ParseInt(strings.TrimSpace(r[0]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("row %d: bad t_ms", n+2)
		}
		vals := map[string]float64{}
		for i, name := range names {
			v, err := strconv.ParseFloat(strings.TrimSpace(r[i+1]), 64)
			if err != nil {
				return nil, fmt.Errorf("row %d column %s: bad value", n+2, name)
			}
			vals[name] = v
		}
		tr.Append(ms, vals)
	}
	return tr, nil
}

func splitLines(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}
