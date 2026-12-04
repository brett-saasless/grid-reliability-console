package workspace_test

import (
	"context"
	"testing"

	"gridrc/internal/hardrules"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/workspace"
)

// Hard-rule status is one-way: no edit can take a seed scenario or node out
// from under a hard rule, whichever field it changes.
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
			err := c.edit(w, w.Persona(pSRE))
			if err == nil {
				t.Fatal("the edit was accepted")
			}
			wantRule(t, err, refusal.HardReadOnly)
			if _, err := w.ConfirmTier(ctx, w.Persona(pControlsEE), "LS-15", model.TierGameDay, "test rationale"); err == nil {
				t.Fatal("LS-15 confirmed as GameDay")
			}
		})
	}
}

// An import cannot clear a seed scenario's thermal-runaway flag to confirm it
// at a live tier.
func TestImportCannotPromoteThermalRunaway(t *testing.T) {
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	bun := parseBundle(t, exported(t, w))
	ls := bun.State.Scenario("LS-15")
	ls.ThermalRunaway, ls.FaultIDs = false, []string{}
	ls.Tier = &model.TierConfirmation{Tier: model.TierGameDay, State: model.ConfConfirmed, PersonaID: pControlsEE}
	_, err := w.Import(context.Background(), w.Persona(pSRE), bun)
	wantRule(t, err, refusal.HardReadOnly)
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

// A scenario that touches a plant asset needs a controls/EE confirmation, so
// unlinking it, confirming as an SRE and relinking it must be refused.
func TestPlantRelinkVoidsSREConfirmation(t *testing.T) {
	ctx := context.Background()
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	sre := w.Persona(pSRE)
	if _, err := w.Patch(ctx, sre, "loss-scenario", "LS-9", map[string]any{"ucaId": "UCA-7"}); err != nil {
		t.Fatalf("unlinking LS-9 from its plant asset: %v", err)
	}
	if _, err := w.ConfirmTier(ctx, sre, "LS-9", model.TierGameDay, "test rationale"); err != nil {
		t.Fatalf("confirming the unlinked LS-9 as an SRE: %v", err)
	}
	_, err := w.Patch(ctx, sre, "loss-scenario", "LS-9", map[string]any{"ucaId": "UCA-5"})
	wantRule(t, err, refusal.ConfirmControlsEE)
}

// A hard-rule scenario the evaluator created, with no tier, can be removed;
// one carrying a tier cannot.
func TestUserCreatedHardRuleScenarioCanBeCorrected(t *testing.T) {
	ctx := context.Background()
	w := newEnv(t, workspace.Config{Local: true}).ws(t)
	sre := w.Persona(pSRE)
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
