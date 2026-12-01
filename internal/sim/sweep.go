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

// MaxSweepRuns is the hard cap on sweep size (brief R61).
const MaxSweepRuns = 200

// SweepLimits are the realistic limits a sweep range must stay inside
// (brief R20, gap G3). Residual voltage, durations and offsets follow the
// canonical dip parameters and the ≤60 s DR / 1–4 h hold timescales (research §2, §5b).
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
		p := map[string]float64{}
		for pk, pv := range f.Params {
			p[pk] = pv
		}
		faults[k] = FaultSpec{ID: f.ID, Kind: f.Kind, TargetNode: f.TargetNode, Params: p}
	}
	var seed uint64 = 1
	if in.Sweep != nil {
		seed = in.Sweep.Seed + uint64(i)
	}
	if in.Sweep != nil && i > 0 {
		rng := rand.New(rand.NewPCG(seed, 0xA5A5A5A5))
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
		return refusal.Newf("R61.sweep-cap", fmt.Sprintf("set runs between 1 and %d", MaxSweepRuns),
			"a sweep of %d runs is outside 1–%d runs", sw.Runs, MaxSweepRuns)
	}
	for _, r := range sw.Ranges {
		_, param, ok := strings.Cut(r.Target, ".")
		lim, known := SweepLimits[param]
		if !ok || !known {
			return refusal.Newf("R20.sweep-target", "target a fault parameter such as F-3.durationMs, or scenario.drDurationS",
				"sweep target %q is not a sweepable parameter", r.Target)
		}
		if r.Min > r.Max || r.Min < lim[0] || r.Max > lim[1] {
			return refusal.Newf("R20.realistic-limits", fmt.Sprintf("keep %s within %g–%g", param, lim[0], lim[1]),
				"sweep range %s %g–%g is outside realistic limits", r.Target, r.Min, r.Max)
		}
	}
	return nil
}

// ErrIncomplete marks a sweep that hit its wall-clock timeout (brief R61).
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
	res.Metrics = model.RunMetrics{MinSoCPercent: math.Inf(1), MaxGridImportDuringDRMW: math.Inf(-1), MinGridImportDuringDRMW: math.Inf(1)}
	worstScore := -1.0
	for i := 0; i < runs; i++ {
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
		fails := 0
		for k, a := range in.Assertions {
			r, err := assert.Evaluate(a, tr, in.Params)
			if err != nil {
				return nil, fmt.Errorf("run %d: %w", i, err)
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
		o := &outcomes[k]
		switch {
		case o.Fail > 0:
			o.Verdict = assert.Fail
		case o.Inconclusive > 0:
			o.Verdict = assert.Inconclusive
		case o.Pass > 0:
			o.Verdict = assert.Pass
		default:
			o.Verdict = assert.NotTriggered
		}
	}
	res.Assertions = outcomes
	if math.IsInf(res.Metrics.MinSoCPercent, 0) {
		res.Metrics.MinSoCPercent = 0
	}
	if math.IsInf(res.Metrics.MaxGridImportDuringDRMW, 0) {
		res.Metrics.MaxGridImportDuringDRMW = 0
	}
	if math.IsInf(res.Metrics.MinGridImportDuringDRMW, 0) {
		res.Metrics.MinGridImportDuringDRMW = 0
	}
	return res, nil
}

// Representative regenerates the trace of run i (deterministic, so traces are
// a cache, never a source of truth).
func Representative(ctx context.Context, b *bus.Bus, in ExperimentInput, i int) (*model.Trace, error) {
	sc, seed := RunSpec(in, i)
	return Run(ctx, b, RunPrefix(in.WorkspaceID, in.RunKey+"-rep", i), in.Params, sc, seed)
}

// Metrics computes blast-radius metrics from one trace.
func Metrics(tr *model.Trace, sc Scenario) model.RunMetrics {
	m := model.RunMetrics{MinSoCPercent: math.Inf(1), MaxGridImportDuringDRMW: math.Inf(-1), MinGridImportDuringDRMW: math.Inf(1)}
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
		if sc.DRDurationMs > 0 && t >= sc.DRStartMs+60_000 && t < drEnd {
			m.MaxGridImportDuringDRMW = math.Max(m.MaxGridImportDuringDRMW, imp[i])
			m.MinGridImportDuringDRMW = math.Min(m.MinGridImportDuringDRMW, imp[i])
		}
		if sc.DRDurationMs > 0 && t >= drEnd+2000 && bess[i] > 0.5 && i > 0 {
			m.PostWindowDischargeMWh += bess[i] * float64(t-tr.T[i-1]) / 3_600_000
		}
		if i > 0 && volt[i] >= 0.9 && volt[i-1] < 0.9 {
			clearAt = t
		}
		if clearAt >= 0 && imp[i] >= 0.9*ref[i]-2 {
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
