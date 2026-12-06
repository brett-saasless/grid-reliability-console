package workspace

import (
	"context"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
)

// Preset is a named scenario the evaluator can apply in one click.
// Presets apply through the same domain operations as manual edits, so they
// are validated, audited and recomputed the same way.
type Preset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Presets is the catalogue ApplyPreset accepts, in display order.
var Presets = []Preset{
	{"dr-during-rollout", "Flexibility request during a rollout", "Activates flexibility request EVT-1, so the deploy-safety panel holds every rollout. Try starting RO-1."},
	{"spent-budget", "authn error budget spent", "Raises authn's observed 30-day bad-event ratio past its objective, exhausting the budget and holding authn rollouts."},
	{"thin-reserve", "Raise the SoC reserve floor to 65 %", "Requests safety.socReserveFloorPercent = 65 %. It is a parametric safety rule, so it waits for a controls/EE persona to confirm it; then experiments go stale."},
	{"low-soc", "Twin SoC below the reserve floor", "Sets the twin's live SoC snapshot to 15 %, below the 20 % floor, holding rollouts."},
}

// ApplyPreset applies a preset as the given persona.
func (w *Workspace) ApplyPreset(ctx context.Context, p *model.Persona, id string) (*Outcome, error) {
	switch id {
	case "dr-during-rollout":
		return w.Patch(ctx, p, "grid-event", "EVT-1", map[string]any{"active": true})
	case "spent-budget":
		w.mu.Lock()
		var obs []model.SLOWindow
		if x := w.state.SLO("SLO-2"); x != nil {
			obs = append(obs, x.Observed...)
		}
		w.mu.Unlock()
		// authnSpentBadRatio puts authn's 30-day bad-event ratio past its
		// objective, which exhausts the error budget.
		const authnSpentBadRatio = 0.0012
		if obs == nil {
			return nil, refusal.New(refusal.SLOPreset, "SLO-2 (authn) is missing from this workspace", "reset to seed first")
		}
		var out []any
		for _, o := range obs {
			if o.Window == "30d" {
				o.BadRatio = authnSpentBadRatio
			}
			out = append(out, map[string]any{"window": o.Window, "badRatio": o.BadRatio, "source": o.Source})
		}
		return w.Patch(ctx, p, "slo", "SLO-2", map[string]any{"observed": out})
	case "thin-reserve":
		return w.SetParam(ctx, p, sim.PSoCFloor, 65)
	case "low-soc":
		return w.Patch(ctx, p, "live", "LIVE-1", map[string]any{"socPercent": 15.0})
	}
	return nil, refusal.Newf(refusal.SLOPreset, "pick a preset from the list", "%q is not a preset", id)
}
