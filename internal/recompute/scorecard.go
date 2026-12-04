package recompute

import (
	"fmt"

	"gridrc/internal/deploysafety"
	"gridrc/internal/model"
	"gridrc/internal/slo"
	"gridrc/specs"
)

// Metric is one scorecard line. Value is nil when the denominator is zero:
// the metric shows "no data", never 0 % or 100 %.
type Metric struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Value       *float64 `json:"value"`
	Unit        string   `json:"unit"`
	Numerator   int      `json:"numerator"`
	Denominator int      `json:"denominator"`
	Target      string   `json:"target"`
	Meets       *bool    `json:"meets"`
	// State is how the UI reads the metric: meets | below | at-risk |
	// not-evaluated (inputs changed and results are being re-run) | no-data.
	State  string `json:"state"`
	Note   string `json:"note"`
	Source string `json:"source"`
}

// Metric states.
const (
	MetricMeets        = "meets"
	MetricBelow        = "below"
	MetricAtRisk       = "at-risk"
	MetricNotEvaluated = "not-evaluated"
	MetricNoData       = "no-data"
)

// Scorecard targets, in percent.
const (
	TargetUCACoveragePercent     = 80.0
	TargetHazardAssertionPercent = 90.0
)

// BudgetAtRiskPercent is the remaining error budget under which a service is
// "at risk" even with no alert firing. It is the same threshold at which
// deploy safety slows rollouts.
const BudgetAtRiskPercent = deploysafety.SlowBelowPercent

func stateOf(meets *bool) string {
	switch {
	case meets == nil:
		return MetricNoData
	case *meets:
		return MetricMeets
	default:
		return MetricBelow
	}
}

// pct is n/d as a percentage rounded half-up to one decimal, or nil when d
// is zero.
func pct(n, d int) *float64 {
	if d == 0 {
		return nil
	}
	v := float64(int(float64(n)/float64(d)*1000+0.5)) / 10
	return &v
}

func meets(v *float64, ok func(float64) bool) *bool {
	if v == nil {
		return nil
	}
	b := ok(*v)
	return &b
}

func atLeast(target float64) func(float64) bool {
	return func(v float64) bool { return v >= target }
}

// deriveBudgets evaluates every SLO's error budget and burn-rate alerts.
func deriveBudgets(s *model.State, alerts []specs.BurnAlert) []slo.Status {
	var out []slo.Status
	for _, x := range s.SLOs {
		out = append(out, slo.Evaluate(x, alerts))
	}
	return out
}

// deriveScorecard builds the scorecard from the rest of the derived view,
// which must already be filled in. A metric that does not set its own State
// gets the one its Meets implies.
func deriveScorecard(s *model.State, d *Derived) []Metric {
	var sc []Metric
	sc = append(sc, ucaCoverageMetric(s, d.UCAStatus))
	sc = append(sc, hazardAssertionMetric(s, d.HazardStatus, d.HeadVersion))
	sc = append(sc, staleScenarioMetric(s, d.Stale))
	sc = append(sc, gatedInsightMetric(s))
	sc = append(sc, budgetMetrics(s, d.Budgets)...)
	sc = append(sc, evidenceMetric(d))
	for i := range sc {
		if sc[i].State == "" {
			sc[i].State = stateOf(sc[i].Meets)
		}
	}
	return sc
}

func ucaCoverageMetric(s *model.State, status map[string]UCAStatus) Metric {
	covered := 0
	for _, u := range s.UCAs {
		if status[u.ID].Covered {
			covered++
		}
	}
	v := pct(covered, len(s.UCAs))
	return Metric{ID: "uca-coverage", Label: "UCAs with a confirmed tier and a linked experiment",
		Value: v, Unit: "%", Numerator: covered, Denominator: len(s.UCAs), Target: fmt.Sprintf("≥ %g %%", TargetUCACoveragePercent),
		Meets: meets(v, atLeast(TargetUCACoveragePercent)), Source: "Computed from this workspace; target from the reliability program"}
}

// hazardAssertionMetric is the share of hazards with a passing assertion.
// While any hazard's results are only stale the metric is not-evaluated,
// never below: the change has not been re-run yet, nothing was disproved.
func hazardAssertionMetric(s *model.State, status map[string]HazardStatus, headVersion int) Metric {
	passing, notEvaluated := 0, 0
	for _, h := range s.Hazards {
		switch status[h.ID].State {
		case "passing":
			passing++
		case MetricNotEvaluated:
			notEvaluated++
		}
	}
	v := pct(passing, len(s.Hazards))
	m := Metric{ID: "hazard-assertions", Label: "Hazards with a passing assertion on the current model version",
		Value: v, Unit: "%", Numerator: passing, Denominator: len(s.Hazards), Target: fmt.Sprintf("≥ %g %%", TargetHazardAssertionPercent),
		Meets: meets(v, atLeast(TargetHazardAssertionPercent)), Source: fmt.Sprintf("Up-to-date experiment results on head v%d; target from the reliability program", headVersion)}
	if notEvaluated > 0 {
		m.Meets = nil
		m.State = MetricNotEvaluated
		m.Note = fmt.Sprintf("%d of %d hazards not re-evaluated since the last change; re-analyse brings them up to date", notEvaluated, len(s.Hazards))
	}
	return m
}

// staleScenarioMetric counts stale loss scenarios. It meets its target when
// every stale scenario carries a note explaining why it is left stale.
func staleScenarioMetric(s *model.State, stale map[string][]string) Metric {
	staleCount, explained := 0, 0
	for _, ls := range s.LossScenarios {
		if _, st := stale[ls.ID]; st {
			staleCount++
			if ls.StaleNote != "" {
				explained++
			}
		}
	}
	v := float64(staleCount)
	ok := staleCount == explained
	return Metric{ID: "stale-scenarios", Label: "Stale loss scenarios", Value: &v, Unit: "count",
		Numerator: staleCount, Denominator: len(s.LossScenarios), Target: "0, or each explained", Meets: &ok,
		Note: fmt.Sprintf("%d of %d stale scenarios explained", explained, staleCount), Source: "Computed from dependency hashes"}
}

// gatedInsightMetric is the share of promoted experiments whose promotion
// was gated by a validated twin or a trace-bearing record.
func gatedInsightMetric(s *model.State) Metric {
	promoted, gated := 0, 0
	for _, e := range s.Experiments {
		if e.Stage == "promoted" {
			promoted++
			if e.PromotionGate == "validated-twin" || e.PromotionGate == "trace-evidence" {
				gated++
			}
		}
	}
	v := pct(gated, promoted)
	return Metric{ID: "gated-insights", Label: "Promoted insights gated by a validated twin or trace-bearing record",
		Value: v, Unit: "%", Numerator: gated, Denominator: promoted, Target: "100 %",
		Meets: meets(v, atLeast(100)), Source: "Design-of-record promotions; target from the reliability program"}
}

// budgetMetrics adds one line per owned service that has SLOs, showing the
// lowest remaining budget across them. A budget above zero meets the
// target, but is at risk when that same lowest-budget SLO has an alert
// firing or is under BudgetAtRiskPercent.
func budgetMetrics(s *model.State, budgets []slo.Status) []Metric {
	minBudget, worst := map[string]float64{}, map[string]slo.Status{}
	for _, b := range budgets {
		if v, ok := minBudget[b.ServiceID]; !ok || b.BudgetRemainingPercent < v {
			minBudget[b.ServiceID] = b.BudgetRemainingPercent
			worst[b.ServiceID] = b
		}
	}
	var out []Metric
	for _, svc := range s.Services {
		v, ok := minBudget[svc.ID]
		if !ok || !svc.Owned {
			continue
		}
		m := Metric{ID: "budget-" + svc.ID, Label: "Error budget remaining, " + svc.Name,
			Value: &v, Unit: "%", Target: "> 0 %", Meets: meets(&v, func(x float64) bool { return x > 0 }),
			Source: "Lowest remaining budget across this service's SLOs; observed bad-event ratios are fictional"}
		// Above zero but burning: it meets the letter of the target, and the
		// UI must still say it needs attention, not show a green check.
		if b := worst[svc.ID]; *m.Meets && (b.State != slo.StateOK || v < BudgetAtRiskPercent) {
			m.State = MetricAtRisk
			m.Note = fmt.Sprintf("nearly spent (alert state: %s)", b.State)
		}
		out = append(out, m)
	}
	return out
}

func evidenceMetric(d *Derived) Metric {
	ev := d.Evidence
	v := pct(ev.Evidenced, ev.Total)
	return Metric{ID: "evidence-completeness", Label: "Commissioning evidence completeness",
		Value: v, Unit: "%", Numerator: ev.Evidenced, Denominator: ev.Total, Target: "100 %",
		Meets:  meets(v, atLeast(100)),
		Note:   fmt.Sprintf("%d unverified or awaiting confirmation, %d gaps; evidence and coverage only, not a compliance claim", ev.Unverified, ev.Gaps),
		Source: "Requirement checklist vs trace-bearing records"}
}
