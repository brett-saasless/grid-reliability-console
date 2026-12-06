package sim

import (
	"reflect"
	"testing"

	"gridrc/internal/assert"
	"gridrc/internal/model"
	"gridrc/specs"
)

// defaultParams is the design of record a new workspace starts from.
func defaultParams(t *testing.T) map[string]float64 {
	t.Helper()
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	return sp.Defaults()
}

// fullRequest is the longest request a tenant may make: 4 h to 0 MW import.
func fullRequest() Scenario {
	return Scenario{HorizonMs: 60_000 + 14_400_000 + 600_000, DRStartMs: 60_000, DRDurationMs: 14_400_000, RecordEveryMs: 1000}
}

func TestLadderOnByDefault(t *testing.T) {
	p := defaultParams(t)
	if p[PLadderEnabled] != 1 {
		t.Fatalf("%s default = %v, want 1", PLadderEnabled, p[PLadderEnabled])
	}
	if p[PBESSPowerMW] != 70 || p[PSoCFloor] != 20 || p[PFlexLoadPercent] != 60 {
		t.Fatalf("defaults: battery %v MW, floor %v %%, flexible %v %%; want 70, 20, 60", p[PBESSPowerMW], p[PSoCFloor], p[PFlexLoadPercent])
	}
}

// A workspace saved before the one-story facts stores its own params; they
// run as stored, not as the new defaults.
func TestOldWorkspaceKeepsItsParams(t *testing.T) {
	p := testParams() // reserve 50, ladder 0, battery 75
	if p[PSoCFloor] != 50 || p[PLadderEnabled] != 0 || p[PBESSPowerMW] != 75 {
		t.Fatal("fixture is not an old workspace")
	}
	tr, err := Run(t.Context(), testBus, "ws.t.run.old-ws", p, longEvent(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if s := maxOf(tr.Channels["server_cap_mw"]) + maxOf(tr.Channels["cooling_shed_mw"]); s != 0 {
		t.Fatalf("stored ladder 0 but %g MW shed", s)
	}
	if f := tr.Channels["soc_floor_percent"][0]; f != 50 {
		t.Fatalf("floor %g %%, want the stored 50", f)
	}
	soc, imp, load := tr.Channels["soc_percent"], tr.Channels["grid_import_mw"], tr.Channels["building_load_mw"]
	reached := -1
	for i := range tr.T {
		if soc[i] <= 50.5 && tr.T[i] > 120_000 {
			reached = i
			break
		}
	}
	if reached < 0 {
		t.Fatal("SoC never reached the stored 50 % reserve in a 90 min event")
	}
	if soc[len(soc)-1] < 49 {
		t.Fatalf("SoC fell to %g %%, below the stored 50 %% floor", soc[len(soc)-1])
	}
	// Once at the floor, the battery stops and the grid carries the building.
	i := reached + 120
	if imp[i] < load[i]-2 {
		t.Fatalf("grid import %g MW at the floor, want the building load %g MW", imp[i], load[i])
	}
}

func TestFullRequestNoEarlyBreach(t *testing.T) {
	p := defaultParams(t)
	tr, err := Run(t.Context(), testBus, "ws.t.run.full", p, fullRequest(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, wholeEvent, tr, p); v != assert.Pass {
		t.Fatalf("4 h full request with the ladder on: %s", v)
	}
	// Import falls from the building load to the limit as the PCS ramps, which
	// takes seconds and is inside the 60 s deadline. Once the ramp is done,
	// import stays within the limit for the whole event.
	over := tr.Channels["dr_import_over_limit_mw"]
	for i, ts := range tr.T {
		if ts >= 65_000 && ts <= 60_000+14_400_000 && over[i] > 0 {
			t.Fatalf("import %g MW over the limit at %d s", over[i], ts/1000)
		}
	}
}

// importReturnsAtMin is the minute of the request at which grid import first
// rises more than 1 MW over the limit after the PCS ramp (the battery has
// run out of energy above its reserve), or -1 if it never does.
func importReturnsAtMin(tr *model.Trace) float64 {
	over := tr.Channels["dr_import_over_limit_mw"]
	for i, ts := range tr.T {
		if ts > 65_000 && over[i] > 1 {
			return float64(ts-60_000) / 60_000
		}
	}
	return -1
}

func TestLadderOffBreaches(t *testing.T) {
	p := defaultParams(t)
	p[PLadderEnabled] = 0
	tr, err := Run(t.Context(), testBus, "ws.t.run.full-off", p, fullRequest(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, wholeEvent, tr, p); v != assert.Fail {
		t.Fatalf("4 h full request, ladder off: %s, want fail", v)
	}
	// It fails for the stated reason: the battery reaches its reserve floor
	// and import returns over the limit before the 4 h end.
	floor := p[PSoCFloor]
	soc := tr.Channels["soc_percent"]
	if minSoC := minOf(soc); minSoC > floor+0.1 {
		t.Fatalf("lowest SoC %g %%, want the %g %% reserve floor reached", minSoC, floor)
	}
	if m := importReturnsAtMin(tr); m < 0 || m >= 240 {
		t.Fatalf("import returned over the limit at minute %g, want before the 240 min end", m)
	}
}

func minOf(xs []float64) float64 {
	m := xs[0]
	for _, x := range xs {
		m = min(m, x)
	}
	return m
}

// The figures the README, the AskMe pack and EXP-10/EXP-11's blast radii
// publish. If the sim moves, these fail and the text needs the new numbers.
func TestPublishedLadderFigures(t *testing.T) {
	near := func(name string, got, want, tol float64) {
		t.Helper()
		if got < 0 || got < want-tol || got > want+tol {
			t.Errorf("%s: minute %g, published figure is about %g (tolerance %g)", name, got, want, tol)
		}
	}
	run := func(key string, p map[string]float64, durMin int64, faults ...FaultSpec) *model.Trace {
		t.Helper()
		sc := fullRequest()
		sc.DRDurationMs = durMin * 60_000
		sc.HorizonMs = 60_000 + sc.DRDurationMs + 600_000
		sc.Faults = faults
		tr, err := Run(t.Context(), testBus, key, p, sc, 7)
		if err != nil {
			t.Fatal(err)
		}
		return tr
	}
	on := defaultParams(t)
	off := defaultParams(t)
	off[PLadderEnabled] = 0

	// Battery alone: about 144 min.
	near("battery alone", importReturnsAtMin(run("ws.t.fig.off", off, 240)), 144, 10)
	// Ladder reach, measured with a request longer than a tenant may make: about 280 min.
	near("ladder reach", importReturnsAtMin(run("ws.t.fig.reach", on, 330)), 280, 10)
	// Caps ignored, as EXP-11 seeds F-18 (from the request start for 2 h): about 180 min.
	ignored := FaultSpec{ID: "F-18", Kind: FPowerCapIgnored, Params: map[string]float64{"atS": 60, "durationMs": 7_200_000}}
	near("caps ignored", importReturnsAtMin(run("ws.t.fig.ign", on, 240, ignored)), 180, 10)

	// Where the ladder engages and what it reaches in the 4 h request: it
	// starts with the request, about 5 MW of cooling, about 25 of 30 MW of caps.
	tr := run("ws.t.fig.on", on, 240)
	cool, caps := tr.Channels["cooling_shed_mw"], tr.Channels["server_cap_mw"]
	engaged := -1.0
	for i, ts := range tr.T {
		if cool[i] > 0 || caps[i] > 0 {
			engaged = float64(ts-60_000) / 60_000
			break
		}
	}
	if engaged < 0 || engaged > 1 {
		t.Errorf("ladder engages at minute %g, published: as the request starts", engaged)
	}
	if c := maxOf(cool); c < 4.5 || c > 5.5 {
		t.Errorf("cooling shed %g MW, published about 5", c)
	}
	if c := maxOf(caps); c < 24 || c > 26 {
		t.Errorf("server caps %g MW, published about 25 of 30", c)
	}
}

// runOpp runs the default 4 h request with the given opportunistic load and
// ladder switch.
func runOpp(t *testing.T, id string, oppMW float64, ladder float64) (*model.Trace, map[string]float64) {
	t.Helper()
	p := defaultParams(t)
	p[POpportunisticLoadMW] = oppMW
	p[PLadderEnabled] = ladder
	tr, err := Run(t.Context(), testBus, "ws.t.run."+id, p, fullRequest(), 7)
	if err != nil {
		t.Fatal(err)
	}
	return tr, p
}

func TestOpportunisticCappedBeforeBattery(t *testing.T) {
	a, _ := runOpp(t, "opp-a", 4, 1)
	b, _ := runOpp(t, "opp-b", 0, 1)
	c, pc := runOpp(t, "opp-c", 4, 0)
	d, _ := runOpp(t, "opp-d", 0, 0)
	end := int64(60_000 + 14_400_000)
	checked, checkedC := 0, 0
	for i, ts := range a.T {
		if ts < 65_000 || ts > end {
			continue
		}
		checked++
		if d := a.Channels["bess_power_mw"][i] - b.Channels["bess_power_mw"][i]; d > 0.01 || d < -0.01 {
			t.Fatalf("t=%d s: battery %g MW with opportunistic load vs %g MW without", ts/1000, a.Channels["bess_power_mw"][i], b.Channels["bess_power_mw"][i])
		}
		if got := a.Channels["opportunistic_cap_mw"][i]; got != 4 {
			t.Fatalf("t=%d s: opportunistic_cap_mw = %g, want 4", ts/1000, got)
		}
		if got := b.Channels["opportunistic_cap_mw"][i]; got != 0 {
			t.Fatalf("t=%d s: run B opportunistic_cap_mw = %g, want 0", ts/1000, got)
		}
		if c.Channels["soc_percent"][i] <= pc[PSoCFloor]+0.5 {
			break // run C reached its reserve floor
		}
		checkedC++
		// With the ladder off nothing is capped. The battery is already at its
		// rating in both run C and run D (ladder off, no opportunistic load),
		// so the extra 4 MW lands on the grid, not the battery.
		if got := c.Channels["opportunistic_cap_mw"][i]; got != 0 {
			t.Fatalf("t=%d s: ladder off, opportunistic_cap_mw = %g, want 0", ts/1000, got)
		}
		if dl := c.Channels["building_load_mw"][i] - (d.Channels["building_load_mw"][i] + 4); dl > 0.01 || dl < -0.01 {
			t.Fatalf("t=%d s: ladder off, load %g MW, want the no-opportunistic run's %g + 4", ts/1000, c.Channels["building_load_mw"][i], d.Channels["building_load_mw"][i])
		}
		if db := c.Channels["bess_power_mw"][i] - d.Channels["bess_power_mw"][i]; db > 0.01 || db < -0.01 {
			t.Fatalf("t=%d s: ladder off, battery %g MW, want run D's %g (both at the rating)", ts/1000, c.Channels["bess_power_mw"][i], d.Channels["bess_power_mw"][i])
		}
		if di := c.Channels["grid_import_mw"][i] - (d.Channels["grid_import_mw"][i] + 4); di > 0.01 || di < -0.01 {
			t.Fatalf("t=%d s: ladder off, grid import %g MW, want run D's %g + 4", ts/1000, c.Channels["grid_import_mw"][i], d.Channels["grid_import_mw"][i])
		}
	}
	if checked == 0 || checkedC == 0 {
		t.Fatalf("no samples compared (%d, %d)", checked, checkedC)
	}
}

func TestOpportunisticDefaultIsInert(t *testing.T) {
	p := defaultParams(t)
	delete(p, POpportunisticLoadMW)
	a, err := Run(t.Context(), testBus, "ws.t.run.inert-a", p, fullRequest(), 7)
	if err != nil {
		t.Fatal(err)
	}
	p[POpportunisticLoadMW] = 0
	b, err := Run(t.Context(), testBus, "ws.t.run.inert-b", p, fullRequest(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.T, b.T) || !reflect.DeepEqual(a.Channels, b.Channels) {
		t.Fatal("absent key and 0 give different traces")
	}
}
