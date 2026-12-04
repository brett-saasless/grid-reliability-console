package deploysafety

import (
	"testing"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/slo"
)

func TestHoldSlowAndClear(t *testing.T) {
	s := &model.State{
		Versions: []*model.ModelVersion{{Version: 1, Params: map[string]float64{"safety.socReserveFloorPercent": 50}}},
		Live:     []*model.Live{{ID: "LIVE-1", SoCPercent: 78}},
		Services: []*model.Service{{ID: "SVC-1", Name: "api-gateway"}, {ID: "SVC-2", Name: "authn"}},
	}
	budgets := []slo.Status{{SLOID: "a", ServiceID: "SVC-1", BudgetRemainingPercent: 60}, {SLOID: "b", ServiceID: "SVC-2", BudgetRemainingPercent: 8}}
	st := Evaluate(s, budgets)
	if out, err := Decide(st, "SVC-1"); err != nil || out != "in-progress" {
		t.Fatalf("clear: %s %v", out, err)
	}
	if out, err := Decide(st, "SVC-2"); err != nil || out != "slowed" {
		t.Fatalf("low budget slows: %s %v", out, err)
	}
	s.Live[0].SoCPercent = 40
	_, err := Decide(Evaluate(s, budgets), "SVC-1")
	if r, ok := refusal.As(err); !ok || r.RuleID != refusal.DeploySOCFloor {
		t.Fatalf("below floor holds: %v", err)
	}
	s.Live[0].SoCPercent = 78
	s.GridEvents = []*model.GridEvent{{ID: "EVT-1", Title: "DR", Active: true}}
	_, err = Decide(Evaluate(s, budgets), "SVC-1")
	if r, ok := refusal.As(err); !ok || r.RuleID != refusal.DeployDREvent {
		t.Fatalf("DR holds: %v", err)
	}
}
