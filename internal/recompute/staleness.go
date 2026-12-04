package recompute

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"

	"gridrc/internal/model"
	"gridrc/internal/tiers"
)

// Hash is a short content hash: the first 48 bits of the SHA-256 of v's
// JSON encoding, enough to detect change between two versions of one item.
// It panics if v cannot be marshalled, which only a programming error
// (a channel or func in v) can cause.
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

// diffBasis explains how cur differs from old, one "<key> changed|added|removed"
// line per dependency, in key order. It returns nil when nothing differs.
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

// deriveProposals runs the tier rules over every loss scenario.
func deriveProposals(s *model.State) map[string]tiers.Proposal {
	out := map[string]tiers.Proposal{}
	for _, ls := range s.LossScenarios {
		out[ls.ID] = tiers.Propose(s, ls)
	}
	return out
}

// deriveStaleness maps each stale scenario, UCA and experiment to the
// reasons it is stale. Items absent from the map are up to date.
func deriveStaleness(s *model.State, proposals map[string]tiers.Proposal) map[string][]string {
	stale := map[string][]string{}
	for _, ls := range s.LossScenarios {
		if r := scenarioStaleReasons(s, ls, proposals[ls.ID]); len(r) > 0 {
			stale[ls.ID] = r
		}
	}
	for _, u := range s.UCAs {
		if u.AnalyzedBasis == nil {
			continue
		}
		if r := diffBasis(u.AnalyzedBasis, UCABasis(s, u)); len(r) > 0 {
			stale[u.ID] = r
		}
	}
	for _, e := range s.Experiments {
		if r := experimentStaleReasons(s, e); len(r) > 0 {
			stale[e.ID] = r
		}
	}
	// Scenarios whose experiments are stale are stale too.
	for _, e := range s.Experiments {
		if _, st := stale[e.ID]; !st {
			continue
		}
		for _, lsID := range e.LossScenarioIDs {
			stale[lsID] = appendUnique(stale[lsID], "linked experiment "+e.ID+" is stale")
		}
	}
	return stale
}

// scenarioStaleReasons reports dependencies that changed since the scenario
// was analysed and, for a confirmed tier, a proposal that has since moved.
func scenarioStaleReasons(s *model.State, ls *model.LossScenario, p tiers.Proposal) []string {
	var reasons []string
	if ls.AnalyzedBasis != nil {
		reasons = append(reasons, diffBasis(ls.AnalyzedBasis, ScenarioBasis(s, ls))...)
	}
	if t := ls.Tier; t != nil && t.State == model.ConfConfirmed && t.ProposalAtConfirm != "" && t.ProposalAtConfirm != p.Tier {
		reasons = append(reasons, fmt.Sprintf("proposal changed from %s to %s since confirmation", t.ProposalAtConfirm, p.Tier))
	}
	return reasons
}

// experimentStaleReasons reports how an experiment's unpatched result has
// drifted from its current basis. A different model version is mentioned
// only alongside a basis change; on its own it does not make the result stale.
func experimentStaleReasons(s *model.State, e *model.Experiment) []string {
	if e.Result == nil {
		return nil
	}
	r := diffBasis(e.Result.Basis, ExperimentBasis(s, e, false))
	if head := s.Head(); r != nil && head != nil && e.Result.ModelVersion != head.Version {
		r = append(r, fmt.Sprintf("ran on v%d, head is v%d", e.Result.ModelVersion, head.Version))
	}
	return r
}

func appendUnique(xs []string, x string) []string {
	if slices.Contains(xs, x) {
		return xs
	}
	return append(xs, x)
}
