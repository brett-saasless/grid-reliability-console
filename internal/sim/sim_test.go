package sim

import (
	"context"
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
		PAckTimeoutMs: 2000, PMaxRetries: 3, PRetryIntervalMs: 1000, PPollIntervalMs: 1000,
		PHeatingCPerS: 0.012, PCoolingPerS: 0.0012, PAmbientC: 25, PBMSTripC: 55,
		PSoCFloor: 50, PFreshnessMs: 5000, PDRImportLimitMW: 0, PDRCurtailWithinMs: 60000, PRideThroughRestoreMs: 100,
		PToleranceRMSEPercent: 5,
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
	Response: model.Condition{Signal: "soc_percent", Op: ">=", ParamRef: PSoCFloor}, HoldMs: 3_600_000}
var restore = &model.Assertion{ID: "AS-3", Trigger: model.Condition{Signal: "voltage_pu", Op: ">=", Value: 0.9},
	DelayParamRef: PRideThroughRestoreMs, Response: model.Condition{Signal: "grid_import_mw", Op: ">=", SignalRef: "firm_import_ref_mw", Factor: 0.9, Offset: -2}, HoldMs: 1000}
var postWindow = &model.Assertion{ID: "AS-4", Trigger: model.Condition{Signal: "dr_active", Op: "<", Value: 1},
	DelayBoundMs: 5000, Response: model.Condition{Signal: "bess_power_mw", Op: "<=", Value: 0.5}, HoldMs: 600_000}

func TestBaselineDRMeetsCurtailmentAndFloor(t *testing.T) {
	p := testParams()
	tr, err := Run(context.Background(), testBus, "ws.t.run.base", p, drScenario(), 7)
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
	a, err := Run(context.Background(), testBus, "ws.t.run.d1", p, sc, 42)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Run(context.Background(), testBus, "ws.t.run.d2", p, sc, 42)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed produced different traces")
	}
	c, err := Run(context.Background(), testBus, "ws.t.run.d3", p, sc, 43)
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
	tr, err := Run(context.Background(), testBus, "ws.t.run.dip1", p, dip(150), 1)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, restore, tr, p); v != assert.Pass {
		t.Fatalf("0.5 pu 150 ms dip: %s", v)
	}
	tr, err = Run(context.Background(), testBus, "ws.t.run.dip2", p, dip(900), 1)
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
	tr, err := Run(context.Background(), testBus, "ws.t.run.stale", p, sc, 3)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, socFloor, tr, p); v != assert.Fail {
		t.Fatalf("expected floor breach without freshness check, got %s", v)
	}
	p[PFreshnessCheck] = 1
	tr, err = Run(context.Background(), testBus, "ws.t.run.stale2", p, sc, 3)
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
	tr, err := Run(context.Background(), testBus, "ws.t.run.late", p, sc, 3)
	if err != nil {
		t.Fatal(err)
	}
	if v := eval(t, postWindow, tr, p); v != assert.Fail {
		t.Fatalf("late setpoint should discharge after window, got %s", v)
	}
	p[PRejectExpired] = 1
	tr, err = Run(context.Background(), testBus, "ws.t.run.late2", p, sc, 3)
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
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	res, err := RunExperiment(ctx, testBus, in, nil)
	if err == nil || res != nil {
		t.Fatal("expected incomplete sweep with no partial result")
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
	ref, err := Run(context.Background(), testBus, "ws.t.same", p, sc, 5)
	if err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 3)
	for i := 0; i < 3; i++ {
		go func() {
			tr, err := Run(context.Background(), testBus, "ws.t.same", p, sc, 5)
			if err == nil && !reflect.DeepEqual(tr, ref) {
				err = context.Canceled
			}
			errs <- err
		}()
	}
	for i := 0; i < 3; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent run diverged or failed: %v", err)
		}
	}
}
