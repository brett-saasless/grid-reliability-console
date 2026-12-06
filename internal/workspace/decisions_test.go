package workspace_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/internal/workspace"
)

// Persona names are chosen by the app, never typed, and follow the role's
// first letter, including after a role change.
func TestPersonaNamesAreAppChosen(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona(pSRE)
	st, _ := w.Snapshot()
	for _, p := range st.Personas {
		if !model.ValidPersonaName(p.Name, p.Role) {
			t.Errorf("seed persona %s is named %q, which breaks the first-letter rule for %s", p.ID, p.Name, p.Role)
		}
	}
	_, err := w.AddPersona(ctx, sre, "Real Person", model.RoleInfra)
	wantRule(t, err, refusal.PersonaName)
	out, err := w.AddPersona(ctx, sre, "", model.RoleLeadership)
	if err != nil {
		t.Fatal(err)
	}
	np := w.Persona(out.Extra.(map[string]string)["id"])
	if np == nil || !strings.HasPrefix(np.Name, "L") || !model.ValidPersonaName(np.Name, model.RoleLeadership) || np.UserEntered {
		t.Fatalf("added persona: %+v", np)
	}
	if _, err := w.SetPersonaRole(ctx, sre, np.ID, model.RoleControlsEE); err != nil {
		t.Fatal(err)
	}
	if np = w.Persona(np.ID); !strings.HasPrefix(np.Name, "C") || !model.ValidPersonaName(np.Name, model.RoleControlsEE) {
		t.Fatalf("role change kept a name for the old role: %+v", np)
	}
}

// exported returns w's bundle as JSON.
func exported(t *testing.T, w *workspace.Workspace) []byte {
	t.Helper()
	raw, err := json.Marshal(w.Export())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// importRefusedWith imports bun into w and fails unless the import is refused
// with rule among its per-row refusals.
func importRefusedWith(t *testing.T, w *workspace.Workspace, bun *workspace.Bundle, rule refusal.Code) {
	t.Helper()
	_, err := w.Import(context.Background(), w.Persona(pSRE), bun)
	var ir *workspace.ErrImportRefused
	if !errors.As(err, &ir) {
		t.Fatalf("want an import refusal with %s, got %v", rule, err)
	}
	for _, r := range ir.Report.Refused {
		if r.RuleID == rule {
			return
		}
	}
	t.Fatalf("import refusal lacks %s: %+v", rule, ir.Report.Refused)
}

// An import replaces typed persona names, and refuses files past the
// entity-count, fan-out and JSON nesting-depth bounds.
func TestImportEnforcesBoundsAndRenamesPersonas(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	raw := exported(t, w)

	// A typed persona name in a file is replaced, everywhere it is recorded.
	bun := parseBundle(t, raw)
	bun.State.Personas[0].Name = "Real Person"
	for _, g := range bun.State.GameDays {
		for i := range g.Signoffs {
			if g.Signoffs[i].PersonaID == pSRE {
				g.Signoffs[i].PersonaName = "Real Person"
			}
		}
	}
	if _, err := w.Import(context.Background(), w.Persona(pSRE), bun); err != nil {
		var ir *workspace.ErrImportRefused
		if errors.As(err, &ir) {
			for _, r := range ir.Report.Refused {
				t.Logf("refused: %s %s: %s", r.RuleID, r.Target, r.Error())
			}
		}
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	if b, _ := json.Marshal(st); strings.Contains(string(b), "Real Person") {
		t.Fatal("a typed persona name survived the import")
	}
	if p := w.Persona(pSRE); !model.ValidPersonaName(p.Name, p.Role) {
		t.Fatalf("imported persona not renamed: %+v", p)
	}

	bun = parseBundle(t, raw)
	for i := 0; i <= model.MaxLinksPerList; i++ {
		bun.State.UCAs[0].HazardIDs = append(bun.State.UCAs[0].HazardIDs, "H-1")
	}
	importRefusedWith(t, w, bun, refusal.ImportFanout)

	bun = parseBundle(t, raw)
	h := *bun.State.Hazards[0]
	for len(bun.State.Hazards) <= model.MaxEntitiesPerKind {
		c := h
		bun.State.Hazards = append(bun.State.Hazards, &c)
	}
	importRefusedWith(t, w, bun, refusal.ImportCount)

	deep := strings.Repeat("[", model.MaxJSONDepth+1) + strings.Repeat("]", model.MaxJSONDepth+1)
	_, err := workspace.ParseBundle([]byte(deep))
	wantRule(t, err, refusal.ImportDepth)

	// The untouched export still imports: the bounds leave the seed room.
	bun = parseBundle(t, raw)
	if _, err := w.Import(context.Background(), w.Persona(pSRE), bun); err != nil {
		t.Fatalf("a clean export no longer imports: %v", err)
	}
}

// A text cell a spreadsheet would run as a formula is quoted in a CSV export,
// and the CSV still round-trips to the original value.
func TestCSVExportEscapesFormulas(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona(pSRE)
	evil := `=HYPERLINK("http://example.invalid","x")`
	if _, err := w.Patch(ctx, sre, "hazard", "H-1", map[string]any{"title": evil}); err != nil {
		t.Fatal(err)
	}
	csv, err := w.ExportCSV("hazard")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(csv), ","+`"=HYPERLINK`) || !strings.Contains(string(csv), `'=HYPERLINK`) {
		t.Fatalf("formula cell not quoted:\n%s", csv)
	}
	if _, err := w.ImportCSV(ctx, sre, "hazard", csv); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	if st.Hazards[0].Title != evil {
		t.Fatalf("CSV round trip changed the title to %q", st.Hazards[0].Title)
	}
}

// Reset keeps the audit trail and logs itself; delete removes the workspace
// and its index entry at once.
func TestResetKeepsAuditAndDeleteRemoves(t *testing.T) {
	e := newEnv(t, workspace.Config{})
	w := e.ws(t)
	ctx := context.Background()
	sre := w.Persona(pSRE)
	if _, err := w.Patch(ctx, sre, "hazard", "H-1", map[string]any{"title": "before reset"}); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	before := len(st.Audit)
	if _, err := w.Reset(ctx, sre); err != nil {
		t.Fatal(err)
	}
	st, _ = w.Snapshot()
	last := st.Audit[len(st.Audit)-1]
	if len(st.Audit) != before+1 || last.Action != "reset" || last.PersonaRole != model.RoleSRE {
		t.Fatalf("reset dropped the audit trail or did not log itself: %d → %d, last %+v", before, len(st.Audit), last)
	}
	err := e.mgr.Delete(w.ID, w.Persona(pCompliance))
	wantRule(t, err, refusal.EditRights)
	if err := e.mgr.Delete(w.ID, sre); err != nil {
		t.Fatal(err)
	}
	_, err = e.mgr.Get(ctx, w.ID)
	wantRule(t, err, refusal.WorkspaceNotFound)
	if _, ok := e.mgr.Info(w.ID); ok {
		t.Fatal("deleted workspace still in the index")
	}
}

// A hosted workspace states its expiry time; there is no advance-notice
// field, because nothing could deliver one.
func TestInfoStatesExpiryWithoutNotice(t *testing.T) {
	e := newEnv(t, workspace.Config{})
	w := e.ws(t)
	in, _ := e.mgr.Info(w.ID)
	b, _ := json.Marshal(in)
	if strings.Contains(string(b), "notice") {
		t.Fatalf("Info still carries a notice field: %s", b)
	}
	if in.ExpiresAtMs == 0 {
		t.Fatal("hosted workspace has no stated expiry")
	}
}

// A workspace deleted while a handler still holds it cannot be written or
// reset back into existence.
func TestDeletedWorkspaceRefusesWrites(t *testing.T) {
	e := newEnv(t, workspace.Config{})
	w := e.ws(t)
	ctx := context.Background()
	sre := w.Persona(pSRE)
	if err := e.mgr.Delete(w.ID, sre); err != nil {
		t.Fatal(err)
	}
	_, err := w.Reset(ctx, sre)
	wantRule(t, err, refusal.WorkspaceNotFound)
	_, err = w.Patch(ctx, sre, "hazard", "H-1", map[string]any{"title": "ghost"})
	wantRule(t, err, refusal.WorkspaceNotFound)
	if _, ok := e.mgr.Info(w.ID); ok {
		t.Fatal("deleted workspace came back")
	}
}

// Values that start with a quote or a formula character survive a CSV
// export and re-import unchanged.
func TestCSVQuoteRoundTrip(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona(pSRE)
	for _, v := range []string{"'=already quoted", "'plain quote", "-not a number", "+1 555"} {
		if _, err := w.Patch(ctx, sre, "hazard", "H-1", map[string]any{"title": v}); err != nil {
			t.Fatal(err)
		}
		csv, err := w.ExportCSV("hazard")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.ImportCSV(ctx, sre, "hazard", csv); err != nil {
			t.Fatal(err)
		}
		st, _ := w.Snapshot()
		if st.Hazards[0].Title != v {
			t.Fatalf("round trip of %q gave %q", v, st.Hazards[0].Title)
		}
	}
}

// A reset starts a new audit generation; older entries keep theirs.
func TestResetStartsNewAuditGeneration(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona(pSRE)
	if _, err := w.Patch(ctx, sre, "hazard", "H-1", map[string]any{"title": "gen 0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Reset(ctx, sre); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	if st.Meta.Generation != 1 {
		t.Fatalf("generation after reset: %d", st.Meta.Generation)
	}
	last := st.Audit[len(st.Audit)-1]
	if last.Action != "reset" || last.Generation != 1 || st.Audit[len(st.Audit)-2].Generation != 0 {
		t.Fatalf("generations not stamped: %+v / %+v", st.Audit[len(st.Audit)-2], last)
	}
}

// The streamed export parses back to the same bundle, and an imported trace
// id that could escape a filename is refused.
func TestStreamedExportRoundTripsAndRefusesBadTraceIDs(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	var buf strings.Builder
	if err := workspace.WriteBundle(&buf, w.Export()); err != nil {
		t.Fatal(err)
	}
	got, err := workspace.ParseBundle([]byte(buf.String()))
	if err != nil {
		t.Fatal(err)
	}
	want := exported(t, w)
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(gotJSON) {
		t.Fatal("streamed export does not round-trip")
	}
	bad := strings.Replace(buf.String(), `"traces":{"`, `"traces":{"../evil\"x":{"id":"x","tMs":[0],"channels":{},"units":{}},"`, 1)
	_, err = workspace.ParseBundle([]byte(bad))
	wantRule(t, err, refusal.TraceID)
}

// After a trace import and then a whole-workspace import, the export still
// re-imports (it carries no orphan trace samples), and the import started a
// new audit generation.
func TestExportAfterImportsStillReimports(t *testing.T) {
	e := newEnv(t, workspace.Config{Local: true})
	a, fresh := e.ws(t), e.ws(t)
	ctx := context.Background()
	sre := a.Persona(pSRE)
	if _, err := a.ImportTrace(ctx, sre, workspace.TraceImport{Title: "probe", Format: "csv", Data: "t_ms,voltage_pu [pu]\n0,1\n1000,0.98\n",
		Category: "commissioning", EvidenceType: "voltage-step-minus10", BuildingID: "B-2", UCAIDs: []string{}, AssertionIDs: []string{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Import(ctx, sre, fresh.Export()); err != nil {
		t.Fatal(err)
	}
	st, _ := a.Snapshot()
	if st.Meta.Generation != 1 {
		t.Fatalf("import did not start a new generation: %d", st.Meta.Generation)
	}
	var buf strings.Builder
	if err := workspace.WriteBundle(&buf, a.Export()); err != nil {
		t.Fatal(err)
	}
	bun, err := workspace.ParseBundle([]byte(buf.String()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Import(ctx, sre, bun); err != nil {
		t.Fatalf("an export no longer re-imports: %v", err)
	}
}

// Only roles that may change the workspace add personas or change their
// roles; a read-only persona (product, compliance, leadership) is refused.
func TestReadOnlyPersonaCannotManagePersonas(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	pia := w.Persona(pProduct)
	if pia == nil || pia.Role != model.RoleProduct {
		t.Fatalf("seed P-7 should be the product persona: %+v", pia)
	}
	_, err := w.AddPersona(ctx, pia, "", model.RoleSRE)
	wantRule(t, err, refusal.EditRights)
	_, err = w.SetPersonaRole(ctx, pia, pProduct, model.RoleSRE)
	wantRule(t, err, refusal.EditRights)
	if p := w.Persona(pProduct); p.Role != model.RoleProduct {
		t.Fatalf("refused role change still applied: %+v", p)
	}
}

// The seed's plan has its own date, and a tenant's AI/ML or mixed load adds
// a BESS load-step test to its building's checklist.
func TestPlanDateAndWorkloadDrivenTests(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	st, _ := w.Snapshot()
	if st.Meta.PlanAsOfMs == 0 {
		t.Fatal("seed has no plan date, so plan views would use the browser clock")
	}
	step := map[string]bool{}
	for _, r := range st.Requirements {
		if r.EvidenceType == "bess-load-step" {
			step[r.BuildingID] = true
		}
	}
	for _, b := range st.Buildings {
		want := b.WorkloadProfile == "ai-variable" || b.WorkloadProfile == "mixed"
		if step[b.ID] != want {
			t.Errorf("%s (%s): BESS load-step test present=%v, want %v", b.ID, b.WorkloadProfile, step[b.ID], want)
		}
	}
}

// A role change that would leave no persona able to manage personas, reset
// or delete is refused, so the workspace can never be locked for good.
func TestLastManagerCannotBeDemoted(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	st, _ := w.Snapshot()
	var managers []string
	for _, p := range st.Personas {
		if workspace.CanEdit(p.Role, model.AreaWorkspace) {
			managers = append(managers, p.ID)
		}
	}
	if len(managers) < 2 {
		t.Fatalf("seed should have at least two managing personas, has %v", managers)
	}
	actor := w.Persona(managers[len(managers)-1])
	for _, id := range managers[:len(managers)-1] {
		if _, err := w.SetPersonaRole(ctx, actor, id, model.RoleProduct); err != nil {
			t.Fatalf("demoting %s while another manager remains: %v", id, err)
		}
	}
	_, err := w.SetPersonaRole(ctx, actor, actor.ID, model.RoleProduct)
	wantRule(t, err, refusal.LastManager)
	if p := w.Persona(actor.ID); !workspace.CanEdit(p.Role, model.AreaWorkspace) {
		t.Fatalf("refused demotion still applied: %+v", p)
	}
}

// An export from before a parameter existed still imports and runs: the
// missing parameter takes its spec default instead of breaking every run.
func TestOldExportGetsNewParamDefaults(t *testing.T) {
	e := newEnv(t, workspace.Config{Local: true})
	w := e.ws(t)
	ctx := context.Background()
	sre := w.Persona(pSRE)
	bun := w.Export()
	for _, v := range bun.State.Versions {
		delete(v.Params, sim.PLadderEnabled)
		delete(v.Params, sim.PFlexLoadPercent)
	}
	if _, err := w.Import(ctx, sre, bun); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	head := st.Versions[len(st.Versions)-1]
	if v, ok := head.Params[sim.PFlexLoadPercent]; !ok || v != 60 {
		t.Fatalf("flexible share after import: %v %v, want the default 60", v, ok)
	}
	if _, err := w.RunExperiment(ctx, sre, "EXP-11", false); err != nil {
		t.Fatalf("run after importing an old export: %v", err)
	}
}

// The curtailment ladder is already on by default, so there is nothing to
// promote: EXP-10's design change switches it off, its design run fails every
// run of the sweep, and promotion is refused with the ladder left on.
func TestSeededLadderOffIsNotPromotable(t *testing.T) {
	e := newEnv(t, workspace.Config{Local: true})
	w := e.ws(t)
	_, err := w.Promote(context.Background(), w.Persona(pSRE), "EXP-10")
	wantRule(t, err, refusal.PromoteDesignFails)
	st, _ := w.Snapshot()
	if v := st.Versions[len(st.Versions)-1].Params[sim.PLadderEnabled]; v != 1 {
		t.Fatalf("head ladder switch after the refused promotion: %v, want 1", v)
	}
}
