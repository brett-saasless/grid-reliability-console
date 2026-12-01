// Package recompute derives everything downstream of the stored state:
// tier proposals, stale flags with reasons, assertion results on
// trace-bearing records, coverage scorecards, error budgets, evidence
// coverage and deploy-safety conditions (brief R9, R11, R25, R34).
//
// Staleness is a pure function of state: each analysed item stores the
// content hashes of what it depended on when it was last analysed (its
// basis). An item is stale when any dependency's current hash differs.
package recompute

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"gridrc/internal/assert"
	"gridrc/internal/deploysafety"
	"gridrc/internal/evidence"
	"gridrc/internal/model"
	"gridrc/internal/slo"
	"gridrc/internal/tiers"
	"gridrc/specs"
)

// Hash is a short content hash.
func Hash(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Errorf("hash marshal: %w", err))
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:6])
}

// StructureHash covers the whole control structure.
func StructureHash(s *model.State) string {
	return Hash([]any{s.Nodes, s.ControlActions, s.Feedback})
}

func caHash(s *model.State, caID string) string {
	ca := s.ControlAction(caID)
	if ca == nil {
		return "missing"
	}
	return Hash([]any{ca, s.Node(ca.FromID), s.Node(ca.ToID)})
}

func ucaCore(u *model.UCA) any {
	return []any{u.ID, u.ControlActionID, u.Type, u.Text, u.Context, u.HazardIDs}
}

// UCABasis is what a UCA's analysis depends on: its control action and endpoints.
func UCABasis(s *model.State, u *model.UCA) map[string]string {
	return map[string]string{"control-action " + u.ControlActionID: caHash(s, u.ControlActionID)}
}

// ScenarioBasis is what a loss scenario depends on: its UCA (and that UCA's
// control action) and every linked fault.
func ScenarioBasis(s *model.State, ls *model.LossScenario) map[string]string {
	b := map[string]string{}
	if u := s.UCA(ls.UCAID); u != nil {
		b["uca "+u.ID] = Hash(ucaCore(u))
		b["control-action "+u.ControlActionID] = caHash(s, u.ControlActionID)
	}
	for _, fid := range ls.FaultIDs {
		b["fault "+fid] = Hash(s.Fault(fid))
	}
	return b
}

// EffectiveParams returns head params with the experiment's patches applied
// when patched is true.
func EffectiveParams(s *model.State, e *model.Experiment, patched bool) map[string]float64 {
	p := map[string]float64{}
	if h := s.Head(); h != nil {
		for k, v := range h.Params {
			p[k] = v
		}
	}
	if patched {
		for _, pt := range e.Patches {
			p[pt.Param] = pt.Value
		}
	}
	return p
}

// ExperimentBasis is what an experiment result depends on.
func ExperimentBasis(s *model.State, e *model.Experiment, patched bool) map[string]string {
	b := map[string]string{
		"design-of-record":  Hash(EffectiveParams(s, e, patched)),
		"control-structure": StructureHash(s),
		"scenario":          Hash([]any{e.Scenario, e.Sweep, e.FaultIDs, e.AssertionIDs}),
	}
	if patched {
		b["patches"] = Hash(e.Patches)
	}
	for _, fid := range e.FaultIDs {
		b["fault "+fid] = Hash(s.Fault(fid))
	}
	for _, aid := range e.AssertionIDs {
		b["assertion "+aid] = Hash(s.Assertion(aid))
	}
	return b
}

func diffBasis(old, cur map[string]string) []string {
	var out []string
	for _, k := range model.SortedKeys(cur) {
		if old[k] != cur[k] {
			if _, had := old[k]; had {
				out = append(out, k+" changed")
			} else {
				out = append(out, k+" added")
			}
		}
	}
	for _, k := range model.SortedKeys(old) {
		if _, ok := cur[k]; !ok {
			out = append(out, k+" removed")
		}
	}
	return out
}

// Metric is one scorecard line (brief R11, R60). Value is nil when the
// denominator is zero: the metric shows "no data", never 0 % or 100 % (gap G1).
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

// UCAStatus is the coverage state of a UCA.
type UCAStatus struct {
	Confirmed   bool     `json:"confirmed"`
	Experiments []string `json:"experiments"`
	Covered     bool     `json:"covered"`
}

// RecordResult is an assertion evaluated on a trace-bearing record.
type RecordResult struct {
	RecordID    string `json:"recordId"`
	AssertionID string `json:"assertionId"`
	Verdict     string `json:"verdict"`
	Detail      string `json:"detail"`
}

// HazardStatus summarises assertion results for a hazard on the current head.
type HazardStatus struct {
	Assertions []string `json:"assertions"`
	Passing    []string `json:"passing"`
	Failing    []string `json:"failing"`
	// NotEvaluated lists assertions whose only results are stale: an input
	// changed and they have not been re-run on the head yet.
	NotEvaluated []string `json:"notEvaluated"`
	// State is passing | failing | not-evaluated | untested.
	State string `json:"state"`
}

// Derived is everything computed from state.
type Derived struct {
	HeadVersion   int                       `json:"headVersion"`
	Proposals     map[string]tiers.Proposal `json:"proposals"`
	Stale         map[string][]string       `json:"stale"`
	UCAStatus     map[string]UCAStatus      `json:"ucaStatus"`
	HazardStatus  map[string]HazardStatus   `json:"hazardStatus"`
	RecordResults []RecordResult            `json:"recordResults"`
	Scorecard     []Metric                  `json:"scorecard"`
	Budgets       []slo.Status              `json:"budgets"`
	Evidence      evidence.Coverage         `json:"evidence"`
	DeploySafety  deploysafety.Status       `json:"deploySafety"`
	SelfTests     map[string][2]string      `json:"selfTests"`
}

// TraceSource returns stored sample data for a trace ID.
type TraceSource func(id string) *model.Trace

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

// Derive computes the derived view.
func Derive(s *model.State, sp *specs.Specs, traces TraceSource) *Derived {
	d := &Derived{Proposals: map[string]tiers.Proposal{}, Stale: map[string][]string{},
		UCAStatus: map[string]UCAStatus{}, HazardStatus: map[string]HazardStatus{}, SelfTests: map[string][2]string{}}
	head := s.Head()
	if head != nil {
		d.HeadVersion = head.Version
	}
	params := map[string]float64{}
	if head != nil {
		params = head.Params
	}

	for _, ls := range s.LossScenarios {
		p := tiers.Propose(s, ls)
		d.Proposals[ls.ID] = p
		var reasons []string
		if ls.AnalyzedBasis != nil {
			reasons = append(reasons, diffBasis(ls.AnalyzedBasis, ScenarioBasis(s, ls))...)
		}
		if ls.Tier != nil && ls.Tier.State == model.ConfConfirmed && ls.Tier.ProposalAtConfirm != "" && ls.Tier.ProposalAtConfirm != p.Tier {
			reasons = append(reasons, fmt.Sprintf("proposal changed from %s to %s since confirmation", ls.Tier.ProposalAtConfirm, p.Tier))
		}
		if len(reasons) > 0 {
			d.Stale[ls.ID] = reasons
		}
	}
	for _, u := range s.UCAs {
		if u.AnalyzedBasis != nil {
			if r := diffBasis(u.AnalyzedBasis, UCABasis(s, u)); len(r) > 0 {
				d.Stale[u.ID] = r
			}
		}
	}
	for _, e := range s.Experiments {
		if e.Result == nil {
			continue
		}
		r := diffBasis(e.Result.Basis, ExperimentBasis(s, e, false))
		if r != nil && head != nil && e.Result.ModelVersion != head.Version {
			r = append(r, fmt.Sprintf("ran on v%d, head is v%d", e.Result.ModelVersion, head.Version))
		}
		if len(r) > 0 {
			d.Stale[e.ID] = r
		}
	}
	// Scenarios whose experiments are stale are stale too.
	for _, e := range s.Experiments {
		if _, st := d.Stale[e.ID]; !st {
			continue
		}
		for _, lsID := range e.LossScenarioIDs {
			d.Stale[lsID] = appendUnique(d.Stale[lsID], "linked experiment "+e.ID+" is stale")
		}
	}

	// UCA coverage.
	expsByUCA := map[string][]string{}
	for _, e := range s.Experiments {
		for _, u := range e.UCAIDs {
			expsByUCA[u] = append(expsByUCA[u], e.ID)
		}
	}
	covered := 0
	for _, u := range s.UCAs {
		scs := s.ScenariosOf(u.ID)
		confirmed := len(scs) > 0
		for _, ls := range scs {
			if ls.Tier == nil || ls.Tier.State != model.ConfConfirmed {
				confirmed = false
			}
		}
		st := UCAStatus{Confirmed: confirmed, Experiments: expsByUCA[u.ID]}
		st.Covered = confirmed && len(st.Experiments) > 0
		if st.Covered {
			covered++
		}
		d.UCAStatus[u.ID] = st
	}

	// Hazard assertions: latest non-stale experiment results on the head.
	// An assertion counts as passing for a hazard when it passed in at least
	// one non-stale experiment on the head; failures are listed beside it.
	passed, failed, staleRan := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, e := range s.Experiments {
		if e.Result == nil {
			continue
		}
		_, st := d.Stale[e.ID]
		if st || head == nil || e.Result.ModelVersion != head.Version {
			for _, o := range e.Result.Assertions {
				staleRan[o.AssertionID] = true
			}
			continue
		}
		for _, o := range e.Result.Assertions {
			passed[o.AssertionID] = passed[o.AssertionID] || o.Pass > 0 && o.Verdict == assert.Pass
			failed[o.AssertionID] = failed[o.AssertionID] || o.Verdict == assert.Fail
		}
	}
	// Assertions also run on trace-bearing evidence and GameDay records (R64).
	runOn := func(recordID, traceID string, assertionIDs []string) {
		tr := traces(traceID)
		if tr == nil {
			return
		}
		for _, aid := range assertionIDs {
			a := s.Assertion(aid)
			if a == nil {
				continue
			}
			res, err := assert.Evaluate(a, tr, params)
			rr := RecordResult{RecordID: recordID, AssertionID: aid, Verdict: res.Verdict, Detail: res.Detail}
			if err != nil {
				rr.Verdict, rr.Detail = "error", err.Error()
			}
			d.RecordResults = append(d.RecordResults, rr)
		}
	}
	for _, e := range s.Evidence {
		if evidence.TraceBearing(s, e) {
			runOn(e.ID, e.TraceID, e.AssertionIDs)
		}
	}
	for _, g := range s.GameDays {
		if g.Result != nil && g.Result.TraceID != "" && g.Result.Provenance != model.ProvHandEntered {
			runOn(g.ID, g.Result.TraceID, g.AssertionIDs)
		}
	}
	passingHaz, notEvalHaz := 0, 0
	for _, h := range s.Hazards {
		hs := HazardStatus{}
		for _, a := range s.Assertions {
			if !model.Contains(a.HazardIDs, h.ID) {
				continue
			}
			hs.Assertions = append(hs.Assertions, a.ID)
			if passed[a.ID] {
				hs.Passing = append(hs.Passing, a.ID)
			}
			if failed[a.ID] {
				hs.Failing = append(hs.Failing, a.ID)
			}
			if !passed[a.ID] && !failed[a.ID] && staleRan[a.ID] {
				hs.NotEvaluated = append(hs.NotEvaluated, a.ID)
			}
		}
		switch {
		case len(hs.Passing) > 0:
			hs.State = "passing"
			passingHaz++
		case len(hs.Failing) > 0:
			hs.State = "failing"
		case len(hs.NotEvaluated) > 0:
			hs.State = MetricNotEvaluated
			notEvalHaz++
		default:
			hs.State = "untested"
		}
		d.HazardStatus[h.ID] = hs
	}
	for _, a := range s.Assertions {
		g, b, err := assert.SelfTest(a, params)
		if err != nil {
			g, b = "error", err.Error()
		}
		d.SelfTests[a.ID] = [2]string{g, b}
	}

	// Error budgets, evidence and deploy safety.
	for _, x := range s.SLOs {
		d.Budgets = append(d.Budgets, slo.Evaluate(x, sp.BurnAlerts))
	}
	d.Evidence = evidence.Compute(s)
	d.DeploySafety = deploysafety.Evaluate(s, d.Budgets)

	// Scorecard (R11 with R60 targets).
	uv := pct(covered, len(s.UCAs))
	d.Scorecard = append(d.Scorecard, Metric{ID: "uca-coverage", Label: "UCAs with a confirmed tier and a linked experiment",
		Value: uv, Unit: "%", Numerator: covered, Denominator: len(s.UCAs), Target: "≥ 80 %",
		Meets: meets(uv, func(v float64) bool { return v >= 80 }), Source: "Computed from this workspace; target from the reliability brief"})
	hv := pct(passingHaz, len(s.Hazards))
	hm := Metric{ID: "hazard-assertions", Label: "Hazards with a passing assertion on the current model version",
		Value: hv, Unit: "%", Numerator: passingHaz, Denominator: len(s.Hazards), Target: "≥ 90 %",
		Meets: meets(hv, func(v float64) bool { return v >= 90 }), Source: fmt.Sprintf("Up-to-date experiment results on head v%d; target from the reliability brief", d.HeadVersion)}
	// A hazard whose results are only stale is "not evaluated", never
	// "failing": the change has not been re-run yet, nothing was disproved.
	if notEvalHaz > 0 {
		hm.Meets = nil
		hm.State = MetricNotEvaluated
		hm.Note = fmt.Sprintf("%d of %d hazards not re-evaluated since the last change; re-analyse brings them up to date", notEvalHaz, len(s.Hazards))
	}
	d.Scorecard = append(d.Scorecard, hm)
	staleScen, explained := 0, 0
	for _, ls := range s.LossScenarios {
		if _, st := d.Stale[ls.ID]; st {
			staleScen++
			if ls.StaleNote != "" {
				explained++
			}
		}
	}
	sv := float64(staleScen)
	sm := staleScen == explained
	d.Scorecard = append(d.Scorecard, Metric{ID: "stale-scenarios", Label: "Stale loss scenarios", Value: &sv, Unit: "count",
		Numerator: staleScen, Denominator: len(s.LossScenarios), Target: "0, or each explained", Meets: &sm,
		Note: fmt.Sprintf("%d of %d stale scenarios explained", explained, staleScen), Source: "Computed from dependency hashes"})
	promoted, gated := 0, 0
	for _, e := range s.Experiments {
		if e.Stage == "promoted" {
			promoted++
			if e.PromotionGate == "validated-twin" || e.PromotionGate == "trace-evidence" {
				gated++
			}
		}
	}
	pv := pct(gated, promoted)
	d.Scorecard = append(d.Scorecard, Metric{ID: "gated-insights", Label: "Promoted insights gated by a validated twin or trace-bearing record",
		Value: pv, Unit: "%", Numerator: gated, Denominator: promoted, Target: "100 %",
		Meets: meets(pv, func(v float64) bool { return v >= 100 }), Source: "Design-of-record promotions; target from the reliability brief"})
	minBudget, worst := map[string]float64{}, map[string]slo.Status{}
	for _, b := range d.Budgets {
		if v, ok := minBudget[b.ServiceID]; !ok || b.BudgetRemainingPercent < v {
			minBudget[b.ServiceID] = b.BudgetRemainingPercent
			worst[b.ServiceID] = b
		}
	}
	for _, svc := range s.Services {
		v, ok := minBudget[svc.ID]
		if !ok || !svc.Owned {
			continue
		}
		vv := v
		bm := Metric{ID: "budget-" + svc.ID, Label: "Error budget remaining, " + svc.Name,
			Value: &vv, Unit: "%", Target: "> 0 %", Meets: meets(&vv, func(x float64) bool { return x > 0 }),
			Source: "Lowest remaining budget across this service's SLOs; observed bad-event ratios are fictional"}
		// Above zero but burning: it meets the letter of the target, and the
		// UI must still say it needs attention, not show a green check.
		if b := worst[svc.ID]; bm.Meets != nil && *bm.Meets && (b.State != "ok" || vv < BudgetAtRiskPercent) {
			bm.State = MetricAtRisk
			bm.Note = fmt.Sprintf("nearly spent (alert state: %s)", b.State)
		}
		d.Scorecard = append(d.Scorecard, bm)
	}
	ev := pct(d.Evidence.Evidenced, d.Evidence.Total)
	d.Scorecard = append(d.Scorecard, Metric{ID: "evidence-completeness", Label: "Commissioning evidence completeness",
		Value: ev, Unit: "%", Numerator: d.Evidence.Evidenced, Denominator: d.Evidence.Total, Target: "100 %",
		Meets:  meets(ev, func(v float64) bool { return v >= 100 }),
		Note:   fmt.Sprintf("%d unverified or awaiting confirmation, %d gaps; evidence and coverage only, not a compliance claim", d.Evidence.Unverified, d.Evidence.Gaps),
		Source: "Requirement checklist vs trace-bearing records"})
	for i := range d.Scorecard {
		if d.Scorecard[i].State == "" {
			d.Scorecard[i].State = stateOf(d.Scorecard[i].Meets)
		}
	}
	return d
}

// BudgetAtRiskPercent is the remaining error budget under which a service is
// "at risk" even with no alert firing.
const BudgetAtRiskPercent = 25.0

func appendUnique(xs []string, x string) []string {
	for _, y := range xs {
		if y == x {
			return xs
		}
	}
	return append(xs, x)
}

// Changes lists entity IDs whose derived view differs between two derivations,
// so the UI can highlight exactly what an edit changed (brief R34).
func Changes(before, after *Derived) []string {
	set := map[string]bool{}
	cmp := func(id string, a, b any) {
		if Hash(a) != Hash(b) {
			set[id] = true
		}
	}
	for id, p := range after.Proposals {
		cmp(id, before.Proposals[id], p)
	}
	for id := range before.Proposals {
		if _, ok := after.Proposals[id]; !ok {
			set[id] = true
		}
	}
	keys := map[string]bool{}
	for id := range after.Stale {
		keys[id] = true
	}
	for id := range before.Stale {
		keys[id] = true
	}
	for id := range keys {
		cmp(id, before.Stale[id], after.Stale[id])
	}
	for id, u := range after.UCAStatus {
		cmp(id, before.UCAStatus[id], u)
	}
	for id, h := range after.HazardStatus {
		cmp(id, before.HazardStatus[id], h)
	}
	bm := map[string]Metric{}
	for _, m := range before.Scorecard {
		bm[m.ID] = m
	}
	for _, m := range after.Scorecard {
		cmp("metric:"+m.ID, bm[m.ID], m)
	}
	bb := map[string]slo.Status{}
	for _, b := range before.Budgets {
		bb[b.SLOID] = b
	}
	for _, b := range after.Budgets {
		cmp(b.SLOID, bb[b.SLOID], b)
	}
	bc := map[string]deploysafety.Condition{}
	for _, c := range before.DeploySafety.Conditions {
		bc[c.ID] = c
	}
	for _, c := range after.DeploySafety.Conditions {
		cmp("deploy:"+c.ID, bc[c.ID], c)
	}
	for id, st := range after.SelfTests {
		cmp(id, before.SelfTests[id], st)
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// VersionLabel formats a version number.
func VersionLabel(v int) string { return "v" + strconv.Itoa(v) }
