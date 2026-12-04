package recompute

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"gridrc/internal/assert"
	"gridrc/internal/deploysafety"
	"gridrc/internal/evidence"
	"gridrc/internal/model"
	"gridrc/internal/slo"
	"gridrc/internal/tiers"
	"gridrc/specs"
)

func TestPct(t *testing.T) {
	tests := []struct {
		n, d int
		want *float64
	}{
		{0, 0, nil},
		{3, 0, nil},
		{0, 4, new(0.0)},
		{4, 4, new(100.0)},
		{1, 3, new(33.3)},
		{2, 3, new(66.7)},
		{1, 16, new(6.3)}, // 6.25 rounds half up
	}
	for _, tt := range tests {
		got := pct(tt.n, tt.d)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("pct(%d, %d) = %s, want %s", tt.n, tt.d, fmtPtr(got), fmtPtr(tt.want))
		}
	}
}

func TestDiffBasis(t *testing.T) {
	tests := []struct {
		name     string
		old, cur map[string]string
		want     []string
	}{
		{"identical", map[string]string{"a": "1"}, map[string]string{"a": "1"}, nil},
		{"both empty", nil, map[string]string{}, nil},
		{"changed", map[string]string{"a": "1"}, map[string]string{"a": "2"}, []string{"a changed"}},
		{"added", map[string]string{}, map[string]string{"a": "1"}, []string{"a added"}},
		{"removed", map[string]string{"a": "1"}, map[string]string{}, []string{"a removed"}},
		{
			"current keys in order, then removals",
			map[string]string{"b": "1", "c": "1", "z": "1"},
			map[string]string{"a": "1", "b": "2", "c": "1"},
			[]string{"a added", "b changed", "z removed"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := diffBasis(tt.old, tt.cur); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("diffBasis = %q, want %q", got, tt.want)
			}
		})
	}
}

// analysedState is a minimal control structure in which UCA-1, LS-1 and
// EXP-1 were all analysed (or run) against the current state, so nothing
// is stale until a test edits it.
func analysedState() *model.State {
	s := &model.State{
		Nodes: []*model.Node{
			{ID: "N-1", Name: "EMS", Type: "controller", Zone: "IT"},
			{ID: "N-2", Name: "PCS", Type: "process", Zone: "OT"},
		},
		ControlActions: []*model.ControlAction{{ID: "CA-1", Name: "dispatch setpoint", FromID: "N-1", ToID: "N-2"}},
		UCAs:           []*model.UCA{{ID: "UCA-1", ControlActionID: "CA-1", Type: "provided", Text: "setpoint during DR"}},
		Faults:         []*model.Fault{{ID: "F-1", Kind: "stale-telemetry", Params: map[string]float64{"delayS": 5}}},
		LossScenarios:  []*model.LossScenario{{ID: "LS-1", UCAID: "UCA-1", FaultIDs: []string{"F-1"}}},
		Experiments:    []*model.Experiment{{ID: "EXP-1", LossScenarioIDs: []string{"LS-1"}}},
		Versions:       []*model.ModelVersion{{Version: 1, Params: map[string]float64{"socFloorPercent": 20}}},
	}
	s.UCAs[0].AnalyzedBasis = UCABasis(s, s.UCAs[0])
	s.LossScenarios[0].AnalyzedBasis = ScenarioBasis(s, s.LossScenarios[0])
	e := s.Experiments[0]
	e.Result = &model.ExpResult{ModelVersion: 1, Basis: ExperimentBasis(s, e, false)}
	return s
}

func addHead(s *model.State, params map[string]float64) {
	s.Versions = append(s.Versions, &model.ModelVersion{Version: s.Head().Version + 1, Params: params})
}

func TestStaleness(t *testing.T) {
	proposals := map[string]tiers.Proposal{"LS-1": {Tier: model.TierSimulationOnly}}
	tests := []struct {
		name string
		edit func(s *model.State)
		want map[string][]string
	}{
		{
			name: "nothing changed",
			edit: func(s *model.State) {},
			want: map[string][]string{},
		},
		{
			name: "linked fault edited",
			edit: func(s *model.State) { s.Faults[0].Params["delayS"] = 30 },
			want: map[string][]string{"LS-1": {"fault F-1 changed"}},
		},
		{
			name: "fault unlinked",
			edit: func(s *model.State) { s.LossScenarios[0].FaultIDs = nil },
			want: map[string][]string{"LS-1": {"fault F-1 removed"}},
		},
		{
			name: "UCA text edited",
			edit: func(s *model.State) { s.UCAs[0].Text = "setpoint after DR" },
			want: map[string][]string{"LS-1": {"uca UCA-1 changed"}},
		},
		{
			name: "control action edited reaches the UCA, scenario and experiment",
			edit: func(s *model.State) { s.ControlActions[0].Via = "modbus" },
			want: map[string][]string{
				"UCA-1": {"control-action CA-1 changed"},
				"LS-1":  {"control-action CA-1 changed", "linked experiment EXP-1 is stale"},
				"EXP-1": {"control-structure changed"},
			},
		},
		{
			name: "scenario never analysed is not stale",
			edit: func(s *model.State) {
				s.LossScenarios[0].AnalyzedBasis = nil
				s.Faults[0].Params["delayS"] = 30
			},
			want: map[string][]string{},
		},
		{
			name: "confirmed tier whose proposal has since moved",
			edit: func(s *model.State) {
				s.LossScenarios[0].Tier = &model.TierConfirmation{State: model.ConfConfirmed, ProposalAtConfirm: model.TierGameDay}
			},
			want: map[string][]string{"LS-1": {"proposal changed from gameday to simulation-only since confirmation"}},
		},
		{
			name: "confirmed tier whose proposal is unchanged",
			edit: func(s *model.State) {
				s.LossScenarios[0].Tier = &model.TierConfirmation{State: model.ConfConfirmed, ProposalAtConfirm: model.TierSimulationOnly}
			},
			want: map[string][]string{},
		},
		{
			name: "unconfirmed import ignores proposal drift",
			edit: func(s *model.State) {
				s.LossScenarios[0].Tier = &model.TierConfirmation{State: model.ConfImportedUnconfirmed, ProposalAtConfirm: model.TierGameDay}
			},
			want: map[string][]string{},
		},
		{
			name: "head params edited under an experiment result",
			edit: func(s *model.State) { s.Head().Params["socFloorPercent"] = 30 },
			want: map[string][]string{
				"EXP-1": {"design-of-record changed"},
				"LS-1":  {"linked experiment EXP-1 is stale"},
			},
		},
		{
			name: "new head version with different params",
			edit: func(s *model.State) { addHead(s, map[string]float64{"socFloorPercent": 30}) },
			want: map[string][]string{
				"EXP-1": {"design-of-record changed", "ran on v1, head is v2"},
				"LS-1":  {"linked experiment EXP-1 is stale"},
			},
		},
		{
			name: "new head version with the same params",
			edit: func(s *model.State) { addHead(s, map[string]float64{"socFloorPercent": 20}) },
			want: map[string][]string{},
		},
		{
			name: "experiment without a result",
			edit: func(s *model.State) {
				s.Experiments[0].Result = nil
				s.Head().Params["socFloorPercent"] = 30
			},
			want: map[string][]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := analysedState()
			tt.edit(s)
			if got := deriveStaleness(s, proposals); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("stale =\n  %q\nwant\n  %q", got, tt.want)
			}
		})
	}
}

func TestStaleExperimentMarksEachLinkedScenarioOnce(t *testing.T) {
	s := analysedState()
	// A second stale experiment on the same scenario, and EXP-1 listing it twice.
	s.Experiments[0].LossScenarioIDs = []string{"LS-1", "LS-1"}
	s.Experiments = append(s.Experiments, &model.Experiment{ID: "EXP-2", LossScenarioIDs: []string{"LS-1"},
		Result: &model.ExpResult{ModelVersion: 1}})
	s.Head().Params["socFloorPercent"] = 30

	got := deriveStaleness(s, nil)["LS-1"]
	want := []string{"linked experiment EXP-1 is stale", "linked experiment EXP-2 is stale"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LS-1 reasons = %q, want %q", got, want)
	}
}

func TestUCACoverage(t *testing.T) {
	confirmed := func(id string) *model.LossScenario {
		return &model.LossScenario{ID: id, UCAID: "UCA-1", Tier: &model.TierConfirmation{State: model.ConfConfirmed}}
	}
	unconfirmed := &model.LossScenario{ID: "LS-9", UCAID: "UCA-1"}
	experiment := &model.Experiment{ID: "EXP-1", UCAIDs: []string{"UCA-1"}}

	tests := []struct {
		name        string
		scenarios   []*model.LossScenario
		experiments []*model.Experiment
		want        UCAStatus
	}{
		{"no scenarios", nil, []*model.Experiment{experiment}, UCAStatus{Experiments: []string{"EXP-1"}}},
		{"confirmed but no experiment", []*model.LossScenario{confirmed("LS-1")}, nil, UCAStatus{Confirmed: true}},
		{
			"one scenario still unconfirmed",
			[]*model.LossScenario{confirmed("LS-1"), unconfirmed},
			[]*model.Experiment{experiment},
			UCAStatus{Experiments: []string{"EXP-1"}},
		},
		{
			"every scenario confirmed and an experiment linked",
			[]*model.LossScenario{confirmed("LS-1"), confirmed("LS-2")},
			[]*model.Experiment{experiment},
			UCAStatus{Confirmed: true, Experiments: []string{"EXP-1"}, Covered: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &model.State{UCAs: []*model.UCA{{ID: "UCA-1"}}, LossScenarios: tt.scenarios, Experiments: tt.experiments}
			if got := deriveUCAStatus(s)["UCA-1"]; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("status = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// ran is an experiment with a result on the given model version.
func ran(id string, version int, outcomes ...model.AssertionOutcome) *model.Experiment {
	return &model.Experiment{ID: id, Result: &model.ExpResult{ModelVersion: version, Assertions: outcomes}}
}

func passed(id string) model.AssertionOutcome {
	return model.AssertionOutcome{AssertionID: id, Pass: 10, Verdict: assert.Pass}
}

func failed(id string) model.AssertionOutcome {
	return model.AssertionOutcome{AssertionID: id, Pass: 7, Fail: 3, Verdict: assert.Fail}
}

func TestHazardStatus(t *testing.T) {
	const head = 2
	both := []string{"A-1", "A-2"}
	tests := []struct {
		name  string
		exps  []*model.Experiment
		stale map[string][]string
		want  HazardStatus
	}{
		{
			name: "never run",
			want: HazardStatus{Assertions: both, State: "untested"},
		},
		{
			name: "passes on the head",
			exps: []*model.Experiment{ran("EXP-1", head, passed("A-1"))},
			want: HazardStatus{Assertions: both, Passing: []string{"A-1"}, State: "passing"},
		},
		{
			name: "fails on the head",
			exps: []*model.Experiment{ran("EXP-1", head, failed("A-1"))},
			want: HazardStatus{Assertions: both, Failing: []string{"A-1"}, State: "failing"},
		},
		{
			name: "one passing assertion outweighs a failing one",
			exps: []*model.Experiment{ran("EXP-1", head, passed("A-1"), failed("A-2"))},
			want: HazardStatus{Assertions: both, Passing: []string{"A-1"}, Failing: []string{"A-2"}, State: "passing"},
		},
		{
			name: "same assertion passes in one experiment and fails in another",
			exps: []*model.Experiment{ran("EXP-1", head, passed("A-1")), ran("EXP-2", head, failed("A-1"))},
			want: HazardStatus{Assertions: both, Passing: []string{"A-1"}, Failing: []string{"A-1"}, State: "passing"},
		},
		{
			name: "pass on an older version is not evaluated",
			exps: []*model.Experiment{ran("EXP-1", head-1, passed("A-1"))},
			want: HazardStatus{Assertions: both, NotEvaluated: []string{"A-1"}, State: "not-evaluated"},
		},
		{
			name: "failure on an older version is not evaluated, not failing",
			exps: []*model.Experiment{ran("EXP-1", head-1, failed("A-1"))},
			want: HazardStatus{Assertions: both, NotEvaluated: []string{"A-1"}, State: "not-evaluated"},
		},
		{
			name:  "stale result on the head is not evaluated",
			exps:  []*model.Experiment{ran("EXP-1", head, passed("A-1"))},
			stale: map[string][]string{"EXP-1": {"fault F-1 changed"}},
			want:  HazardStatus{Assertions: both, NotEvaluated: []string{"A-1"}, State: "not-evaluated"},
		},
		{
			name:  "fresh failure wins over a stale pass",
			exps:  []*model.Experiment{ran("EXP-1", head, passed("A-1")), ran("EXP-2", head, failed("A-1"))},
			stale: map[string][]string{"EXP-1": {"fault F-1 changed"}},
			want:  HazardStatus{Assertions: both, Failing: []string{"A-1"}, State: "failing"},
		},
		{
			name: "pass verdict without a passing run does not count",
			exps: []*model.Experiment{ran("EXP-1", head, model.AssertionOutcome{AssertionID: "A-1", Verdict: assert.Pass})},
			want: HazardStatus{Assertions: both, State: "untested"},
		},
		{
			name: "never triggered on the head is untested",
			exps: []*model.Experiment{ran("EXP-1", head, model.AssertionOutcome{AssertionID: "A-1", NotTriggered: 10, Verdict: assert.NotTriggered})},
			want: HazardStatus{Assertions: both, State: "untested"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &model.State{
				Versions: []*model.ModelVersion{{Version: head}},
				Hazards:  []*model.Hazard{{ID: "H-1"}},
				Assertions: []*model.Assertion{
					{ID: "A-1", HazardIDs: []string{"H-1"}},
					{ID: "A-2", HazardIDs: []string{"H-1", "H-2"}},
				},
				Experiments: tt.exps,
			}
			if got := deriveHazardStatus(s, tt.stale)["H-1"]; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("status =\n  %+v\nwant\n  %+v", got, tt.want)
			}
		})
	}
}

func TestHazardStatusWithoutHeadIsNotEvaluated(t *testing.T) {
	s := &model.State{
		Hazards:     []*model.Hazard{{ID: "H-1"}, {ID: "H-2"}},
		Assertions:  []*model.Assertion{{ID: "A-1", HazardIDs: []string{"H-1"}}},
		Experiments: []*model.Experiment{ran("EXP-1", 1, passed("A-1"))},
	}
	got := deriveHazardStatus(s, nil)
	if st := got["H-1"].State; st != MetricNotEvaluated {
		t.Errorf("H-1 with no head version: state %q, want %q", st, MetricNotEvaluated)
	}
	if h2 := got["H-2"]; h2.State != "untested" || h2.Assertions != nil {
		t.Errorf("H-2 with no assertions: %+v, want untested with none listed", h2)
	}
}

// ucaFixture has total UCAs, the first covered of which are covered.
func ucaFixture(total, covered int) (*model.State, *Derived) {
	s := &model.State{}
	d := &Derived{UCAStatus: map[string]UCAStatus{}}
	for i := range total {
		id := fmt.Sprintf("UCA-%d", i+1)
		s.UCAs = append(s.UCAs, &model.UCA{ID: id})
		d.UCAStatus[id] = UCAStatus{Covered: i < covered}
	}
	return s, d
}

// hazardFixture has one hazard per state given.
func hazardFixture(states ...string) (*model.State, *Derived) {
	s := &model.State{}
	d := &Derived{HazardStatus: map[string]HazardStatus{}}
	for i, st := range states {
		id := fmt.Sprintf("H-%d", i+1)
		s.Hazards = append(s.Hazards, &model.Hazard{ID: id})
		d.HazardStatus[id] = HazardStatus{State: st}
	}
	return s, d
}

// scenarioFixture has three loss scenarios; the given notes go on LS-1,
// LS-2... and stale lists the IDs that are stale.
func scenarioFixture(stale []string, notes ...string) (*model.State, *Derived) {
	s := &model.State{}
	d := &Derived{Stale: map[string][]string{}}
	for i := range 3 {
		ls := &model.LossScenario{ID: fmt.Sprintf("LS-%d", i+1)}
		if i < len(notes) {
			ls.StaleNote = notes[i]
		}
		s.LossScenarios = append(s.LossScenarios, ls)
	}
	for _, id := range stale {
		d.Stale[id] = []string{"fault F-1 changed"}
	}
	return s, d
}

// promotedFixture has one promoted experiment per gate given ("" for none),
// plus one that was never promoted.
func promotedFixture(gates ...string) (*model.State, *Derived) {
	s := &model.State{Experiments: []*model.Experiment{{ID: "EXP-0", Stage: "ran"}}}
	for i, g := range gates {
		s.Experiments = append(s.Experiments, &model.Experiment{ID: fmt.Sprintf("EXP-%d", i+1), Stage: "promoted", PromotionGate: g})
	}
	return s, &Derived{}
}

func evidenceFixture(evidenced, total int) (*model.State, *Derived) {
	return &model.State{}, &Derived{Evidence: evidence.Coverage{Evidenced: evidenced, Total: total}}
}

func TestScorecardMetricState(t *testing.T) {
	tests := []struct {
		name      string
		metric    string
		fixture   func() (*model.State, *Derived)
		wantState string
		wantValue *float64
	}{
		{"no UCAs is no data, not 0 %", "uca-coverage",
			func() (*model.State, *Derived) { return ucaFixture(0, 0) }, MetricNoData, nil},
		{"UCA coverage exactly at target", "uca-coverage",
			func() (*model.State, *Derived) { return ucaFixture(5, 4) }, MetricMeets, new(80.0)},
		{"UCA coverage under target", "uca-coverage",
			func() (*model.State, *Derived) { return ucaFixture(5, 3) }, MetricBelow, new(60.0)},

		{"no hazards is no data", "hazard-assertions",
			func() (*model.State, *Derived) { return hazardFixture() }, MetricNoData, nil},
		{"every hazard passing", "hazard-assertions",
			func() (*model.State, *Derived) { return hazardFixture("passing", "passing") }, MetricMeets, new(100.0)},
		{"a failing hazard pulls it below", "hazard-assertions",
			func() (*model.State, *Derived) { return hazardFixture("passing", "failing") }, MetricBelow, new(50.0)},
		{"a stale-only hazard makes it not evaluated", "hazard-assertions",
			func() (*model.State, *Derived) { return hazardFixture("passing", "not-evaluated", "failing") }, MetricNotEvaluated, new(33.3)},

		{"no stale scenarios meets", "stale-scenarios",
			func() (*model.State, *Derived) { return scenarioFixture(nil) }, MetricMeets, new(0.0)},
		{"stale scenario without a note is below", "stale-scenarios",
			func() (*model.State, *Derived) { return scenarioFixture([]string{"LS-1", "LS-2"}, "waiting on vendor") }, MetricBelow, new(2.0)},
		{"every stale scenario explained meets", "stale-scenarios",
			func() (*model.State, *Derived) { return scenarioFixture([]string{"LS-1"}, "waiting on vendor") }, MetricMeets, new(1.0)},

		{"nothing promoted is no data", "gated-insights",
			func() (*model.State, *Derived) { return promotedFixture() }, MetricNoData, nil},
		{"an ungated promotion is below", "gated-insights",
			func() (*model.State, *Derived) { return promotedFixture("validated-twin", "") }, MetricBelow, new(50.0)},
		{"every promotion gated", "gated-insights",
			func() (*model.State, *Derived) { return promotedFixture("validated-twin", "trace-evidence") }, MetricMeets, new(100.0)},

		{"no requirements is no data", "evidence-completeness",
			func() (*model.State, *Derived) { return evidenceFixture(0, 0) }, MetricNoData, nil},
		{"evidence gaps are below", "evidence-completeness",
			func() (*model.State, *Derived) { return evidenceFixture(3, 4) }, MetricBelow, new(75.0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, d := tt.fixture()
			m := metric(t, deriveScorecard(s, d), tt.metric)
			if m.State != tt.wantState || !reflect.DeepEqual(m.Value, tt.wantValue) {
				t.Errorf("%s: state %q value %s, want %q %s", tt.metric, m.State, fmtPtr(m.Value), tt.wantState, fmtPtr(tt.wantValue))
			}
			if (m.State == MetricNoData || m.State == MetricNotEvaluated) && m.Meets != nil {
				t.Errorf("%s: state %q with Meets = %v, want nil", tt.metric, m.State, *m.Meets)
			}
		})
	}
}

func TestBudgetMetric(t *testing.T) {
	status := func(sloID string, remaining float64, state string) slo.Status {
		return slo.Status{SLOID: sloID, ServiceID: "SVC-1", BudgetRemainingPercent: remaining, State: state}
	}
	tests := []struct {
		name      string
		budgets   []slo.Status
		wantState string
		wantValue float64
	}{
		{"healthy", []slo.Status{status("SLO-1", 60, slo.StateOK)}, MetricMeets, 60},
		{"exactly at the at-risk threshold", []slo.Status{status("SLO-1", BudgetAtRiskPercent, slo.StateOK)}, MetricMeets, BudgetAtRiskPercent},
		{"under the threshold with no alert", []slo.Status{status("SLO-1", 24.9, slo.StateOK)}, MetricAtRisk, 24.9},
		{"plenty left but an alert firing", []slo.Status{status("SLO-1", 70, slo.StateTicket)}, MetricAtRisk, 70},
		{"exhausted", []slo.Status{status("SLO-1", 0, slo.StateExhausted)}, MetricBelow, 0},
		{"overspent", []slo.Status{status("SLO-1", -12.5, slo.StateExhausted)}, MetricBelow, -12.5},
		{"lowest SLO decides", []slo.Status{status("SLO-1", 90, slo.StateOK), status("SLO-2", 10, slo.StateOK)}, MetricAtRisk, 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &model.State{Services: []*model.Service{{ID: "SVC-1", Name: "Dispatch API", Owned: true}}}
			m := metric(t, deriveScorecard(s, &Derived{Budgets: tt.budgets}), "budget-SVC-1")
			if m.State != tt.wantState || m.Value == nil || *m.Value != tt.wantValue {
				t.Errorf("state %q value %s, want %q %g", m.State, fmtPtr(m.Value), tt.wantState, tt.wantValue)
			}
		})
	}
}

func TestBudgetMetricsOnlyForOwnedServicesWithSLOs(t *testing.T) {
	s := &model.State{Services: []*model.Service{
		{ID: "SVC-OWNED", Owned: true},
		{ID: "SVC-NO-SLO", Owned: true},
		{ID: "SVC-ADJACENT", Owned: false},
	}}
	budgets := []slo.Status{
		{SLOID: "SLO-1", ServiceID: "SVC-OWNED", BudgetRemainingPercent: 50},
		{SLOID: "SLO-2", ServiceID: "SVC-ADJACENT", BudgetRemainingPercent: 50},
	}
	var got []string
	for _, m := range budgetMetrics(s, budgets) {
		got = append(got, m.ID)
	}
	if want := []string{"budget-SVC-OWNED"}; !reflect.DeepEqual(got, want) {
		t.Errorf("budget metrics = %q, want %q", got, want)
	}
}

func TestDeriveEmptyState(t *testing.T) {
	d := Derive(&model.State{}, &specs.Specs{}, func(string) *model.Trace { return nil })

	// Empty collections must encode as {} for the UI, not null.
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"proposals", "stale", "ucaStatus", "hazardStatus", "selfTests"} {
		if string(fields[k]) != "{}" {
			t.Errorf("%s = %s, want {}", k, fields[k])
		}
	}

	var ids []string
	for _, m := range d.Scorecard {
		ids = append(ids, m.ID)
		if m.Unit == "%" && m.State != MetricNoData {
			t.Errorf("%s on an empty workspace: state %q, want %q", m.ID, m.State, MetricNoData)
		}
	}
	want := []string{"uca-coverage", "hazard-assertions", "stale-scenarios", "gated-insights", "evidence-completeness"}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("scorecard = %q, want %q", ids, want)
	}
}

// derivedFixture is a small derivation with one entry in each part that
// Changes compares.
func derivedFixture() *Derived {
	return &Derived{
		Proposals: map[string]tiers.Proposal{
			"LS-1": {ScenarioID: "LS-1", Tier: model.TierGameDay},
			"LS-2": {ScenarioID: "LS-2", Tier: model.TierSoftwareChaos},
		},
		Stale:        map[string][]string{"EXP-1": {"fault F-1 changed"}},
		UCAStatus:    map[string]UCAStatus{"UCA-1": {Confirmed: true}},
		HazardStatus: map[string]HazardStatus{"H-1": {State: "passing"}},
		Scorecard:    []Metric{{ID: "uca-coverage", Value: new(50.0), State: MetricBelow}},
		Budgets:      []slo.Status{{SLOID: "SLO-1", BudgetRemainingPercent: 80, State: slo.StateOK}},
		DeploySafety: deploysafety.Status{Conditions: []deploysafety.Condition{{ID: "dr-event"}}},
		SelfTests:    map[string][2]string{"A-1": {assert.Pass, assert.Fail}},
	}
}

func TestChanges(t *testing.T) {
	tests := []struct {
		name string
		edit func(d *Derived)
		want []string
	}{
		{"nothing changed", func(d *Derived) {}, []string{}},
		{"proposal moved", func(d *Derived) { d.Proposals["LS-1"] = tiers.Proposal{Tier: model.TierSimulationOnly} }, []string{"LS-1"}},
		{"scenario deleted", func(d *Derived) { delete(d.Proposals, "LS-2") }, []string{"LS-2"}},
		{"item became stale", func(d *Derived) { d.Stale["UCA-1"] = []string{"control-action CA-1 changed"} }, []string{"UCA-1"}},
		{"item no longer stale", func(d *Derived) { delete(d.Stale, "EXP-1") }, []string{"EXP-1"}},
		{"hazard state", func(d *Derived) { d.HazardStatus["H-1"] = HazardStatus{State: "failing"} }, []string{"H-1"}},
		{"metric value", func(d *Derived) { d.Scorecard[0].Value = new(60.0) }, []string{"metric:uca-coverage"}},
		{"budget burned", func(d *Derived) { d.Budgets[0].BudgetRemainingPercent = 40 }, []string{"SLO-1"}},
		{"deploy condition active", func(d *Derived) { d.DeploySafety.Conditions[0].Active = true }, []string{"deploy:dr-event"}},
		{"self-test verdict", func(d *Derived) { d.SelfTests["A-1"] = [2]string{"error", "bad op"} }, []string{"A-1"}},
		{
			"several, sorted",
			func(d *Derived) {
				d.Scorecard[0].State = MetricMeets
				d.UCAStatus["UCA-1"] = UCAStatus{}
				d.HazardStatus["H-1"] = HazardStatus{State: "untested"}
			},
			[]string{"H-1", "UCA-1", "metric:uca-coverage"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			after := derivedFixture()
			tt.edit(after)
			got := Changes(derivedFixture(), after)
			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("Changes = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func metric(t *testing.T, sc []Metric, id string) Metric {
	t.Helper()
	for _, m := range sc {
		if m.ID == id {
			return m
		}
	}
	t.Fatalf("no metric %q in scorecard", id)
	return Metric{}
}

func fmtPtr(v *float64) string {
	if v == nil {
		return "nil"
	}
	return fmt.Sprint(*v)
}
