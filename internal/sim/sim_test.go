package sim

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"gridrc/internal/assert"
	"gridrc/internal/bus"
	"gridrc/internal/model"
)

func testParams() map[string]float64 {
	return map[string]float64{
		PITLoadMW: 50, PMechLoadMW: 20, PBESSPowerMW: 75, PBESSDurationH: 4, PInitialSoC: 80,
		PRampMWPerS: 35, PLVRTMaxMs: 500, PLVRTMinPU: 0.2, PRestoreMs: 40, PTripRecoveryMs: 5000,
		PGridForming: 1, PFreshnessCheck: 1, PPlausibilityCheck: 0, PRejectExpired: 0, PDedupe: 1, PImportMarginMW: 1,
		PAckTimeoutMs: 2000, PMaxRetries: 3, PPollIntervalMs: 1000,
		PHeatingCPerS: 0.012, PCoolingPerS: 0.0012, PAmbientC: 25, PBMSTripC: 55,
		PSoCFloor: 50, PFreshnessMs: 5000, PDRImportLimitMW: 0, PDRCurtailWithinMs: 60000, PRideThroughRestoreMs: 100,
		PToleranceRMSEPercent: 5,
		PFlexLoadPercent:      30, PLadderEnabled: 0, PCoolingShed: 25, PCoolingRampS: 60, PServerCapRampS: 10,
	}
}

var testBus *bus.Bus

func TestMain(m *testing.M) {
	b, err := bus.Start()
	if err != nil {
		panic(err)
	}
	testBus = b
	m.Run()
	b.Shutdown()
}

func drScenario(faults ...FaultSpec) Scenario {
	return Scenario{HorizonMs: 4_560_000, DRStartMs: 60_000, DRDurationMs: 3_600_000, Faults: faults, RecordEveryMs: 1000}
}

func eval(t *testing.T, a *model.Assertion, tr *model.Trace, p map[string]float64) string {
	t.Helper()
	r, err := assert.Evaluate(a, tr, p)
	if err != nil {
		t.Fatal(err)
	}
	return r.Verdict
}

var drImport = &model.Assertion{ID: "AS-1", Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1},
	DelayParamRef: PDRCurtailWithinMs, Response: model.Condition{Signal: "grid_import_mw", Op: "<=", ParamRef: PDRImportLimitMW, Value: 0}, HoldMs: 600_000}
var socFloor = &model.Assertion{ID: "AS-2", Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1},
	Response: model.Condition{Signal: "soc_percent", Op: ">=", ParamRef: PSoCFloor, Offset: -0.1}, HoldMs: 3_600_000} // the seed's AS-2 tolerance
var restore = &model.Assertion{ID: "AS-3", Trigger: model.Condition{Signal: "voltage_pu", Op: ">=", Value: 0.9},
	DelayParamRef: PRideThroughRestoreMs, Response: model.Condition{Signal: "grid_import_mw", Op: ">=", SignalRef: "firm_import_ref_mw", Factor: 0.9, Offset: -2}, HoldMs: 1000}
var postWindow = &model.Assertion{ID: "AS-4", Trigger: model.Condition{Signal: "dr_active", Op: "<", Value: 1},
	DelayBoundMs: 5000, Response: model.Condition{Signal: "bess_power_mw", Op: "<=", Value: 0.5}, HoldMs: 600_000}

func TestBaselineDRMeetsCurtailmentAndFloor(t *testing.T) {
	p := testParams()
	tr, err := Run(t.Context(), testBus, "ws.t.run.base", p, drScenario(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, drImport, tr, p); v != assert.Pass {
		t.Fatalf("DR curtailment: %s", v)
	}
	if v := eval(t, socFloor, tr, p); v != assert.Pass {
		t.Fatalf("SoC floor: %s", v)
	}
	if v := eval(t, postWindow, tr, p); v != assert.Pass {
		t.Fatalf("post window: %s", v)
	}
}

func TestDeterministicForSeed(t *testing.T) {
	p := testParams()
	sc := drScenario(FaultSpec{ID: "F", Kind: FSoCBias, Params: map[string]float64{"atS": 600, "durationMs": 600_000, "biasPercent": 5}})
	a, err := Run(t.Context(), testBus, "ws.t.run.d1", p, sc, 42)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Run(t.Context(), testBus, "ws.t.run.d2", p, sc, 42)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed produced different traces")
	}
	c, err := Run(t.Context(), testBus, "ws.t.run.d3", p, sc, 43)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(a.Channels["building_load_mw"], c.Channels["building_load_mw"]) {
		t.Fatal("different seeds produced identical load noise")
	}
}

func TestCanonicalDipRidesThroughAndLongDipTrips(t *testing.T) {
	p := testParams()
	dip := func(ms float64) Scenario {
		return Scenario{HorizonMs: 20_000, Faults: []FaultSpec{{ID: "F", Kind: FVoltageDip, Params: map[string]float64{"atS": 5, "durationMs": ms, "depthPU": 0.5}}}}
	}
	tr, err := Run(t.Context(), testBus, "ws.t.run.dip1", p, dip(150), 1)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, restore, tr, p); v != assert.Pass {
		t.Fatalf("0.5 pu 150 ms dip: %s", v)
	}
	tr, err = Run(t.Context(), testBus, "ws.t.run.dip2", p, dip(900), 1)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, restore, tr, p); v != assert.Fail {
		t.Fatalf("900 ms dip beyond LVRT capability should fail restore, got %s", v)
	}
}

func TestStaleTelemetryWithoutFreshnessCheckBreachesFloor(t *testing.T) {
	p := testParams()
	p[PFreshnessCheck] = 0
	p[PInitialSoC] = 70
	sc := drScenario(FaultSpec{ID: "F", Kind: FSoCStale, Params: map[string]float64{"atS": 600, "durationMs": 3_000_000}})
	tr, err := Run(t.Context(), testBus, "ws.t.run.stale", p, sc, 3)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, socFloor, tr, p); v != assert.Fail {
		t.Fatalf("expected floor breach without freshness check, got %s", v)
	}
	p[PFreshnessCheck] = 1
	tr, err = Run(t.Context(), testBus, "ws.t.run.stale2", p, sc, 3)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, socFloor, tr, p); v != assert.Pass {
		t.Fatalf("freshness check should protect the floor, got %s", v)
	}
}

func TestLateSetpointAfterWindowAndRejectExpired(t *testing.T) {
	p := testParams()
	sc := drScenario(FaultSpec{ID: "F", Kind: FSetpointLate, Params: map[string]float64{"atS": 60, "durationMs": 10_000, "delayMs": 3_700_000}})
	tr, err := Run(t.Context(), testBus, "ws.t.run.late", p, sc, 3)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, postWindow, tr, p); v != assert.Fail {
		t.Fatalf("late setpoint should discharge after window, got %s", v)
	}
	p[PRejectExpired] = 1
	tr, err = Run(t.Context(), testBus, "ws.t.run.late2", p, sc, 3)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, postWindow, tr, p); v != assert.Pass {
		t.Fatalf("reject-expired should stop post-window discharge, got %s", v)
	}
}

func TestSweepCapAndTimeout(t *testing.T) {
	if err := ValidateSweep(&model.Sweep{Runs: 201}); err == nil {
		t.Fatal("expected refusal past 200 runs")
	}
	if err := ValidateSweep(&model.Sweep{Runs: 10, Ranges: []model.SweepRange{{Target: "F-1.depthPU", Min: 0.1, Max: 1.2}}}); err == nil {
		t.Fatal("expected refusal outside realistic limits")
	}
	in := ExperimentInput{WorkspaceID: "t", RunKey: "to", Params: testParams(),
		Scenario: model.SimScenario{DRStartS: 60, DRDurationS: 3600, HorizonS: 4560},
		Sweep:    &model.Sweep{Runs: 50, Seed: 1}, Assertions: []*model.Assertion{drImport}}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	res, err := RunExperiment(ctx, testBus, in, nil)
	if !errors.Is(err, ErrIncomplete) || res != nil {
		t.Fatalf("want ErrIncomplete and no partial result, got %v, %v", res, err)
	}
}

func TestEmbeddedNATSHasNoListener(t *testing.T) {
	if testBus.Listening() {
		t.Fatal("embedded NATS must not open a network listener")
	}
}

func TestConcurrentRunsSamePrefixStayIsolated(t *testing.T) {
	p := testParams()
	sc := drScenario(FaultSpec{ID: "F", Kind: FSoCFrozen, Params: map[string]float64{"atS": 600, "durationMs": 3_000_000}})
	ref, err := Run(t.Context(), testBus, "ws.t.same", p, sc, 5)
	if err != nil {
		t.Fatal(err)
	}
	const workers = 3
	errs := make(chan error, workers)
	for range workers {
		go func() {
			tr, err := Run(t.Context(), testBus, "ws.t.same", p, sc, 5)
			if err == nil && !reflect.DeepEqual(tr, ref) {
				err = errors.New("trace diverged from the sequential run")
			}
			errs <- err
		}()
	}
	for range workers {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent run: %v", err)
		}
	}
}

// A 90-minute DR event outlasts the battery alone at a 50 % reserve; the
// curtailment ladder holds grid import at the limit for the whole event
// while firm IT load stays served; and when the tenant ignores the server
// power caps, cooling alone is not enough.
var wholeEvent = &model.Assertion{ID: "AS-9", Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1},
	DelayParamRef: PDRCurtailWithinMs, Response: model.Condition{Signal: "dr_import_over_limit_mw", Op: "<=", Value: 0}, HoldMs: 14_400_000}
var firmServed = &model.Assertion{ID: "AS-10", Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1},
	Response: model.Condition{Signal: "it_load_served_mw", Op: ">=", SignalRef: "firm_it_load_mw", Factor: 1}, HoldMs: 14_400_000}

func longEvent(faults ...FaultSpec) Scenario {
	return Scenario{HorizonMs: 14_580_000, DRStartMs: 60_000, DRDurationMs: 5_400_000, Faults: faults, RecordEveryMs: 1000}
}

func maxOf(xs []float64) float64 {
	m := xs[0]
	for _, x := range xs {
		m = max(m, x)
	}
	return m
}

func TestCurtailmentLadder(t *testing.T) {
	off := testParams()
	tr, err := Run(t.Context(), testBus, "ws.t.run.ladder-off", off, longEvent(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, wholeEvent, tr, off); v != assert.Fail {
		t.Fatalf("battery alone through a 90 min event: %s, want fail", v)
	}
	if s := maxOf(tr.Channels["server_cap_mw"]) + maxOf(tr.Channels["cooling_shed_mw"]); s != 0 {
		t.Fatalf("ladder off but %g MW shed", s)
	}

	on := testParams()
	on[PLadderEnabled] = 1
	tr, err = Run(t.Context(), testBus, "ws.t.run.ladder-on", on, longEvent(), 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []*model.Assertion{wholeEvent, firmServed, drImport} {
		if v := eval(t, a, tr, on); v != assert.Pass {
			t.Fatalf("ladder on, %s: %s", a.ID, v)
		}
	}
	cool, caps := maxOf(tr.Channels["cooling_shed_mw"]), maxOf(tr.Channels["server_cap_mw"])
	flexMW := on[PITLoadMW] * on[PFlexLoadPercent] / 100
	if cool < 4.9 || caps <= 0 || caps > flexMW {
		t.Fatalf("ladder order: cooling %g MW (want its 5 MW max first), caps %g MW (want some, at most the %g MW flexible share)", cool, caps, flexMW)
	}
	last := len(tr.T) - 1
	if tr.Channels["cooling_shed_mw"][last] != 0 || tr.Channels["server_cap_mw"][last] != 0 {
		t.Fatal("the ladder must release after the event")
	}

	tr, err = Run(t.Context(), testBus, "ws.t.run.ladder-ignored", on,
		longEvent(FaultSpec{ID: "F-18", Kind: FPowerCapIgnored, Params: map[string]float64{"atS": 60, "durationMs": 7_200_000}}), 7)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, wholeEvent, tr, on); v != assert.Fail {
		t.Fatalf("caps ignored: %s, want fail", v)
	}
	if c := maxOf(tr.Channels["server_cap_mw"]); c != 0 {
		t.Fatalf("caps ignored but %g MW capped", c)
	}
}

// The ladder's reach: with every rung shed, a 100 minute event holds and a
// 115 minute one outlasts the battery's energy above its reserve.
func TestCurtailmentLadderReach(t *testing.T) {
	p := testParams()
	p[PLadderEnabled] = 1
	for _, c := range []struct {
		minutes int64
		want    string
	}{{100, assert.Pass}, {115, assert.Fail}} {
		sc := longEvent()
		sc.DRDurationMs = c.minutes * 60_000
		sc.HorizonMs = sc.DRStartMs + 60_000 + 14_400_000 + 60_000
		tr, err := Run(t.Context(), testBus, "ws.t.run.reach", p, sc, 7)
		if err != nil {
			t.Fatal(err)
		}
		if v := eval(t, wholeEvent, tr, p); v != c.want {
			t.Fatalf("%d min event with the ladder: %s, want %s", c.minutes, v, c.want)
		}
	}
}
