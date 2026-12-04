// Package recompute derives everything downstream of the stored state:
// tier proposals, stale flags with reasons, assertion results on
// trace-bearing records, coverage scorecards, error budgets, evidence
// coverage and deploy-safety conditions.
//
// Staleness is a pure function of state: each analysed item stores the
// content hashes of what it depended on when it was last analysed (its
// basis). An item is stale when any dependency's current hash differs.
package recompute

import (
	"maps"
	"slices"
	"strconv"

	"gridrc/internal/deploysafety"
	"gridrc/internal/evidence"
	"gridrc/internal/model"
	"gridrc/internal/slo"
	"gridrc/internal/tiers"
	"gridrc/specs"
)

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

// Derive computes the derived view. Each step reads only state and the
// steps before it; the scorecard comes last because it summarises them all.
func Derive(s *model.State, sp *specs.Specs, traces TraceSource) *Derived {
	d := &Derived{}
	params := map[string]float64{}
	if head := s.Head(); head != nil {
		d.HeadVersion = head.Version
		params = head.Params
	}
	d.Proposals = deriveProposals(s)
	d.Stale = deriveStaleness(s, d.Proposals)
	d.UCAStatus = deriveUCAStatus(s)
	d.RecordResults = deriveRecordResults(s, traces, params)
	d.HazardStatus = deriveHazardStatus(s, d.Stale)
	d.SelfTests = deriveSelfTests(s, params)
	d.Budgets = deriveBudgets(s, sp.BurnAlerts)
	d.Evidence = evidence.Compute(s)
	d.DeploySafety = deploysafety.Evaluate(s, d.Budgets)
	d.Scorecard = deriveScorecard(s, d)
	return d
}

// Changes lists entity IDs whose derived view differs between two derivations,
// so the UI can highlight exactly what an edit changed.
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
	out := make([]string, 0, len(set)) // never nil: the API sends [] for no changes
	out = slices.AppendSeq(out, maps.Keys(set))
	slices.Sort(out)
	return out
}

// VersionLabel formats a version number.
func VersionLabel(v int) string { return "v" + strconv.Itoa(v) }
