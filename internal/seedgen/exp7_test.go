package seedgen

import (
	"testing"

	"gridrc/fixtures"
	"gridrc/internal/model"
	"gridrc/internal/workspace"
)

func outcome(t *testing.T, r *model.ExpResult, id string) model.AssertionOutcome {
	t.Helper()
	if r == nil {
		t.Fatal("no result")
	}
	for _, o := range r.Assertions {
		if o.AssertionID == id {
			return o
		}
	}
	t.Fatalf("no %s outcome", id)
	return model.AssertionOutcome{}
}

// EXP-7 is the run Sasha's guided path shows off: "read the hypothesis, then
// the result". The result has to bear the hypothesis out. The fault run
// breaches the reserve floor in some of the swept requests, and the design
// change holds the floor in every one.
func TestExp7ResultBearsOutItsHypothesis(t *testing.T) {
	bun, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		t.Fatal(err)
	}
	var e *model.Experiment
	for _, x := range bun.State.Experiments {
		if x.ID == "EXP-7" {
			e = x
		}
	}
	if e == nil {
		t.Fatal("no EXP-7 in the seed")
	}
	floor := 20.0
	fault, design := outcome(t, e.Result, "AS-2"), outcome(t, e.DesignResult, "AS-2")
	if fault.Fail == 0 || fault.Verdict != "fail" {
		t.Errorf("fault run AS-2 %+v, want failures", fault)
	}
	if design.Fail != 0 || design.Inconclusive != 0 || design.Verdict != "pass" {
		t.Errorf("design run AS-2 %+v, want every run to pass", design)
	}
	if m := e.Result.Metrics.MinSoCPercent; m >= floor {
		t.Errorf("fault run lowest SoC %g %%, want below the %g %% floor", m, floor)
	}
	if m := e.DesignResult.Metrics.MinSoCPercent; m < floor-0.1 {
		t.Errorf("design run lowest SoC %g %%, want the %g %% floor held", m, floor)
	}
}

// AS-2 holds for the whole request, up to 4 h, so every run that checks it
// must last long enough to answer it: none may come out inconclusive.
func TestAS2NeverInconclusive(t *testing.T) {
	bun, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range bun.State.Experiments {
		for _, r := range []*model.ExpResult{x.Result, x.DesignResult} {
			if r == nil {
				continue
			}
			for _, o := range r.Assertions {
				if o.AssertionID == "AS-2" && o.Inconclusive != 0 {
					t.Errorf("%s AS-2 %+v: inconclusive runs", x.ID, o)
				}
			}
		}
	}
}
