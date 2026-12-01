package tiers

import (
	"testing"

	"gridrc/internal/model"
)

func state() *model.State {
	return &model.State{
		Nodes: []*model.Node{
			{ID: "N-IT", Zone: "IT", PlantAsset: "none"}, {ID: "N-SVC", Zone: "IT", PlantAsset: "none"},
			{ID: "N-EMS", Zone: "OT", PlantAsset: "PLC"}, {ID: "N-BESS", Zone: "OT", PlantAsset: "BESS"},
		},
		ControlActions: []*model.ControlAction{{ID: "CA-IT", FromID: "N-IT", ToID: "N-SVC"}, {ID: "CA-OT", FromID: "N-IT", ToID: "N-EMS"}},
		UCAs:           []*model.UCA{{ID: "UCA-IT", ControlActionID: "CA-IT"}, {ID: "UCA-OT", ControlActionID: "CA-OT"}},
		Faults: []*model.Fault{
			{ID: "F-sw", Kind: "service-outage", PathType: "software", Injector: "software-chaos", TargetNodeID: "N-IT"},
			{ID: "F-dip", Kind: "voltage-dip", PathType: "electrical", Injector: "twin", TargetNodeID: "N-IT"},
			{ID: "F-cool", Kind: "cooling-loss", PathType: "thermal", Injector: "twin", TargetNodeID: "N-BESS"},
		},
	}
}

func TestRuleOrder(t *testing.T) {
	s := state()
	cases := []struct {
		name   string
		ls     model.LossScenario
		tier   string
		roles  []string
		locked bool
	}{
		{"IT-only software fault", model.LossScenario{ID: "LS-a", UCAID: "UCA-IT", EventClass: "failure", FaultIDs: []string{"F-sw"}}, model.TierSoftwareChaos, []string{"sre", "infra", "controls-ee"}, false},
		{"reaches OT", model.LossScenario{ID: "LS-b", UCAID: "UCA-OT", EventClass: "failure", FaultIDs: []string{"F-sw"}}, model.TierGameDay, []string{"controls-ee"}, false},
		{"grid disturbance", model.LossScenario{ID: "LS-c", UCAID: "UCA-IT", EventClass: "failure", FaultIDs: []string{"F-dip"}}, model.TierSimulationOnly, []string{"sre", "infra", "controls-ee"}, false},
		{"disaster", model.LossScenario{ID: "LS-d", UCAID: "UCA-IT", EventClass: "disaster", FaultIDs: []string{"F-sw"}}, model.TierSimulationOnly, []string{"sre", "infra", "controls-ee"}, false},
		{"flagged thermal runaway", model.LossScenario{ID: "LS-e", UCAID: "UCA-IT", EventClass: "failure", ThermalRunaway: true}, model.TierSimulationOnly, []string{"sre", "infra", "controls-ee"}, true},
		{"fire-defeating fault without flag", model.LossScenario{ID: "LS-f", UCAID: "UCA-IT", EventClass: "failure", FaultIDs: []string{"F-cool"}}, model.TierSimulationOnly, []string{"controls-ee"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ls := c.ls
			p := Propose(s, &ls)
			if p.Tier != c.tier || p.Locked != c.locked || len(p.ConfirmRoles) != len(c.roles) {
				t.Fatalf("got %+v", p)
			}
		})
	}
}

func TestStoredTierAndInjector(t *testing.T) {
	s := state()
	ls := &model.LossScenario{ID: "LS-x", UCAID: "UCA-OT", FaultIDs: []string{"F-sw"}, Tier: &model.TierConfirmation{Tier: model.TierSoftwareChaos}}
	if CheckStoredTier(s, ls) == nil {
		t.Fatal("software chaos on an OT-reaching scenario must be refused")
	}
	ls.Tier.Tier = model.TierGameDay
	if err := CheckStoredTier(s, ls); err != nil {
		t.Fatal(err)
	}
	if CheckInjector(s, &model.Fault{ID: "F", Injector: "software-chaos", TargetNodeID: "N-EMS"}) == nil {
		t.Fatal("software-chaos injector into an OT zone must be refused")
	}
	if CheckInjector(s, &model.Fault{ID: "F", Kind: "bms-trip-suppressed", Injector: "software-chaos", TargetNodeID: "N-IT"}) == nil {
		t.Fatal("fire-defeating faults are twin-only")
	}
	p := &model.Persona{Name: "x", Role: model.RoleInfra}
	if CheckConfirm(s, &model.LossScenario{ID: "LS-y", UCAID: "UCA-OT", FaultIDs: []string{"F-sw"}}, model.TierGameDay, p) == nil {
		t.Fatal("infra cannot confirm a plant-touching tier")
	}
}
