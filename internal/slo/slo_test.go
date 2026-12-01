package slo

import (
	"strings"
	"testing"

	"gridrc/internal/model"
	"gridrc/specs"
)

var alerts = []specs.BurnAlert{{Severity: "page", Long: "1h", Short: "5m", Factor: 14.4}, {Severity: "ticket", Long: "3d", Short: "6h", Factor: 1}}

func TestBudgetAndBurn(t *testing.T) {
	s := &model.SLO{ID: "SLO-x", ServiceID: "SVC-1", ObjectivePercent: 99.9, WindowDays: 30, Name: "x", GoodQuery: "g[{{.window}}]", TotalQuery: "t[{{.window}}]",
		Observed: []model.SLOWindow{{Window: "30d", BadRatio: 0.0004}, {Window: "1h", BadRatio: 0.02}, {Window: "5m", BadRatio: 0.03}, {Window: "3d", BadRatio: 0.0005}, {Window: "6h", BadRatio: 0.0002}}}
	st := Evaluate(s, alerts)
	if st.BudgetRemainingPercent != 60 || st.Exhausted {
		t.Fatalf("budget: %+v", st)
	}
	if !st.Alerts[0].Firing || st.Alerts[0].LongBurn != 20 || st.State != "page" {
		t.Fatalf("page alert should fire at 20x/30x: %+v", st.Alerts[0])
	}
	if st.Alerts[1].Firing {
		t.Fatal("ticket needs both windows above 1x")
	}
	s.Observed[0].BadRatio = 0.0011
	if st := Evaluate(s, alerts); !st.Exhausted || st.State != "exhausted" {
		t.Fatalf("budget should be exhausted: %+v", st)
	}
	y := OpenSLO(s, "api-gateway")
	if !strings.Contains(y, "apiVersion: openslo/v1") || !strings.Contains(y, "target: 0.999") || !strings.Contains(y, "g[1m]") {
		t.Fatalf("openslo: %s", y)
	}
	r := PrometheusRules(s, "api-gateway", alerts)
	if !strings.Contains(r, "slo:sli_error:ratio_rate1h") || !strings.Contains(r, "(14.4 * 0.001)") {
		t.Fatalf("rules: %s", r)
	}
}
