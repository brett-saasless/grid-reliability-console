package workspace

import (
	"testing"

	"gridrc/fixtures"
	"gridrc/internal/bus"
	"gridrc/internal/sim"
)

// EXP-1's design change is promoted as v2, and the seed's re-analyse then
// re-runs its fault run on v2, where it passes. Its blast radius quotes the
// v1 run that bore out the hypothesis. This pins those figures: on v1 the
// stale feed breaches the floor in 17 of 24 requests, down to 5.4 %, and the
// design change holds the floor in all 24.
func TestExp1OnV1BearsOutItsHypothesis(t *testing.T) {
	b, err := bus.Start()
	if err != nil {
		t.Fatal(err)
	}
	bun, err := ParseBundle(fixtures.SeedV1)
	if err != nil {
		t.Fatal(err)
	}
	s := bun.State.Clone()
	if p := s.Versions[1]; p.CauseRef != "EXP-1" {
		t.Fatalf("v2 is caused by %q, want EXP-1's promotion", p.CauseRef)
	}
	s.Versions = s.Versions[:1]
	e := s.Experiment("EXP-1")
	for _, c := range []struct {
		patched      bool
		fail         int
		minLo, minHi float64
	}{{false, 17, 5.3, 5.5}, {true, 0, 19.9, 20.1}} {
		in, _, err := experimentInput("t", s, e, c.patched)
		if err != nil {
			t.Fatal(err)
		}
		r, err := sim.RunExperiment(t.Context(), b, in, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range r.Assertions {
			if o.AssertionID == "AS-2" && (o.Fail != c.fail || o.Inconclusive != 0) {
				t.Errorf("v1 patched=%v AS-2 %+v, want %d of 24 failing", c.patched, o, c.fail)
			}
		}
		if m := r.Metrics.MinSoCPercent; m < c.minLo || m > c.minHi {
			t.Errorf("v1 patched=%v lowest SoC %g %%, want %g–%g", c.patched, m, c.minLo, c.minHi)
		}
	}
}
