package specs

import (
	"testing"

	"gridrc/internal/refusal"
)

func TestLoadAndValidate(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Params) < 20 || len(s.HardRules) != 2 || len(s.BurnAlerts) != 4 {
		t.Fatalf("unexpected spec sizes: %d params, %d rules, %d alerts", len(s.Params), len(s.HardRules), len(s.BurnAlerts))
	}
	if s.HardRules[0].ID != refusal.HardThermalRunaway || s.HardRules[1].ID != refusal.HardOTZone {
		t.Fatalf("hard rule IDs %s, %s do not match the refusal codes", s.HardRules[0].ID, s.HardRules[1].ID)
	}
	for k, p := range s.Params {
		if p.Unit == "" || p.Source == "" {
			t.Errorf("param %s lacks unit or source", k)
		}
	}
	if err := s.ValidateParam("safety.socReserveFloorPercent", 95); err == nil {
		t.Fatal("expected out-of-range refusal")
	} else if r, ok := refusal.As(err); !ok || r.RuleID != refusal.ParamRange || r.Target != "safety.socReserveFloorPercent" {
		t.Fatalf("unexpected refusal %v", err)
	}
	if err := s.ValidateParam("ems.dedupeSetpoints", 0.5); err == nil {
		t.Fatal("expected bool refusal")
	}
	if err := s.ValidateParam("safety.socReserveFloorPercent", 40); err != nil {
		t.Fatal(err)
	}
	fault := map[string]any{"id": "F-1", "name": "dip", "kind": "voltage-dip", "pathType": "electrical", "injector": "twin",
		"targetNodeId": "N-PCS", "params": map[string]any{"depthPU": 1.4}}
	err = s.ValidateEntity("#Fault", fault)
	r, ok := refusal.As(err)
	if !ok || r.Field != "params.depthPU" {
		t.Fatalf("expected depthPU refusal, got %v", err)
	}
	fault["params"] = map[string]any{"depthPU": 0.5}
	if err := s.ValidateEntity("#Fault", fault); err != nil {
		t.Fatal(err)
	}
}

func TestCompileSLO(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	good := `service: "api-gateway"
name: "gateway-availability"
description: "Non-5xx responses"
objectivePercent: 99.9
windowDays: 30
indicator: {
	good: "sum(rate(http_requests_total{code!~\"5..\"}[{{.window}}]))"
	total: "sum(rate(http_requests_total[{{.window}}]))"
}`
	spec, err := s.CompileSLO(good)
	if err != nil || spec.ObjectivePercent != 99.9 {
		t.Fatalf("good SLO: %+v %v", spec, err)
	}
	bad := "service: \"api-gateway\"\nname: \"x\"\ndescription: \"d\"\nobjectivePercent: 100.5\nwindowDays: 30\nindicator: {good: \"a\", total: \"b\"}"
	_, err = s.CompileSLO(bad)
	r, ok := refusal.As(err)
	if !ok || r.RuleID != refusal.SpecInvalidCUE || r.Line != 4 {
		t.Fatalf("expected refusal on line 4, got %+v", r)
	}
	_, err = s.CompileSLO("service: \"api-gateway\"\nname: ")
	if _, ok := refusal.As(err); !ok {
		t.Fatalf("expected syntax refusal, got %v", err)
	}
}
