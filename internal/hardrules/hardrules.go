// Package hardrules owns the R10 hard rules' protection against change
// (brief R10, R65; security finding C1). The rules themselves are fixed in
// code (internal/tiers) and their text is embedded at build time
// (specs/hardrules.cue, checked by digest at load). What an evaluator can
// edit is the model the rules read: scenario flags, linked faults, node
// zones. This package makes hard-rule status one-way, so no edit, import or
// preset can move a scenario or node out from under a rule it was under.
package hardrules

import (
	"fmt"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/tiers"
)

// Protected says whether an entity id came from the seed. The seed's
// hard-rule scenarios and OT/plant nodes are fixed; ones an evaluator created
// can be corrected or removed until a tier is set on them.
type Protected func(id string) bool

// CheckNoDowngrade refuses a change from prev to next that takes a protected
// loss scenario (from the seed, or carrying a tier) out of the thermal-runaway
// / fire-protection rule or out of the OT-zone rule, or removes it; or that
// relabels or removes a seed OT node or plant asset. It runs on every write,
// whatever path made it. Reset to seed is always the way back.
func CheckNoDowngrade(prev, next *model.State, seed Protected) error {
	for _, ls := range prev.LossScenarios {
		pf := tiers.FactsOf(prev, ls)
		if !pf.FireDefeating && !pf.ReachesOT {
			continue
		}
		if !seed(ls.ID) && ls.Tier == nil {
			continue
		}
		nls := next.Scenario(ls.ID)
		if nls == nil {
			return refusal.Newf(refusal.RuleHardReadOnly, "keep the scenario, or reset the workspace to seed",
				"%s is under a hard rule and cannot be deleted", ls.ID).With(ls.ID, "")
		}
		nf := tiers.FactsOf(next, nls)
		if pf.FireDefeating && !nf.FireDefeating {
			return refusal.Newf(refusal.RuleHardReadOnly, "keep its thermal-runaway and fire-protection flags and its fire-defeating faults, or reset to seed",
				"%s could induce thermal runaway or defeat fire protection; that classification is simulation-only forever and no edit or import can remove it", ls.ID).With(ls.ID, "thermalRunaway")
		}
		if pf.ReachesOT && !nf.ReachesOT {
			return refusal.Newf(refusal.RuleHardReadOnly, "keep the scenario's path to the OT zone",
				"%s reaches an OT zone; no edit or import can take it out of the OT-zone rule", ls.ID).With(ls.ID, "faultIds")
		}
	}
	for _, n := range prev.Nodes {
		if !seed(n.ID) {
			continue
		}
		nn := next.Node(n.ID)
		if n.Zone == "OT" && (nn == nil || nn.Zone != "OT") {
			return refusal.Newf(refusal.RuleHardReadOnly, "keep the node in the OT zone",
				"%s is an OT-zone node; its zone is fixed by the OT-zone rule and it cannot be relabelled or removed", n.ID).With(n.ID, "zone")
		}
		if n.PlantAsset != "" && n.PlantAsset != "none" && (nn == nil || nn.PlantAsset != n.PlantAsset) {
			return refusal.Newf(refusal.RuleHardReadOnly, "keep the node's plant asset",
				"%s is plant asset %s; the controls/EE confirmation rule depends on it, so it cannot be relabelled or removed", n.ID, n.PlantAsset).With(n.ID, "plantAsset")
		}
	}
	return nil
}

// SelfTest proves on the seed, at boot, that the hard rules hold: every
// fire-defeating scenario refuses GameDay and software chaos for every
// persona role, and clearing its flags and faults is refused as a
// downgrade. A failure stops the server (R21: a rule that cannot be shown
// to work is not trusted).
func SelfTest(seed *model.State) error {
	found := 0
	for _, ls := range seed.LossScenarios {
		if !tiers.FactsOf(seed, ls).FireDefeating {
			continue
		}
		found++
		for _, role := range model.Roles {
			p := &model.Persona{ID: "self-test", Name: "self-test", Role: role}
			for _, tier := range []string{model.TierGameDay, model.TierSoftwareChaos} {
				if tiers.CheckConfirm(seed, ls, tier, p) == nil {
					return fmt.Errorf("hard-rule self-test: %s confirmed as %s by %s", ls.ID, tier, role)
				}
			}
		}
		next := seed.Clone()
		c := next.Scenario(ls.ID)
		c.ThermalRunaway, c.FireProtectionDefeat, c.FaultIDs = false, false, nil
		if CheckNoDowngrade(seed, next, func(string) bool { return true }) == nil {
			return fmt.Errorf("hard-rule self-test: clearing %s's flags and faults was not refused", ls.ID)
		}
	}
	if found == 0 {
		return fmt.Errorf("hard-rule self-test: the seed has no fire-defeating scenario to test")
	}
	return nil
}
