// Package slo computes multiwindow multi-burn-rate status and error budget
// for CUE-authored SLOs, and exports them to OpenSLO v1 and Prometheus rules.
// Burn-rate math follows the Google SRE Workbook.
package slo

import (
	"fmt"
	"math"
	"strings"

	"gridrc/internal/model"
	"gridrc/specs"
)

// SLO states, from best to worst.
const (
	StateOK        = "ok"
	StateTicket    = "ticket"
	StatePage      = "page"
	StateExhausted = "exhausted"
)

// minAllowedBadRatio stands in for a zero error budget (a 100 % objective)
// so burn rates stay finite.
const minAllowedBadRatio = 1e-9

// AlertState is one evaluated burn-rate alert pair.
type AlertState struct {
	Severity  string  `json:"severity"`
	Long      string  `json:"long"`
	Short     string  `json:"short"`
	Factor    float64 `json:"factor"`
	LongBurn  float64 `json:"longBurn"`
	ShortBurn float64 `json:"shortBurn"`
	Firing    bool    `json:"firing"`
}

// Status is the derived state of one SLO.
type Status struct {
	SLOID                  string       `json:"sloId"`
	ServiceID              string       `json:"serviceId"`
	BudgetRemainingPercent float64      `json:"budgetRemainingPercent"`
	Exhausted              bool         `json:"exhausted"`
	Alerts                 []AlertState `json:"alerts"`
	State                  string       `json:"state"` // StateOK | StateTicket | StatePage | StateExhausted
}

// ratio returns the observed bad-event ratio for window.
func ratio(s *model.SLO, window string) (float64, bool) {
	for _, w := range s.Observed {
		if w.Window == window {
			return w.BadRatio, true
		}
	}
	return 0, false
}

// Evaluate computes budget and alert state. A window with no observation
// counts as zero bad events.
func Evaluate(s *model.SLO, alerts []specs.BurnAlert) Status {
	st := Status{SLOID: s.ID, ServiceID: s.ServiceID, State: StateOK}
	allowed := 1 - s.ObjectivePercent/100
	if allowed <= 0 {
		allowed = minAllowedBadRatio
	}
	bad30, _ := ratio(s, fmt.Sprintf("%dd", s.WindowDays))
	st.BudgetRemainingPercent = math.Round((1-bad30/allowed)*1000) / 10
	st.Exhausted = st.BudgetRemainingPercent <= 0
	for _, a := range alerts {
		l, _ := ratio(s, a.Long)
		sh, _ := ratio(s, a.Short)
		as := AlertState{Severity: a.Severity, Long: a.Long, Short: a.Short, Factor: a.Factor,
			LongBurn: math.Round(l/allowed*100) / 100, ShortBurn: math.Round(sh/allowed*100) / 100}
		as.Firing = as.LongBurn > a.Factor && as.ShortBurn > a.Factor
		if as.Firing {
			if a.Severity == "page" { // severity as named in specs/slo.cue burnRateAlerts
				st.State = StatePage
			} else if st.State == StateOK {
				st.State = StateTicket
			}
		}
		st.Alerts = append(st.Alerts, as)
	}
	if st.Exhausted {
		st.State = StateExhausted
	}
	return st
}

// Apply copies a compiled spec into the SLO's derived fields.
func Apply(s *model.SLO, spec specs.SLOSpec, serviceID string) {
	s.ServiceID = serviceID
	s.Name = spec.Name
	s.Description = spec.Description
	s.ObjectivePercent = spec.ObjectivePercent
	s.WindowDays = spec.WindowDays
	s.GoodQuery = spec.Indicator.Good
	s.TotalQuery = spec.Indicator.Total
}

// q double-quotes s for a YAML scalar.
func q(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// render substitutes window into a query's {{.window}} placeholder.
func render(query, window string) string { return strings.ReplaceAll(query, "{{.window}}", window) }

// OpenSLO renders an SLO as OpenSLO v1 YAML.
func OpenSLO(s *model.SLO, service string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "apiVersion: openslo/v1\nkind: SLO\nmetadata:\n  name: %s\n  displayName: %s\nspec:\n", s.Name, q(s.Description))
	fmt.Fprintf(&b, "  service: %s\n  description: %s\n", service, q(s.Description))
	fmt.Fprintf(&b, "  indicator:\n    metadata:\n      name: %s-sli\n    spec:\n      ratioMetric:\n        counter: true\n", s.Name)
	fmt.Fprintf(&b, "        good:\n          metricSource:\n            type: Prometheus\n            spec:\n              query: %s\n", q(render(s.GoodQuery, "1m")))
	fmt.Fprintf(&b, "        total:\n          metricSource:\n            type: Prometheus\n            spec:\n              query: %s\n", q(render(s.TotalQuery, "1m")))
	fmt.Fprintf(&b, "  timeWindow:\n    - duration: %dd\n      isRolling: true\n  budgetingMethod: Occurrences\n", s.WindowDays)
	fmt.Fprintf(&b, "  objectives:\n    - displayName: %s\n      target: %s\n", q(s.Name), trimFloat(s.ObjectivePercent/100))
	return b.String()
}

// PrometheusRules renders recording rules and multiwindow burn-rate alerts.
func PrometheusRules(s *model.SLO, service string, alerts []specs.BurnAlert) string {
	windows := map[string]bool{}
	for _, a := range alerts {
		windows[a.Long], windows[a.Short] = true, true
	}
	order := []string{"5m", "30m", "1h", "2h", "6h", "1d", "3d"} // shortest first
	allowed := 1 - s.ObjectivePercent/100
	var b strings.Builder
	fmt.Fprintf(&b, "groups:\n  - name: slo-%s\n    rules:\n", s.Name)
	for _, w := range order {
		if !windows[w] {
			continue
		}
		fmt.Fprintf(&b, "      - record: slo:sli_error:ratio_rate%s\n        expr: 1 - ((%s) / (%s))\n        labels:\n          slo: %s\n          service: %s\n",
			w, render(s.GoodQuery, w), render(s.TotalQuery, w), s.Name, service)
	}
	for _, a := range alerts {
		fmt.Fprintf(&b, "      - alert: SLOBurnRate%s%s\n        expr: |\n          slo:sli_error:ratio_rate%s{slo=%q} > (%s * %s)\n          and\n          slo:sli_error:ratio_rate%s{slo=%q} > (%s * %s)\n",
			capitalize(a.Severity), a.Long, a.Long, s.Name, trimFloat(a.Factor), trimFloat(allowed),
			a.Short, s.Name, trimFloat(a.Factor), trimFloat(allowed))
		fmt.Fprintf(&b, "        labels:\n          severity: %s\n          slo: %s\n          service: %s\n        annotations:\n          summary: %s\n",
			a.Severity, s.Name, service, q(fmt.Sprintf("%s burning error budget at >%sx over %s and %s", s.Name, trimFloat(a.Factor), a.Long, a.Short)))
	}
	return b.String()
}

// capitalize upper-cases the first byte of an ASCII word.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// trimFloat formats f without trailing zeros.
func trimFloat(f float64) string {
	s := fmt.Sprintf("%.6f", f)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
