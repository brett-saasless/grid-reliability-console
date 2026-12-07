package sim

import (
	"math"
	"testing"
)

// The frozen-register run behind EXP-7: in a 4 h request the tenant ignores
// the server caps for the first 2 h, so the battery has to run down to its
// reserve, and the SoC register freezes 20 min in while its timestamps stay
// fresh.
func frozenWhileCapsIgnored(freeze bool) Scenario {
	sc := fullRequest()
	sc.Faults = []FaultSpec{{ID: "F-18", Kind: FPowerCapIgnored, Params: map[string]float64{"atS": 60, "durationMs": 7_200_000}}}
	if freeze {
		sc.Faults = append(sc.Faults, FaultSpec{ID: "F-7", Kind: FSoCFrozen, Params: map[string]float64{"atS": 1200, "durationMs": 14_400_000}})
	}
	return sc
}

func TestFrozenRegisterRunsThroughTheReserve(t *testing.T) {
	p := defaultParams(t)
	tr, err := Run(t.Context(), testBus, "ws.t.run.frozen", p, frozenWhileCapsIgnored(true), 7)
	if err != nil {
		t.Fatal(err)
	}
	floor := p[PSoCFloor]
	if m := minOf(tr.Channels["soc_percent"]); m > floor-5 {
		t.Fatalf("lowest SoC %g %% with the register frozen, want well below the %g %% floor", m, floor)
	}
}

// With the plausibility check on, the EMS falls back to the SoC it integrates
// from PCS readback. It keeps the request going on that estimate and stops at
// the floor exactly as it does with a working register: it does not drop the
// request the moment the register disagrees.
func TestPlausibilityCheckFallsBackToIntegratedSoC(t *testing.T) {
	p := defaultParams(t)
	p[PPlausibilityCheck] = 1
	tr, err := Run(t.Context(), testBus, "ws.t.run.frozen-checked", p, frozenWhileCapsIgnored(true), 7)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := Run(t.Context(), testBus, "ws.t.run.fresh", defaultParams(t), frozenWhileCapsIgnored(false), 7)
	if err != nil {
		t.Fatal(err)
	}
	floor := p[PSoCFloor]
	if m := minOf(tr.Channels["soc_percent"]); m < floor-0.1 {
		t.Fatalf("lowest SoC %g %% with the check on, want the %g %% floor held", m, floor)
	}
	got, want := importReturnsAtMin(tr), importReturnsAtMin(fresh)
	if want < 170 {
		t.Fatalf("fresh register: import returned at minute %g, want the reserve reached near minute 180", want)
	}
	if math.Abs(got-want) > 1 {
		t.Fatalf("with the check on, import returned at minute %g; with a working register at minute %g", got, want)
	}
}
