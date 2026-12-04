package sim

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"gridrc/internal/assert"
	"gridrc/internal/bus"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
)

// MaxSweepRuns is the hard cap on sweep size.
const MaxSweepRuns = 200

// Blast-radius metric constants. The DR and restore thresholds mirror the
// seeded hazard assertions, so a metric and its assertion agree.
const (
	// drSettleMs skips the first minute of a DR window, the curtailment
	// deadline, before grid import counts toward the DR import metrics.
	drSettleMs = 60_000
	// postWindowGraceMs lets the BESS ramp down after a DR window before
	// discharge counts as post-window.
	postWindowGraceMs = 2000
	// postWindowDischargeMW is the BESS output above which the twin counts
	// post-window discharge.
	postWindowDischargeMW = 0.5
	// restoreFraction and restoreOffsetMW define "firm load restored":
	// import >= restoreFraction × pre-dip import + restoreOffsetMW.
	restoreFraction = 0.9
	restoreOffsetMW = -2
	// msPerHour converts MW × ms to MWh.
	msPerHour = 3_600_000
	// sweepPCGStream is the PCG stream selector for sweep parameter draws.
	sweepPCGStream = 0xA5A5A5A5
)

// SweepLimits are the realistic limits a sweep range must stay inside:
// residual voltage, durations and offsets follow canonical dip parameters,
// DR events of up to 60 s notice and 1–4 h hold. They are deliberately
// narrower than the schema bounds in specs/entities.cue #FaultParams, which
// only reject impossible values.
var SweepLimits = map[string][2]float64{
	"depthPU":     {0.0, 0.9},
	"stepPU":      {-0.1, 0.1},
	"durationMs":  {1, 3_600_000},
	"atS":         {0, 14_400},
	"biasPercent": {-20, 20},
	"delayMs":     {0, 7_200_000},
	"drDurationS": {3_600, 14_400},
}

// ExperimentInput is everything a run needs, resolved from state.
type ExperimentInput struct {
	WorkspaceID string
	RunKey      string
	Params      map[string]float64
	Scenario    model.SimScenario
	Faults      []FaultSpec
	Sweep       *model.Sweep
	Assertions  []*model.Assertion
}

// RunSpec resolves the scenario for run i: run 0 is nominal, later runs
// draw each swept parameter from its range with a PCG seeded by sweep seed + i.
func RunSpec(in ExperimentInput, i int) (Scenario, uint64) {
	sc := in.Scenario
	faults := make([]FaultSpec, len(in.Faults))
	for k, f := range in.Faults {
		faults[k] = f.clone()
	}
	var seed uint64 = 1
	if in.Sweep != nil {
		seed = in.Sweep.Seed + uint64(i)
	}
	if in.Sweep != nil && i > 0 {
		rng := rand.New(rand.NewPCG(seed, sweepPCGStream))
		for _, r := range in.Sweep.Ranges {
			v := r.Min + rng.Float64()*(r.Max-r.Min)
			target, param, _ := strings.Cut(r.Target, ".")
			if target == "scenario" && param == "drDurationS" {
				extra := v - sc.DRDurationS
				sc.DRDurationS = v
				sc.HorizonS += extra
				continue
			}
			for k := range faults {
				if faults[k].ID == target {
					faults[k].Params[param] = v
				}
			}
		}
	}
	return ScenarioFor(sc, faults), seed
}

// ValidateSweep refuses a sweep past the cap or outside realistic limits.
func ValidateSweep(sw *model.Sweep) error {
	if sw == nil {
		return nil
	}
	if sw.Runs < 1 || sw.Runs > MaxSweepRuns {
		return refusal.Newf(refusal.SweepRuns, fmt.Sprintf("set runs between 1 and %d", MaxSweepRuns),
			"a sweep of %d runs is outside 1–%d runs", sw.Runs, MaxSweepRuns)
	}
	for _, r := range sw.Ranges {
		_, param, ok := strings.Cut(r.Target, ".")
		lim, known := SweepLimits[param]
		if !ok || !known {
			return refusal.Newf(refusal.SweepTarget, "target a fault parameter such as F-3.durationMs, or scenario.drDurationS",
				"sweep target %q is not a sweepable parameter", r.Target)
		}
		if r.Min > r.Max || r.Min < lim[0] || r.Max > lim[1] {
			return refusal.Newf(refusal.SweepRange, fmt.Sprintf("keep %s within %g–%g", param, lim[0], lim[1]),
				"sweep range %s %g–%g is outside realistic limits", r.Target, r.Min, r.Max)
		}
	}
	return nil
}

// ErrIncomplete marks a sweep that hit its wall-clock timeout.
var ErrIncomplete = errors.New("sweep incomplete: timeout reached, partial runs discarded")

// Progress is called after each run.
type Progress func(done, total int)

// RunExperiment runs every run of an experiment and aggregates the result.
// A context deadline marks the sweep incomplete and keeps no partial results.
func RunExperiment(ctx context.Context, b *bus.Bus, in ExperimentInput, progress Progress) (*model.ExpResult, error) {
	runs := 1
	if in.Sweep != nil {
		if err := ValidateSweep(in.Sweep); err != nil {
			return nil, err
		}
		runs = in.Sweep.Runs
	}
	res := &model.ExpResult{Runs: runs, Status: "complete"}
	outcomes := make([]model.AssertionOutcome, len(in.Assertions))
	for k, a := range in.Assertions {
		outcomes[k].AssertionID = a.ID
	}
	res.Metrics = unboundedMetrics()
	worstScore := -1.0
	for i := range runs {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrIncomplete, err)
		}
		sc, seed := RunSpec(in, i)
		tr, err := Run(ctx, b, RunPrefix(in.WorkspaceID, in.RunKey, i), in.Params, sc, seed)
		if err != nil {
			if ctx.Err() != nil {
				return nil, fmt.Errorf("%w: %v", ErrIncomplete, err)
			}
			return nil, fmt.Errorf("run %d: %w", i, err)
		}
		fails, err := tally(outcomes, in.Assertions, tr, in.Params)
		if err != nil {
			return nil, fmt.Errorf("run %d: %w", i, err)
		}
		m := Metrics(tr, sc)
		// Worst run: most failed assertions, then the lowest SoC reached.
		if score := float64(fails)*1000 + (100 - m.MinSoCPercent); score > worstScore {
			worstScore, res.WorstRun = score, i
		}
		mergeMetrics(&res.Metrics, m)
		if progress != nil {
			progress(i+1, runs)
		}
	}
	for k := range outcomes {
		outcomes[k].Verdict = sweepVerdict(outcomes[k])
	}
	res.Assertions = outcomes
	zeroUnbounded(&res.Metrics)
	return res, nil
}

// tally evaluates each assertion against one run's trace, adds the verdict
// to its outcome, and returns how many assertions failed.
func tally(outcomes []model.AssertionOutcome, as []*model.Assertion, tr *model.Trace, p map[string]float64) (int, error) {
	fails := 0
	for k, a := range as {
		r, err := assert.Evaluate(a, tr, p)
		if err != nil {
			return 0, err
		}
		switch r.Verdict {
		case assert.Pass:
			outcomes[k].Pass++
		case assert.Fail:
			outcomes[k].Fail++
			fails++
			if outcomes[k].FirstViolationMs == 0 {
				outcomes[k].FirstViolationMs = r.FirstViolationMs
			}
		case assert.NotTriggered:
			outcomes[k].NotTriggered++
		default:
			outcomes[k].Inconclusive++
		}
	}
	return fails, nil
}

// sweepVerdict rolls an assertion's per-run counts into one verdict: any
// failure fails it, then any inconclusive run, then any pass.
func sweepVerdict(o model.AssertionOutcome) string {
	switch {
	case o.Fail > 0:
		return assert.Fail
	case o.Inconclusive > 0:
		return assert.Inconclusive
	case o.Pass > 0:
		return assert.Pass
	default:
		return assert.NotTriggered
	}
}

// unboundedMetrics is the starting point for min/max accumulation.
func unboundedMetrics() model.RunMetrics {
	return model.RunMetrics{MinSoCPercent: math.Inf(1), MaxGridImportDuringDRMW: math.Inf(-1), MinGridImportDuringDRMW: math.Inf(1)}
}

// zeroUnbounded reports zero for any min/max that no sample ever touched.
func zeroUnbounded(m *model.RunMetrics) {
	if math.IsInf(m.MinSoCPercent, 0) {
		m.MinSoCPercent = 0
	}
	if math.IsInf(m.MaxGridImportDuringDRMW, 0) {
		m.MaxGridImportDuringDRMW = 0
	}
	if math.IsInf(m.MinGridImportDuringDRMW, 0) {
		m.MinGridImportDuringDRMW = 0
	}
}

// Representative regenerates the trace of run i (deterministic, so traces are
// a cache, never a source of truth).
func Representative(ctx context.Context, b *bus.Bus, in ExperimentInput, i int) (*model.Trace, error) {
	sc, seed := RunSpec(in, i)
	return Run(ctx, b, RunPrefix(in.WorkspaceID, in.RunKey+"-rep", i), in.Params, sc, seed)
}

// Metrics computes blast-radius metrics from one trace.
func Metrics(tr *model.Trace, sc Scenario) model.RunMetrics {
	m := unboundedMetrics()
	drEnd := sc.DRStartMs + sc.DRDurationMs
	soc := tr.Channels["soc_percent"]
	imp := tr.Channels["grid_import_mw"]
	bess := tr.Channels["bess_power_mw"]
	temp := tr.Channels["cell_temp_c"]
	volt := tr.Channels["voltage_pu"]
	ref := tr.Channels["firm_import_ref_mw"]
	var clearAt int64 = -1
	for i, t := range tr.T {
		m.MinSoCPercent = math.Min(m.MinSoCPercent, soc[i])
		m.MaxCellTempC = math.Max(m.MaxCellTempC, temp[i])
		if sc.DRDurationMs > 0 && t >= sc.DRStartMs+drSettleMs && t < drEnd {
			m.MaxGridImportDuringDRMW = math.Max(m.MaxGridImportDuringDRMW, imp[i])
			m.MinGridImportDuringDRMW = math.Min(m.MinGridImportDuringDRMW, imp[i])
		}
		if sc.DRDurationMs > 0 && t >= drEnd+postWindowGraceMs && bess[i] > postWindowDischargeMW && i > 0 {
			m.PostWindowDischargeMWh += bess[i] * float64(t-tr.T[i-1]) / msPerHour
		}
		if i > 0 && volt[i] >= dipThresholdPU && volt[i-1] < dipThresholdPU {
			clearAt = t
		}
		if clearAt >= 0 && imp[i] >= restoreFraction*ref[i]+restoreOffsetMW {
			m.MaxRestoreAfterClearMs = math.Max(m.MaxRestoreAfterClearMs, float64(t-clearAt))
			clearAt = -1
		}
	}
	m.PostWindowDischargeMWh = round3(m.PostWindowDischargeMWh)
	return m
}

func mergeMetrics(dst *model.RunMetrics, m model.RunMetrics) {
	dst.MinSoCPercent = math.Min(dst.MinSoCPercent, m.MinSoCPercent)
	dst.MaxGridImportDuringDRMW = math.Max(dst.MaxGridImportDuringDRMW, m.MaxGridImportDuringDRMW)
	dst.MinGridImportDuringDRMW = math.Min(dst.MinGridImportDuringDRMW, m.MinGridImportDuringDRMW)
	dst.PostWindowDischargeMWh = math.Max(dst.PostWindowDischargeMWh, m.PostWindowDischargeMWh)
	dst.MaxCellTempC = math.Max(dst.MaxCellTempC, m.MaxCellTempC)
	dst.MaxRestoreAfterClearMs = math.Max(dst.MaxRestoreAfterClearMs, m.MaxRestoreAfterClearMs)
}

// ReplayScenario builds the twin scenario that reproduces a recorded trace.
func ReplayScenario(r *model.Replay) Scenario {
	// Replays sample every 10 ms so they line up with recorder-rate data.
	sc := Scenario{HorizonMs: r.HorizonMs, RecordEveryMs: 10}
	switch r.Kind {
	case "setpoint-step":
		sc.SetpointStep = &SetpointStep{AtMs: r.AtMs, MW: r.SetpointMW}
	case "voltage-dip":
		sc.Faults = []FaultSpec{{ID: "replay", Kind: FVoltageDip, Params: map[string]float64{"atS": float64(r.AtMs) / 1000, "durationMs": r.DurationMs, "depthPU": r.DepthPU}}}
	case "voltage-step":
		sc.Faults = []FaultSpec{{ID: "replay", Kind: FVoltageStep, Params: map[string]float64{"atS": float64(r.AtMs) / 1000, "durationMs": r.DurationMs, "stepPU": r.StepPU}}}
	}
	return sc
}

// NRMSEPercent compares a recorded channel with the twin's, sampled at the
// recorded timestamps, normalised by the recorded range.
func NRMSEPercent(recorded, twin *model.Trace, ch string) (float64, error) {
	rv, ok := recorded.Channels[ch]
	if !ok {
		return 0, fmt.Errorf("recorded trace has no channel %q", ch)
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	var sum float64
	n := 0
	for i, t := range recorded.T {
		tv, ok := twin.At(ch, t)
		if !ok {
			continue
		}
		d := rv[i] - tv
		sum += d * d
		n++
		lo, hi = math.Min(lo, rv[i]), math.Max(hi, rv[i])
	}
	if n == 0 {
		return 0, fmt.Errorf("no overlapping samples on %q", ch)
	}
	span := hi - lo
	if span < 1e-9 {
		span = math.Max(1, math.Abs(hi))
	}
	return math.Sqrt(sum/float64(n)) / span * 100, nil
}
