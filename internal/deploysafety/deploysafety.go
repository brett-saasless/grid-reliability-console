// Package deploysafety evaluates the deploy-safety policy:
// rollouts are held during flexibility requests, below the SoC reserve floor, when the
// service's error budget is exhausted, or inside a GameDay window, and slowed
// when the budget is nearly spent.
package deploysafety

import (
	"fmt"
	"strings"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/internal/slo"
)

// Condition effects.
const (
	EffectHold = "hold"
	EffectSlow = "slow"
)

// Rollout outcomes returned by Decide.
const (
	OutcomeHeld       = "held"
	OutcomeSlowed     = "slowed"
	OutcomeInProgress = "in-progress"
)

// Condition is one hold or slow condition.
type Condition struct {
	ID        string       `json:"id"`
	RuleID    refusal.Code `json:"ruleId"`
	Effect    string       `json:"effect"` // EffectHold | EffectSlow
	Active    bool         `json:"active"`
	Text      string       `json:"text"`
	ServiceID string       `json:"serviceId,omitempty"`
}

// Status is the panel state.
type Status struct {
	Conditions []Condition `json:"conditions"`
	Held       bool        `json:"held"`
}

// SlowBelowPercent slows rollouts when a service's remaining error budget is
// under this percentage.
const SlowBelowPercent = 25.0

// Evaluate computes the global and per-service conditions.
func Evaluate(s *model.State, budgets []slo.Status) Status {
	var st Status
	dr := Condition{ID: "dr-event", RuleID: refusal.DeployDREvent, Effect: EffectHold, Text: "no flexibility request active"}
	for _, e := range s.GridEvents {
		if e.Active {
			dr.Active, dr.Text = true, fmt.Sprintf("%s %s is active", e.ID, e.Title)
		}
	}
	st.Conditions = append(st.Conditions, dr)
	floor := s.Param(sim.PSoCFloor)
	soc := Condition{ID: "soc-floor", RuleID: refusal.DeploySOCFloor, Effect: EffectHold}
	if len(s.Live) > 0 {
		l := s.Live[0]
		soc.Active = l.SoCPercent < floor
		soc.Text = fmt.Sprintf("twin SoC %.1f %% vs reserve floor %.1f %%", l.SoCPercent, floor)
	}
	st.Conditions = append(st.Conditions, soc)
	gd := Condition{ID: "gameday-window", RuleID: refusal.DeployGameDay, Effect: EffectHold, Text: "no GameDay running"}
	for _, g := range s.GameDays {
		if g.Status == "running" {
			gd.Active, gd.Text = true, fmt.Sprintf("%s %s is running", g.ID, g.Title)
		}
	}
	st.Conditions = append(st.Conditions, gd)
	worst := map[string]slo.Status{}
	for _, b := range budgets {
		if w, ok := worst[b.ServiceID]; !ok || b.BudgetRemainingPercent < w.BudgetRemainingPercent {
			worst[b.ServiceID] = b
		}
	}
	for _, svc := range s.Services {
		b, ok := worst[svc.ID]
		if !ok {
			continue
		}
		c := Condition{ID: "budget-" + svc.ID, ServiceID: svc.ID, RuleID: refusal.DeployErrorBudget, Effect: EffectHold,
			Text: fmt.Sprintf("%s error budget %.1f %% remaining", svc.Name, b.BudgetRemainingPercent)}
		switch {
		case b.Exhausted:
			c.Active = true
		case b.BudgetRemainingPercent < SlowBelowPercent:
			c.Active, c.Effect, c.RuleID = true, EffectSlow, refusal.DeployBudgetLow
		}
		st.Conditions = append(st.Conditions, c)
	}
	for _, c := range st.Conditions {
		if c.Active && c.Effect == EffectHold && c.ServiceID == "" {
			st.Held = true
		}
	}
	return st
}

// Decide returns the rollout outcome: a refusal naming every active hold
// condition, or "slowed"/"in-progress".
func Decide(st Status, serviceID string) (string, error) {
	var holds []Condition
	slow := false
	for _, c := range st.Conditions {
		if !c.Active || (c.ServiceID != "" && c.ServiceID != serviceID) {
			continue
		}
		if c.Effect == EffectHold {
			holds = append(holds, c)
		} else {
			slow = true
		}
	}
	if len(holds) > 0 {
		var msg strings.Builder
		msg.WriteString("rollout held:")
		for _, h := range holds {
			msg.WriteString(" " + h.Text + ";")
		}
		return OutcomeHeld, refusal.New(holds[0].RuleID, msg.String(), "wait until every named condition clears, then start the rollout again")
	}
	if slow {
		return OutcomeSlowed, nil
	}
	return OutcomeInProgress, nil
}
