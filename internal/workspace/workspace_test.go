package workspace_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gridrc/fixtures"
	"gridrc/internal/bus"
	"gridrc/internal/clock"
	"gridrc/internal/jobs"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/internal/workspace"
	"gridrc/specs"
)

var (
	testBus   *bus.Bus
	testSpecs *specs.Specs
)

func TestMain(m *testing.M) {
	var err error
	if testBus, err = bus.Start(); err != nil {
		panic(err)
	}
	if testSpecs, err = specs.Load(); err != nil {
		panic(err)
	}
	m.Run()
	testBus.Shutdown()
}

// Seed persona ids and their roles.
const (
	pSRE         = "P-1"
	pInfra       = "P-2"
	pControlsEE  = "P-3"
	pServiceTeam = "P-4"
	pCompliance  = "P-5"
	pLeadership  = "P-6"
	pProduct     = "P-7"
)

const dayMs = 86_400_000

type env struct {
	mgr *workspace.Manager
	q   *jobs.Queue
	clk *clock.Fixed
}

// newEnv builds a manager with auto re-analyse off. Zero fields of cfg get
// test defaults.
func newEnv(t *testing.T, cfg workspace.Config) *env {
	t.Helper()
	return newEnvWithAutoReanalyse(t, cfg, 0)
}

// newEnvWithAutoReanalyse is newEnv with automatic re-analyse after the given
// delay; 0 turns it off.
func newEnvWithAutoReanalyse(t *testing.T, cfg workspace.Config, autoReanalyse time.Duration) *env {
	t.Helper()
	if cfg.Dir == "" {
		cfg.Dir = t.TempDir()
	}
	if cfg.MaxStored == 0 {
		cfg.MaxStored = 50
	}
	if cfg.IdleDays == 0 {
		cfg.IdleDays = 30
	}
	if cfg.MaxLoaded == 0 {
		cfg.MaxLoaded = 8
	}
	clk := clock.NewFixed(1_793_000_000_000)
	q := jobs.New(context.Background(), 2)
	deps := &workspace.Deps{Specs: testSpecs, Bus: testBus, Clock: clk, Jobs: q, SweepTimeout: 2 * time.Minute, AutoReanalyse: autoReanalyse,
		Seed: func() (*model.State, map[string]*model.Trace, error) {
			b, err := workspace.ParseBundle(fixtures.SeedV1)
			if err != nil {
				return nil, nil, err
			}
			return b.State, b.Traces, nil
		}}
	m, err := workspace.NewManager(cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	return &env{mgr: m, q: q, clk: clk}
}

// ws creates a fresh workspace from the seed.
func (e *env) ws(t *testing.T) *workspace.Workspace {
	t.Helper()
	w, err := e.mgr.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// wantRule fails unless err is a refusal naming rule, with a message and a fix.
func wantRule(t *testing.T, err error, rule refusal.Code) {
	t.Helper()
	r, ok := refusal.As(err)
	if !ok {
		t.Fatalf("want refusal %s, got %v", rule, err)
	}
	if r.RuleID != rule {
		t.Fatalf("want refusal %s, got %s: %s", rule, r.RuleID, r.Message)
	}
	if r.Fix == "" || r.Message == "" {
		t.Fatalf("refusal %s lacks a message or fix", rule)
	}
}

// metric returns a scorecard metric's value and whether it meets its target;
// a metric with no value returns -1, false.
func metric(t *testing.T, w *workspace.Workspace, id string) (float64, bool) {
	t.Helper()
	_, d := w.Snapshot()
	for _, m := range d.Scorecard {
		if m.ID == id {
			if m.Value == nil {
				return -1, false
			}
			return *m.Value, *m.Meets
		}
	}
	t.Fatalf("no metric %s", id)
	return 0, false
}

// The seed is built to show a mix of met and missed scorecard targets.
func TestSeedScorecardHasIntendedGaps(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	if v, ok := metric(t, w, "uca-coverage"); ok || v >= 80 {
		t.Fatalf("seed UCA coverage should land below 80 %%, got %v", v)
	}
	if v, ok := metric(t, w, "evidence-completeness"); ok || v >= 100 {
		t.Fatalf("seed evidence completeness should be below target, got %v", v)
	}
	for _, id := range []string{"hazard-assertions", "stale-scenarios", "gated-insights", "budget-SVC-1", "budget-SVC-2", "budget-SVC-3"} {
		if _, ok := metric(t, w, id); !ok {
			t.Fatalf("seed metric %s should meet its target", id)
		}
	}
	if v, _ := metric(t, w, "budget-SVC-2"); v > 15 {
		t.Fatalf("authn budget should be nearly spent, got %v", v)
	}
	st, _ := w.Snapshot()
	// The seed model reproduces its commissioning recordings, so simulation
	// insights promote on the twin alone (EXP-10's ladder among them).
	if st.Head().ValidationStatus == model.ValUnvalidated || len(st.Versions) != 2 {
		t.Fatalf("seed head should be v2 and validated, got v%d %s", st.Head().Version, st.Head().ValidationStatus)
	}
}

func TestEditThenRecomputeThenReanalyse(t *testing.T) {
	e := newEnv(t, workspace.Config{Local: true})
	w := e.ws(t)
	sre := w.Persona(pSRE)
	start := time.Now()
	out, err := w.SetParam(context.Background(), sre, sim.PPollIntervalMs, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if el, budget := time.Since(start), budgetScale*2*time.Second; el > budget {
		t.Fatalf("edit + recompute took %v, budget is %v", el, budget)
	}
	if out.Version != 3 || len(out.Changes) == 0 {
		t.Fatalf("expected v3 (the seed head is v2) with changes, got %+v", out)
	}
	st, d := w.Snapshot()
	if st.Head().TwinValidated {
		t.Fatal("a direct edit must be labelled not twin-validated")
	}
	if len(d.Stale) == 0 || d.Stale["EXP-3"] == nil {
		t.Fatalf("experiments should be stale after a parameter edit: %v", d.Stale)
	}
	if _, ok := metric(t, w, "stale-scenarios"); ok {
		t.Fatal("stale-scenario metric should miss its target before re-analyse")
	}
	start = time.Now()
	if _, err := w.Reanalyse(context.Background(), sre); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Reanalyse(context.Background(), sre); err == nil {
		t.Fatal("a second job on the same workspace should be refused")
	} else {
		wantRule(t, err, refusal.JobBusy)
	}
	e.q.Wait()
	el, budget := time.Since(start), budgetScale*60*time.Second
	t.Logf("full re-analyse took %v (budget %v)", el, budget)
	if el > budget {
		t.Fatalf("full re-analyse took %v, budget is %v", el, budget)
	}
	_, d = w.Snapshot()
	if len(d.Stale) != 0 {
		t.Fatalf("stale after re-analyse: %v", d.Stale)
	}
	if v, ok := metric(t, w, "hazard-assertions"); !ok {
		t.Fatalf("hazard assertions after re-analyse: %v", v)
	}
}

func TestSafetyRuleNeedsControlsEE(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre, infra, cee := w.Persona(pSRE), w.Persona(pInfra), w.Persona(pControlsEE)
	if _, err := w.SetParam(ctx, sre, sim.PSoCFloor, 95); err == nil {
		t.Fatal("out-of-range value must be refused, never clamped")
	} else {
		wantRule(t, err, refusal.ParamRange)
	}
	if _, err := w.SetParam(ctx, sre, sim.PSoCFloor, 60); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	if st.Param(sim.PSoCFloor) != 20 || len(st.Pending) != 1 {
		t.Fatal("a safety-rule edit must wait for controls/EE")
	}
	_, err := w.ConfirmPending(ctx, infra, st.Pending[0].ID, true, "test rationale")
	wantRule(t, err, refusal.ConfirmSafetyRule)
	if _, err := w.ConfirmPending(ctx, cee, st.Pending[0].ID, true, "test rationale"); err != nil {
		t.Fatal(err)
	}
	st, _ = w.Snapshot()
	if st.Param(sim.PSoCFloor) != 60 || st.Head().CauseKind != "safety-rule" || st.Head().ActorRole != model.RoleControlsEE {
		t.Fatalf("expected confirmed safety rule version, got %+v", st.Head())
	}
}

func TestHardRulesAndTierRoles(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	infra, cee, sre := w.Persona(pInfra), w.Persona(pControlsEE), w.Persona(pSRE)
	_, err := w.ConfirmTier(ctx, infra, "LS-3", model.TierGameDay, "test rationale")
	wantRule(t, err, refusal.ConfirmControlsEE)
	_, err = w.ConfirmTier(ctx, cee, "LS-13", model.TierGameDay, "test rationale")
	wantRule(t, err, refusal.HardThermalRunaway)
	_, err = w.ConfirmTier(ctx, cee, "LS-3", model.TierSoftwareChaos, "test rationale")
	wantRule(t, err, refusal.HardOTZone)
	// Clearing the flags cannot move a scenario with fire-defeating faults out of simulation-only.
	if _, err := w.Patch(ctx, sre, "loss-scenario", "LS-13", map[string]any{"thermalRunaway": false, "fireProtectionDefeat": false}); err != nil {
		t.Fatal(err)
	}
	_, err = w.ConfirmTier(ctx, cee, "LS-13", model.TierGameDay, "test rationale")
	wantRule(t, err, refusal.HardThermalRunaway)
	_, err = w.Patch(ctx, sre, "fault", "F-6", map[string]any{"injector": "software-chaos"})
	wantRule(t, err, refusal.HardOTZone)
	_, err = w.Patch(ctx, sre, "loss-scenario", "LS-13", map[string]any{"tier": map[string]any{"tier": "gameday"}})
	wantRule(t, err, refusal.SystemField)
	if _, err := w.ConfirmTier(ctx, cee, "LS-3", model.TierGameDay, "test rationale"); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	tc := st.Scenario("LS-3").Tier
	if tc.PersonaName != "Cleo" || tc.PersonaRole != model.RoleControlsEE || tc.AtMs == 0 {
		t.Fatalf("confirmation must record name, role and time: %+v", tc)
	}
	last := st.Audit[len(st.Audit)-1]
	if last.Action != "tier-confirmed" || last.PersonaRole != model.RoleControlsEE {
		t.Fatalf("audit entry missing: %+v", last)
	}
}

func TestPromotionGate(t *testing.T) {
	env := newEnv(t, workspace.Config{Local: true})
	w := env.ws(t)
	ctx := context.Background()
	sre, cee, infra := w.Persona(pSRE), w.Persona(pControlsEE), w.Persona("P-2")
	// A direct edit leaves the twin unvalidated (it no longer reproduces the
	// full-load recording), so a simulation insight now needs trace evidence.
	if _, err := w.SetParam(ctx, infra, sim.PRampMWPerS, 12); err != nil {
		t.Fatal(err)
	}
	if st, _ := w.Snapshot(); st.Head().ValidationStatus != model.ValUnvalidated {
		t.Fatalf("a direct ramp edit should leave the head unvalidated, got %s", st.Head().ValidationStatus)
	}
	for _, patched := range []bool{false, true} {
		if _, err := w.RunExperiment(ctx, sre, "EXP-2", patched); err != nil {
			t.Fatal(err)
		}
		env.q.Wait()
	}
	_, err := w.Promote(ctx, sre, "EXP-2")
	wantRule(t, err, refusal.PromoteFidelityGate)
	if _, err := w.Patch(ctx, sre, "experiment", "EXP-2", map[string]any{"confirmingRecordId": "GD-1"}); err != nil {
		t.Fatal(err)
	}
	_, err = w.Promote(ctx, sre, "EXP-2")
	wantRule(t, err, refusal.EvidenceTraceOnly)
	if _, err := w.Patch(ctx, sre, "experiment", "EXP-2", map[string]any{"confirmingRecordId": "GD-2"}); err != nil {
		t.Fatal(err)
	}
	_, err = w.Promote(ctx, sre, "EXP-2")
	wantRule(t, err, refusal.EvidenceTraceOnly)
	_, err = w.ConfirmRecord(ctx, sre, "GD-2")
	wantRule(t, err, refusal.ConfirmControlsEE)
	if _, err := w.ConfirmRecord(ctx, cee, "GD-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Promote(ctx, sre, "EXP-2"); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	e := st.Experiment("EXP-2")
	if e.Stage != "promoted" || e.PromotionGate != "trace-evidence" || st.Head().Version != 4 || st.Param(sim.PRejectExpired) != 1 {
		t.Fatalf("promotion did not apply: %+v head v%d", e, st.Head().Version)
	}
	_, err = w.Promote(ctx, sre, "EXP-7")
	wantRule(t, err, refusal.PromoteHeadMoved)
}

func TestRightsSLOAndSelfTest(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	comp, svc := w.Persona(pCompliance), w.Persona(pServiceTeam)
	_, err := w.Patch(ctx, comp, "hazard", "H-1", map[string]any{"title": "x"})
	wantRule(t, err, refusal.EditRights)
	_, err = w.Patch(ctx, svc, "hazard", "H-1", map[string]any{"title": "x"})
	wantRule(t, err, refusal.EditRights)
	st, _ := w.Snapshot()
	bad := st.SLO("SLO-1").CUE + "objectivePercent: 120\n"
	_, err = w.Patch(ctx, svc, "slo", "SLO-1", map[string]any{"cue": bad})
	r, ok := refusal.As(err)
	if !ok || r.RuleID != refusal.SpecInvalidCUE {
		t.Fatalf("want CUE refusal, got %v", err)
	}
	good := `service: "api-gateway"
name: "gateway-availability"
description: "Public API gateway non-5xx responses"
objectivePercent: 99.5
windowDays: 30
indicator: {good: "a[{{.window}}]", total: "b[{{.window}}]"}
`
	if _, err := w.Patch(ctx, svc, "slo", "SLO-1", map[string]any{"cue": good}); err != nil {
		t.Fatal(err)
	}
	st, _ = w.Snapshot()
	if st.SLO("SLO-1").ObjectivePercent != 99.5 {
		t.Fatal("SLO fields must derive from CUE")
	}
	_, err = w.Patch(ctx, svc, "assertion", "AS-1", map[string]any{"response": map[string]any{"signal": "dr_active", "op": "<=", "value": 0}})
	wantRule(t, err, refusal.AssertionSelfTest)
	_, err = w.Patch(ctx, w.Persona(pSRE), "fault", "F-11", map[string]any{"params": map[string]any{"atS": 120, "durationMs": 150, "depthPU": 1.5}})
	wantRule(t, err, refusal.EntitySchema)
}

func TestDeploySafetyHolds(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona(pSRE)
	out, err := w.StartRollout(ctx, sre, "RO-2")
	if err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	if st.Rollouts[1].Status != "slowed" {
		t.Fatalf("authn rollout should be slowed by its low budget, got %s (%v)", st.Rollouts[1].Status, out)
	}
	if _, err := w.ApplyPreset(ctx, sre, "dr-during-rollout"); err != nil {
		t.Fatal(err)
	}
	_, err = w.StartRollout(ctx, sre, "RO-1")
	wantRule(t, err, refusal.DeployDREvent)
}

func TestIsolationPersistenceResetAndImport(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, workspace.Config{Dir: dir, Local: true})
	a, b := e.ws(t), e.ws(t)
	ctx := context.Background()
	sre := a.Persona(pSRE)
	if _, err := a.Patch(ctx, sre, "hazard", "H-1", map[string]any{"title": "Edited in A"}); err != nil {
		t.Fatal(err)
	}
	sb, _ := b.Snapshot()
	if sb.Hazards[0].Title == "Edited in A" {
		t.Fatal("an edit in workspace A reached workspace B")
	}
	// Persistence: a fresh manager on the same directory sees the edit.
	e2 := newEnv(t, workspace.Config{Dir: dir, Local: true})
	a2, err := e2.mgr.Get(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	sa, _ := a2.Snapshot()
	if sa.Hazards[0].Title != "Edited in A" {
		t.Fatal("edit not persisted to SQLite")
	}
	// Export, then import into B: confirmations arrive imported-unconfirmed.
	raw := exported(t, a2)
	parsed := parseBundle(t, raw)
	if _, err := b.Import(ctx, b.Persona(pSRE), parsed); err != nil {
		t.Fatal(err)
	}
	sb, _ = b.Snapshot()
	if sb.Hazards[0].Title != "Edited in A" || sb.Scenario("LS-1").Tier.State != model.ConfImportedUnconfirmed {
		t.Fatal("import did not apply, or kept confirmations confirmed")
	}
	// A malicious import is refused row by row, and nothing is applied.
	parsed2 := parseBundle(t, raw)
	parsed2.State.Scenario("LS-13").Tier = &model.TierConfirmation{Tier: model.TierGameDay, State: model.ConfConfirmed}
	parsed2.State.Fault("F-6").Injector = "software-chaos"
	parsed2.State.Hazards[1].Title = "Should not land"
	_, err = b.Import(ctx, b.Persona(pSRE), parsed2)
	var ir *workspace.ErrImportRefused
	if !errors.As(err, &ir) || len(ir.Report.Refused) < 2 {
		t.Fatalf("want a multi-row import refusal, got %v", err)
	}
	sb, _ = b.Snapshot()
	if sb.Hazards[1].Title == "Should not land" {
		t.Fatal("a refused import applied rows")
	}
	_, err = b.Import(ctx, b.Persona(pCompliance), parsed)
	wantRule(t, err, refusal.EditRights)
	// Reset restores the seed.
	if _, err := a2.Reset(ctx, a2.Persona(pSRE)); err != nil {
		t.Fatal(err)
	}
	sa, _ = a2.Snapshot()
	if sa.Hazards[0].Title == "Edited in A" || len(sa.Versions) != 2 {
		t.Fatal("reset did not restore the seed")
	}
}

func TestCapacityAndEviction(t *testing.T) {
	e := newEnv(t, workspace.Config{Dir: t.TempDir(), MaxStored: 2, IdleDays: 30, MaxLoaded: 2})
	a, b := e.ws(t), e.ws(t)
	if err := e.mgr.SetPinned(a.ID, true); err != nil {
		t.Fatal(err)
	}
	c := e.ws(t) // evicts b, the only unpinned workspace
	if _, err := e.mgr.Get(context.Background(), b.ID); err == nil {
		t.Fatal("b should have been evicted")
	}
	if err := e.mgr.SetPinned(c.ID, true); err != nil {
		t.Fatal(err)
	}
	_, err := e.mgr.Create(context.Background())
	wantRule(t, err, refusal.WorkspaceCapacity)
	e.clk.Advance(31 * dayMs)
	if err := e.mgr.SetPinned(c.ID, false); err != nil {
		t.Fatal(err)
	}
	removed, err := e.mgr.Cleanup()
	if err != nil || len(removed) != 1 || removed[0] != c.ID {
		t.Fatalf("cleanup should expire the idle unpinned workspace: %v %v", removed, err)
	}
	_, err = e.mgr.Get(context.Background(), "not-a-valid-id")
	wantRule(t, err, refusal.WorkspaceNotFound)
}

func TestTraceImportCOMTRADE(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	cfg := "Lab,TRX,2013\r\n2,2A,0D\r\n1,voltage_pu,,,pu,0.0001,0.5,0,-99999,99999,1,1,P\r\n2,grid_import_mw,,,MW,0.01,0,0,-99999,99999,1,1,P\r\n60\r\n0\r\n0,3\r\n01/01/2026,00:00:00.000000\r\n01/01/2026,00:00:00.000000\r\nASCII\r\n1\r\n"
	dat := "1,0,5000,7000\r\n2,1000000,5000,7000\r\n3,2000000,-1000,6990\r\n"
	out, err := w.ImportTrace(ctx, w.Persona(pSRE), workspace.TraceImport{Title: "Lab COMTRADE", Format: "comtrade", Cfg: cfg, Dat: dat,
		Category: "commissioning", EvidenceType: "voltage-step-minus10", BuildingID: "B-2", UCAIDs: []string{}, AssertionIDs: []string{"AS-7"}})
	if err != nil {
		t.Fatal(err)
	}
	id := out.Extra.(map[string]string)["id"]
	st, d := w.Snapshot()
	ev := st.EvidenceRecord(id)
	if ev.Confirmation.State != model.ConfImportedUnconfirmed {
		t.Fatal("imported evidence must arrive unconfirmed")
	}
	for _, rq := range d.Evidence.Requirements {
		if rq.RequirementID == "RQ-10" && rq.State != "awaiting-confirmation" {
			t.Fatalf("B-2 −10 %% step should await confirmation, got %s", rq.State)
		}
	}
	_, err = w.ImportTrace(ctx, w.Persona(pSRE), workspace.TraceImport{Format: "csv", Data: "t_ms,voltage_pu\n0,1\n"})
	wantRule(t, err, refusal.TraceInvalid)
}

// Create, Patch and a CSV row share one write path, so a value the schema
// refuses is refused the same way by each, targeted at the entity.
func TestGenericWritesTargetSchemaRefusals(t *testing.T) {
	ctx := context.Background()
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	sre := w.Persona(pSRE)
	st, _ := w.Snapshot()
	hazard, _ := model.KindByName("hazard")
	newID := st.NextID(hazard)

	wantTarget := func(err error, rule refusal.Code, target string) {
		t.Helper()
		wantRule(t, err, rule)
		if r, _ := refusal.As(err); r.Target != target {
			t.Fatalf("%s: target %q, want %q", rule, r.Target, target)
		}
	}
	_, err := w.Create(ctx, sre, "hazard", map[string]any{"severity": "minor"})
	wantTarget(err, refusal.EntitySchema, newID)
	_, err = w.Create(ctx, sre, "hazard", map[string]any{"title": 7.0})
	wantTarget(err, refusal.EntityShape, newID)
	_, err = w.Patch(ctx, sre, "hazard", "H-1", map[string]any{"severity": "minor"})
	wantTarget(err, refusal.EntitySchema, "H-1")

	_, err = w.ImportCSV(ctx, sre, "hazard", []byte("id,severity\nH-1,minor\n"))
	var ir *workspace.ErrImportRefused
	if !errors.As(err, &ir) || len(ir.Report.Refused) != 1 {
		t.Fatalf("want one refused row, got %v", err)
	}
	if r := ir.Report.Refused[0]; r.RuleID != refusal.EntitySchema || r.Target != "H-1" || r.Field != "severity" {
		t.Fatalf("CSV row refusal: %s targeted at %q", r.RuleID, r.Target)
	}
}

// parseBundle parses raw as a bundle, failing the test on error.
func parseBundle(t *testing.T, raw []byte) *workspace.Bundle {
	t.Helper()
	bun, err := workspace.ParseBundle(raw)
	if err != nil {
		t.Fatal(err)
	}
	return bun
}
