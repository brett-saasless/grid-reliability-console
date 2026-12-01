package workspace_test

import (
	"context"
	"encoding/json"
	"testing"

	"gridrc/internal/hardrules"
	"gridrc/internal/model"
	"gridrc/internal/workspace"
)

// C1: no edit can take a scenario or node out from under a hard rule. Each
// case is a route the audit found, or a neighbour of one.
func TestHardRuleStatusIsOneWay(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		edit func(w *workspace.Workspace, sre *model.Persona) error
	}{
		{"clear LS-15 flag and unlink its faults", func(w *workspace.Workspace, sre *model.Persona) error {
			_, err := w.Patch(ctx, sre, "loss-scenario", "LS-15", map[string]any{"thermalRunaway": false, "faultIds": []any{}})
			return err
		}},
		{"clear LS-13 flags", func(w *workspace.Workspace, sre *model.Persona) error {
			_, err := w.Patch(ctx, sre, "loss-scenario", "LS-13", map[string]any{"thermalRunaway": false, "fireProtectionDefeat": false, "faultIds": []any{}})
			return err
		}},
		{"relabel an OT node as IT", func(w *workspace.Workspace, sre *model.Persona) error {
			_, err := w.Patch(ctx, sre, "node", "N-PCS", map[string]any{"zone": "IT"})
			return err
		}},
		{"remove a plant asset", func(w *workspace.Workspace, sre *model.Persona) error {
			_, err := w.Patch(ctx, sre, "node", "N-BESS", map[string]any{"plantAsset": "none"})
			return err
		}},
		{"delete a hard-rule scenario", func(w *workspace.Workspace, sre *model.Persona) error {
			_, err := w.Delete(ctx, sre, "loss-scenario", "LS-15")
			return err
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newEnv(t, workspace.Config{Local: true}).ws(t)
			err := c.edit(w, w.Persona("P-1"))
			if err == nil {
				t.Fatal("the edit was accepted")
			}
			wantRule(t, err, "R10.read-only")
			if _, err := w.ConfirmTier(ctx, w.Persona("P-3"), "LS-15", model.TierGameDay, "test rationale"); err == nil {
				t.Fatal("LS-15 confirmed as GameDay")
			}
		})
	}
}

// R21: an arbitrary import cannot promote a thermal-runaway scenario.
func TestImportCannotPromoteThermalRunaway(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	raw, _ := json.Marshal(w.Export())
	bun, _ := workspace.ParseBundle(raw)
	ls := bun.State.Scenario("LS-15")
	ls.ThermalRunaway, ls.FaultIDs = false, []string{}
	ls.Tier = &model.TierConfirmation{Tier: model.TierGameDay, State: model.ConfConfirmed, PersonaID: "P-3"}
	_, err := w.Import(context.Background(), w.Persona("P-1"), bun)
	wantRule(t, err, "R10.read-only")
	st, _ := w.Snapshot()
	if !st.Scenario("LS-15").ThermalRunaway {
		t.Fatal("the refused import changed LS-15")
	}
}

func TestHardRuleSelfTestPassesOnSeed(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	st, _ := w.Snapshot()
	if err := hardrules.SelfTest(st); err != nil {
		t.Fatal(err)
	}
}

// R62 (second review): unlinking a scenario from its plant asset, confirming
// as an SRE, then relinking must not leave an SRE confirmation on it.
func TestPlantRelinkVoidsSREConfirmation(t *testing.T) {
	ctx := context.Background()
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	sre := w.Persona("P-1")
	if _, err := w.Patch(ctx, sre, "loss-scenario", "LS-9", map[string]any{"ucaId": "UCA-7"}); err != nil {
		t.Skipf("unlink refused outright, which also closes the route: %v", err)
	}
	if _, err := w.ConfirmTier(ctx, sre, "LS-9", model.TierGameDay, "test rationale"); err != nil {
		t.Skipf("confirm refused outright: %v", err)
	}
	_, err := w.Patch(ctx, sre, "loss-scenario", "LS-9", map[string]any{"ucaId": "UCA-5"})
	wantRule(t, err, "R62.controls-ee")
}

// A hard-rule scenario the evaluator created, with no tier, can be removed;
// one carrying a tier cannot.
func TestUserCreatedHardRuleScenarioCanBeCorrected(t *testing.T) {
	ctx := context.Background()
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	sre := w.Persona("P-1")
	out, err := w.Create(ctx, sre, "loss-scenario", map[string]any{"ucaId": "UCA-9", "thermalRunaway": true})
	if err != nil {
		t.Fatal(err)
	}
	id := out.Extra.(map[string]string)["id"]
	if _, err := w.Patch(ctx, sre, "loss-scenario", id, map[string]any{"thermalRunaway": false}); err != nil {
		t.Fatalf("unflagging a mistaken, untiered scenario was refused: %v", err)
	}
	if _, err := w.Delete(ctx, sre, "loss-scenario", id); err != nil {
		t.Fatalf("deleting it was refused: %v", err)
	}
}
