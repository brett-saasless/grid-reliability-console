package sim

import (
	"math"
	"testing"
)

// The stale-feed run behind EXP-1: in a 4 h request the tenant ignores the
// server caps for the first 2 h, so the battery has to run down to its
// reserve, and the bridge stops publishing 30 min in. With no SoC samples and
// no PCS readback, the last SoC the EMS saw stays on its books.
func staleWhileCapsIgnored(stale bool) Scenario {
	sc := fullRequest()
	sc.Faults = []FaultSpec{{ID: "F-18", Kind: FPowerCapIgnored, Params: map[string]float64{"atS": 60, "durationMs": 7_200_000}}}
	if stale {
		sc.Faults = append(sc.Faults, FaultSpec{ID: "F-6", Kind: FSoCStale, Params: map[string]float64{"atS": 1800, "durationMs": 14_400_000}})
	}
	return sc
}

func TestStaleFeedRunsThroughTheReserve(t *testing.T) {
	p := defaultParams(t)
	tr, err := Run(t.Context(), testBus, "ws.t.run.stale", p, staleWhileCapsIgnored(true), 7)
	if err != nil {
		t.Fatal(err)
	}
	floor := p[PSoCFloor]
	if m := minOf(tr.Channels["soc_percent"]); m > floor-5 {
		t.Fatalf("lowest SoC %g %% with the feed stale, want well below the %g %% floor", m, floor)
	}
}

// With the freshness check on, the EMS treats a stale feed as unknown and
// estimates SoC from the power it commanded. It keeps the request going on
// that estimate and stops at the floor as it does with a working feed: it
// does not drop the request the moment the feed goes quiet.
func TestFreshnessCheckDeadReckonsFromCommandedPower(t *testing.T) {
	p := defaultParams(t)
	p[PFreshnessCheck] = 1
	tr, err := Run(t.Context(), testBus, "ws.t.run.stale-checked", p, staleWhileCapsIgnored(true), 7)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := Run(t.Context(), testBus, "ws.t.run.fresh-feed", defaultParams(t), staleWhileCapsIgnored(false), 7)
	if err != nil {
		t.Fatal(err)
	}
	floor := p[PSoCFloor]
	if m := minOf(tr.Channels["soc_percent"]); m < floor-0.1 {
		t.Fatalf("lowest SoC %g %% with the check on, want the %g %% floor held", m, floor)
	}
	got, want := importReturnsAtMin(tr), importReturnsAtMin(fresh)
	if want < 170 {
		t.Fatalf("working feed: import returned at minute %g, want the reserve reached near minute 180", want)
	}
	if math.Abs(got-want) > 1 {
		t.Fatalf("with the check on, import returned at minute %g; with a working feed at minute %g", got, want)
	}
}
