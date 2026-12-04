// Package tiers is the tier-rule engine. Rules propose a tier (software
// chaos, supervised GameDay, or simulation-only) with reasons; only a named
// human confirms, and the engine never confirms on its own. The hard rules
// (thermal runaway / fire protection, and the OT zone) constrain which tiers
// can be confirmed.
package tiers

import (
	"fmt"
	"maps"
	"slices"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
)

// Reason is one rule that fired, shown beside the proposal.
type Reason struct {
	RuleID refusal.Code `json:"ruleId"`
	Text   string       `json:"text"`
}

// Proposal is the engine's output for one loss scenario.
type Proposal struct {
	ScenarioID   string   `json:"scenarioId"`
	Tier         string   `json:"tier"`
	Reasons      []Reason `json:"reasons"`
	Allowed      []string `json:"allowed"`
	Locked       bool     `json:"locked"`
	TouchesPlant []string `json:"touchesPlant"`
	ReachesOT    bool     `json:"reachesOT"`
	ConfirmRoles []string `json:"confirmRoles"`
}

// Facts are the scenario properties the rules read.
type Facts struct {
	FireDefeating bool
	Electrical    bool
	Disaster      bool
	ReachesOT     bool
	Plant         []string
}

// FactsOf derives rule inputs from state. Fire-defeating is the scenario's
// own flags OR any linked fault of a fire-defeating kind, so clearing a flag
// can never move such a scenario out of simulation-only.
func FactsOf(s *model.State, ls *model.LossScenario) Facts {
	f := Facts{FireDefeating: ls.ThermalRunaway || ls.FireProtectionDefeat, Disaster: ls.EventClass == "disaster"}
	plant := map[string]bool{}
	addNode := func(id string) {
		n := s.Node(id)
		if n == nil {
			return
		}
		if n.Zone == "OT" {
			f.ReachesOT = true
		}
		if n.PlantAsset != "" && n.PlantAsset != "none" {
			plant[n.PlantAsset] = true
		}
	}
	for _, fid := range ls.FaultIDs {
		flt := s.Fault(fid)
		if flt == nil {
			continue
		}
		if sim.FireProtectionDefeating(flt.Kind) {
			f.FireDefeating = true
		}
		if flt.PathType == "electrical" {
			f.Electrical = true
		}
		addNode(flt.TargetNodeID)
	}
	if u := s.UCA(ls.UCAID); u != nil {
		if ca := s.ControlAction(u.ControlActionID); ca != nil {
			addNode(ca.ToID)
		}
	}
	f.Plant = slices.Sorted(maps.Keys(plant))
	return f
}

// Propose runs the rules in order. The first matching rule sets the tier.
func Propose(s *model.State, ls *model.LossScenario) Proposal {
	f := FactsOf(s, ls)
	p := Proposal{ScenarioID: ls.ID, TouchesPlant: f.Plant, ReachesOT: f.ReachesOT}
	p.Allowed = []string{model.TierSoftwareChaos, model.TierGameDay, model.TierSimulationOnly}
	if f.ReachesOT {
		p.Allowed = []string{model.TierGameDay, model.TierSimulationOnly}
	}
	switch {
	case f.FireDefeating:
		p.Tier, p.Locked = model.TierSimulationOnly, true
		p.Allowed = []string{model.TierSimulationOnly}
		p.Reasons = append(p.Reasons, Reason{refusal.HardThermalRunaway, "could induce thermal runaway or defeat BESS fire protection: simulation-only, forever"})
	case f.Electrical:
		p.Tier = model.TierSimulationOnly
		p.Reasons = append(p.Reasons, Reason{refusal.TierGridDisturbance, "a grid disturbance cannot be produced by a software injector; rehearse it in the twin and evidence it through commissioning"})
	case f.Disaster:
		p.Tier = model.TierSimulationOnly
		p.Reasons = append(p.Reasons, Reason{refusal.TierDisaster, "beyond-system impact (disaster class) is not rehearsed on equipment"})
	case f.ReachesOT:
		p.Tier = model.TierGameDay
		p.Reasons = append(p.Reasons, Reason{refusal.HardOTZone, "reaches an OT zone, which is closed to injectors: supervised GameDay at most"})
	default:
		p.Tier = model.TierSoftwareChaos
		p.Reasons = append(p.Reasons, Reason{refusal.TierITOnly, "every fault targets IT-zone software: software chaos with an automated abort"})
	}
	if f.ReachesOT && p.Tier != model.TierGameDay {
		p.Reasons = append(p.Reasons, Reason{refusal.HardOTZone, "reaches an OT zone: software chaos is never allowed"})
	}
	if len(f.Plant) > 0 {
		p.ConfirmRoles = []string{model.RoleControlsEE}
		p.Reasons = append(p.Reasons, Reason{refusal.ConfirmControlsEE, fmt.Sprintf("touches %v: only a controls/EE persona can confirm", f.Plant)})
	} else {
		p.ConfirmRoles = slices.Clone(model.EditorRoles)
	}
	return p
}

// CheckConfirm decides whether persona may confirm tier on a scenario.
// It enforces the hard rules first, then the controls/EE role rule.
func CheckConfirm(s *model.State, ls *model.LossScenario, tier string, persona *model.Persona) error {
	p := Propose(s, ls)
	if tier != model.TierSoftwareChaos && tier != model.TierGameDay && tier != model.TierSimulationOnly {
		return refusal.Newf(refusal.ConfirmTier, "choose software-chaos, gameday or simulation-only", "%q is not a tier", tier).With(ls.ID, "tier")
	}
	if !model.Contains(p.Allowed, tier) {
		if p.Locked {
			return refusal.Newf(refusal.HardThermalRunaway, "confirm simulation-only; this rule cannot be changed by any persona",
				"%s could induce thermal runaway or defeat fire protection: it is simulation-only forever and cannot be %s", ls.ID, tier).With(ls.ID, "tier")
		}
		return refusal.Newf(refusal.HardOTZone, "confirm gameday or simulation-only",
			"%s reaches an OT zone: software chaos is not allowed there", ls.ID).With(ls.ID, "tier")
	}
	if persona == nil {
		return refusal.New(refusal.NoPersona, "no signed-in persona", "pick a persona in the top bar").With(ls.ID, "tier")
	}
	if !model.Contains(p.ConfirmRoles, persona.Role) {
		if len(p.TouchesPlant) > 0 {
			return refusal.Newf(refusal.ConfirmControlsEE, "switch to a controls/EE persona to confirm",
				"%s touches %v: only a controls/EE persona can confirm its tier; %s is %s", ls.ID, p.TouchesPlant, persona.Name, persona.Role).With(ls.ID, "tier")
		}
		return refusal.Newf(refusal.EditRights, "switch to an SRE, infra or controls/EE persona",
			"%s (%s) cannot confirm tiers", persona.Name, persona.Role).With(ls.ID, "tier")
	}
	return nil
}

// CheckStoredTier enforces the hard rules on a tier already on a scenario, so
// an edit or import that sets one directly is refused exactly like the UI.
func CheckStoredTier(s *model.State, ls *model.LossScenario) error {
	if ls.Tier == nil {
		return nil
	}
	p := Propose(s, ls)
	// A confirmation stands only while its confirmer's role could still make
	// it: an edit that later links the scenario to a plant asset voids an SRE
	// confirmation instead of leaving it in place.
	if ls.Tier.State == model.ConfConfirmed && !model.Contains(p.ConfirmRoles, ls.Tier.PersonaRole) {
		return refusal.Newf(refusal.ConfirmControlsEE, "clear the tier first, then have a controls/EE persona confirm it",
			"%s touches %v and its tier was confirmed by a %s persona; only %v can confirm it", ls.ID, p.TouchesPlant, ls.Tier.PersonaRole, p.ConfirmRoles).With(ls.ID, "tier")
	}
	if model.Contains(p.Allowed, ls.Tier.Tier) {
		return nil
	}
	if p.Locked {
		return refusal.Newf(refusal.HardThermalRunaway, "set its tier to simulation-only, or remove the tier",
			"%s could induce thermal runaway or defeat fire protection: tier %s is not allowed, it is simulation-only forever", ls.ID, ls.Tier.Tier).With(ls.ID, "tier")
	}
	return refusal.Newf(refusal.HardOTZone, "set its tier to gameday or simulation-only",
		"%s reaches an OT zone: tier %s is not allowed", ls.ID, ls.Tier.Tier).With(ls.ID, "tier")
}

// CheckInjector enforces the OT-zone and fire-protection hard rules on a
// fault's injector: a software-chaos injector may only target IT-zone nodes
// and never a fire-defeating fault kind.
func CheckInjector(s *model.State, f *model.Fault) error {
	if f.Injector != "software-chaos" {
		return nil
	}
	n := s.Node(f.TargetNodeID)
	if n != nil && n.Zone == "OT" {
		return refusal.Newf(refusal.HardOTZone, "use the twin injector, or target an IT-zone node",
			"%s: a software-chaos injector cannot target %s, which is in an OT zone", f.ID, n.ID).With(f.ID, "injector")
	}
	if sim.FireProtectionDefeating(f.Kind) {
		return refusal.Newf(refusal.HardThermalRunaway, "use the twin injector",
			"%s: a %s fault can only be injected in the twin", f.ID, f.Kind).With(f.ID, "injector")
	}
	return nil
}
