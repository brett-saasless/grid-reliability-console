package workspace_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gridrc/internal/model"
	"gridrc/internal/workspace"
)

// D2: persona names are chosen by the app, never typed.
func TestPersonaNamesAreAppChosen(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona("P-1")
	st, _ := w.Snapshot()
	for _, p := range st.Personas {
		if !model.ValidPersonaName(p.Name, p.Role) {
			t.Errorf("seed persona %s is named %q, which breaks the first-letter rule for %s", p.ID, p.Name, p.Role)
		}
	}
	_, err := w.AddPersona(ctx, sre, "Real Person", model.RoleInfra)
	wantRule(t, err, "R62.name")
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

func exported(t *testing.T, w *workspace.Workspace) []byte {
	t.Helper()
	raw, err := json.Marshal(w.Export())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func importRefusedWith(t *testing.T, w *workspace.Workspace, bun *workspace.Bundle, rule string) {
	t.Helper()
	_, err := w.Import(context.Background(), w.Persona("P-1"), bun)
	ir, ok := err.(*workspace.ErrImportRefused)
	if !ok {
		t.Fatalf("want an import refusal with %s, got %v", rule, err)
	}
	for _, r := range ir.Report.Refused {
		if r.RuleID == rule {
			return
		}
	}
	t.Fatalf("import refusal lacks %s: %+v", rule, ir.Report.Refused)
}

// D2 on import, and D12's entity-count, fan-out and nesting-depth bounds.
func TestImportBoundsAndPersonaNames(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	raw := exported(t, w)

	// A typed persona name in a file is replaced, everywhere it is recorded.
	bun, _ := workspace.ParseBundle(raw)
	bun.State.Personas[0].Name = "Real Person"
	for _, g := range bun.State.GameDays {
		for i := range g.Signoffs {
			if g.Signoffs[i].PersonaID == "P-1" {
				g.Signoffs[i].PersonaName = "Real Person"
			}
		}
	}
	if _, err := w.Import(context.Background(), w.Persona("P-1"), bun); err != nil {
		t.Fatal(err)
	}
	st, _ := w.Snapshot()
	if b, _ := json.Marshal(st); strings.Contains(string(b), "Real Person") {
		t.Fatal("a typed persona name survived the import")
	}
	if p := w.Persona("P-1"); !model.ValidPersonaName(p.Name, p.Role) {
		t.Fatalf("imported persona not renamed: %+v", p)
	}

	bun, _ = workspace.ParseBundle(raw)
	for i := 0; i <= model.MaxLinksPerList; i++ {
		bun.State.UCAs[0].HazardIDs = append(bun.State.UCAs[0].HazardIDs, "H-1")
	}
	importRefusedWith(t, w, bun, "R61.import-fanout")

	bun, _ = workspace.ParseBundle(raw)
	h := *bun.State.Hazards[0]
	for len(bun.State.Hazards) <= model.MaxEntitiesPerKind {
		c := h
		bun.State.Hazards = append(bun.State.Hazards, &c)
	}
	importRefusedWith(t, w, bun, "R61.import-count")

	deep := strings.Repeat("[", model.MaxJSONDepth+1) + strings.Repeat("]", model.MaxJSONDepth+1)
	_, err := workspace.ParseBundle([]byte(deep))
	wantRule(t, err, "R61.import-depth")

	// The untouched export still imports: the bounds leave the seed room.
	bun, _ = workspace.ParseBundle(raw)
	if _, err := w.Import(context.Background(), w.Persona("P-1"), bun); err != nil {
		t.Fatalf("a clean export no longer imports: %v", err)
	}
}

// D13: a formula-looking text cell is quoted in CSV, and the CSV round-trips.
func TestCSVExportEscapesFormulas(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona("P-1")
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

// D20: reset keeps the audit trail. D19: delete removes the workspace now.
func TestResetKeepsAuditAndDeleteRemoves(t *testing.T) {
	e := newEnv(t, workspace.Config{})
	w := e.ws(t)
	ctx := context.Background()
	sre := w.Persona("P-1")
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
	err := e.mgr.Delete(w.ID, w.Persona("P-5"))
	wantRule(t, err, "R63.edit-rights")
	if err := e.mgr.Delete(w.ID, sre); err != nil {
		t.Fatal(err)
	}
	_, err = e.mgr.Get(ctx, w.ID)
	wantRule(t, err, "R53.workspace")
	if _, ok := e.mgr.Info(w.ID); ok {
		t.Fatal("deleted workspace still in the index")
	}
}

// D11: there is no advance-notice field; expiry is stated, not notified.
func TestNoAdvanceNotice(t *testing.T) {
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
// reset back into existence (review finding: reset raced delete).
func TestDeletedWorkspaceRefusesWrites(t *testing.T) {
	e := newEnv(t, workspace.Config{})
	w := e.ws(t)
	ctx := context.Background()
	sre := w.Persona("P-1")
	if err := e.mgr.Delete(w.ID, sre); err != nil {
		t.Fatal(err)
	}
	_, err := w.Reset(ctx, sre)
	wantRule(t, err, "R53.workspace")
	_, err = w.Patch(ctx, sre, "hazard", "H-1", map[string]any{"title": "ghost"})
	wantRule(t, err, "R53.workspace")
	if _, ok := e.mgr.Info(w.ID); ok {
		t.Fatal("deleted workspace came back")
	}
}

// D13: a value that already starts with a quote survives the round trip too.
func TestCSVQuoteRoundTrip(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona("P-1")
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

// C12: a reset starts a new generation; older entries keep theirs.
func TestResetStartsNewAuditGeneration(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	ctx := context.Background()
	sre := w.Persona("P-1")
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

// C7: the streamed export parses back to the same bundle.
// C2: an imported trace id that is not an #ID is refused.
func TestStreamedExportAndTraceIDs(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	var buf strings.Builder
	if err := workspace.WriteBundle(&buf, w.Export()); err != nil {
		t.Fatal(err)
	}
	got, err := workspace.ParseBundle([]byte(buf.String()))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(w.Export())
	gotJSON, _ := json.Marshal(got)
	if string(want) != string(gotJSON) {
		t.Fatal("streamed export does not round-trip")
	}
	bad := strings.Replace(buf.String(), `"traces":{"`, `"traces":{"../evil\"x":{"id":"x","tMs":[0],"channels":{},"units":{}},"`, 1)
	_, err = workspace.ParseBundle([]byte(bad))
	wantRule(t, err, "R64.trace-id")
}

// Second review: after a trace import and then a whole-workspace import, the
// export still re-imports (no orphan samples), and the import started a new
// audit generation (C12).
func TestExportAfterImportsReimports(t *testing.T) {
	e := newEnv(t, workspace.Config{Local: true})
	a, fresh := e.ws(t), e.ws(t)
	ctx := context.Background()
	sre := a.Persona("P-1")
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
	pia := w.Persona("P-7")
	if pia == nil || pia.Role != model.RoleProduct {
		t.Fatalf("seed P-7 should be the product persona: %+v", pia)
	}
	_, err := w.AddPersona(ctx, pia, "", model.RoleSRE)
	wantRule(t, err, "R63.edit-rights")
	_, err = w.SetPersonaRole(ctx, pia, "P-7", model.RoleSRE)
	wantRule(t, err, "R63.edit-rights")
	if p := w.Persona("P-7"); p.Role != model.RoleProduct {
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
	wantRule(t, err, "R62.last-manager")
	if p := w.Persona(actor.ID); !workspace.CanEdit(p.Role, model.AreaWorkspace) {
		t.Fatalf("refused demotion still applied: %+v", p)
	}
}
