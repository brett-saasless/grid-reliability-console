package model

import (
	"fmt"
	"sort"
)

// Trace is columnar time-series data. T is milliseconds since trace start;
// values use sample-and-hold semantics between samples.
type Trace struct {
	ID       string               `json:"id"`
	T        []int64              `json:"tMs"`
	Channels map[string][]float64 `json:"channels"`
	Units    map[string]string    `json:"units"`
}

// NewTrace creates an empty trace with the given channels and units.
func NewTrace(id string, units map[string]string) *Trace {
	ch := make(map[string][]float64, len(units))
	for k := range units {
		ch[k] = nil
	}
	return &Trace{ID: id, Channels: ch, Units: units}
}

// Append adds one sample. A channel missing from vals is recorded as 0,
// so callers should supply every channel.
func (t *Trace) Append(ms int64, vals map[string]float64) {
	t.T = append(t.T, ms)
	for k := range t.Channels {
		t.Channels[k] = append(t.Channels[k], vals[k])
	}
}

// Len is the number of samples.
func (t *Trace) Len() int { return len(t.T) }

// Validate checks the trace is well-formed: monotonic time and equal-length channels.
func (t *Trace) Validate() error {
	for i := 1; i < len(t.T); i++ {
		if t.T[i] <= t.T[i-1] {
			return fmt.Errorf("trace %s: time not strictly increasing at sample %d", t.ID, i)
		}
	}
	for k, v := range t.Channels {
		if len(v) != len(t.T) {
			return fmt.Errorf("trace %s: channel %s has %d samples, want %d", t.ID, k, len(v), len(t.T))
		}
		if _, ok := t.Units[k]; !ok {
			return fmt.Errorf("trace %s: channel %s has no unit", t.ID, k)
		}
	}
	return nil
}

// At returns channel ch at time ms under sample-and-hold.
func (t *Trace) At(ch string, ms int64) (float64, bool) {
	v, ok := t.Channels[ch]
	if !ok || len(t.T) == 0 || ms < t.T[0] {
		return 0, false
	}
	// The sample in force is the last one at or before ms.
	i := sort.Search(len(t.T), func(k int) bool { return t.T[k] > ms }) - 1
	return v[i], true
}
