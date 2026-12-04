package workspace_test

import (
	"context"
	"testing"
	"time"

	"gridrc/internal/model"
	"gridrc/internal/recompute"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/internal/workspace"
)

func scorecard(t *testing.T, w *workspace.Workspace, id string) recompute.Metric {
	t.Helper()
	_, d := w.Snapshot()
	for _, m := range d.Scorecard {
		if m.ID == id {
			return m
		}
	}
	t.Fatalf("no metric %s", id)
	return recompute.Metric{}
}

// An edit that leaves results stale reads "not evaluated", never "failing":
// nothing was disproved, the change has not been re-run yet.
func TestStaleResultsReadNotEvaluated(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	if m := scorecard(t, w, "hazard-assertions"); m.State != recompute.MetricMeets {
		t.Fatalf("seed hazard metric should meet its target, got %s", m.State)
	}
	if _, err := w.SetParam(context.Background(), w.Persona(pSRE), sim.PPollIntervalMs, 2000); err != nil {
		t.Fatal(err)
	}
	m := scorecard(t, w, "hazard-assertions")
	if m.State != recompute.MetricNotEvaluated || m.Meets != nil || m.Note == "" {
		t.Fatalf("after an edit the hazard metric should be not-evaluated with a note, got %s meets=%v note=%q", m.State, m.Meets, m.Note)
	}
	_, d := w.Snapshot()
	for id, hs := range d.HazardStatus {
		if hs.State == "failing" && len(hs.Failing) == 0 {
			t.Fatalf("%s reads failing with no failing assertion", id)
		}
	}
}

// A nearly spent error budget meets "> 0 %" yet must not read as on target.
func TestNearlySpentBudgetIsAtRisk(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	m := scorecard(t, w, "budget-SVC-2")
	if m.State != recompute.MetricAtRisk || m.Note == "" {
		t.Fatalf("authn budget should be at-risk with a note, got %s %q", m.State, m.Note)
	}
}

// Re-analyse brings results up to date, so every persona may start it,
// including the read-only and controls/EE ones.
func TestEveryPersonaCanReanalyse(t *testing.T) {
	e := newEnv(t, workspace.Config{Local: true})
	w := e.ws(t)
	if _, err := w.Reanalyse(context.Background(), w.Persona(pLeadership)); err != nil {
		t.Fatalf("leadership should be able to re-analyse: %v", err)
	}
	e.q.Wait()
}

func TestConfirmationsNeedARationale(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	cee := w.Persona(pControlsEE)
	_, err := w.ConfirmTier(ctx, cee, "LS-3", model.TierGameDay, "   ")
	wantRule(t, err, refusal.ConfirmRationale)
	// The role refusal still names itself before any missing reason.
	_, err = w.ConfirmTier(ctx, w.Persona(pInfra), "LS-3", model.TierGameDay, "")
	wantRule(t, err, refusal.ConfirmControlsEE)
	if _, err := w.ConfirmTier(ctx, cee, "LS-3", model.TierGameDay, "Supervised GameDay with an observer."); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	if got := st.Scenario("LS-3").Tier.Rationale; got != "Supervised GameDay with an observer." {
		t.Fatalf("rationale not stored: %q", got)
	}
	if a := st.Audit[len(st.Audit)-1]; a.Action != "tier-confirmed" || a.Detail == "" {
		t.Fatalf("audit should carry the confirmation, got %+v", a)
	}
}

// A preview reports the impact and writes nothing.
func TestPreviewWritesNothing(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	if _, err := w.SetParam(ctx, w.Persona(pSRE), sim.PSoCFloor, 45); err != nil {
		t.Fatal(err)
	}
	before, _ := w.Snapshot()
	id := before.Pending[0].ID
	im, err := w.PreviewPending(ctx, w.Persona(pControlsEE), id)
	if err != nil {
		t.Fatal(err)
	}
	if im.NewVersion != before.Head().Version+1 || len(im.NewlyStale) == 0 {
		t.Fatalf("preview should report a new version and stale items, got %+v", im)
	}
	after, _ := w.Snapshot()
	if len(after.Pending) != 1 || len(after.Versions) != len(before.Versions) || len(after.Audit) != len(before.Audit) {
		t.Fatal("a preview must not write")
	}
	if _, err := w.PreviewTier(ctx, w.Persona(pInfra), "LS-3", model.TierGameDay); err == nil {
		t.Fatal("a preview by a role that cannot confirm should refuse")
	}
}

// With auto re-analyse on, an edit's stale results catch up on their own.
func TestAutoReanalyseAfterEdit(t *testing.T) {
	e := newEnvWithAutoReanalyse(t, workspace.Config{Local: true}, 50*time.Millisecond)
	w := e.ws(t)
	if _, err := w.SetParam(context.Background(), w.Persona(pSRE), sim.PPollIntervalMs, 2000); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		e.q.Wait()
		if m := scorecard(t, w, "hazard-assertions"); m.State != recompute.MetricNotEvaluated {
			return
		}
	}
	t.Fatal("results were still not evaluated long after the edit")
}
