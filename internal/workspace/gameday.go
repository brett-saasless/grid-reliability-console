package workspace

import (
	"context"
	"fmt"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
)

// SignOff adds the persona's sign-off to a GameDay plan.
func (w *Workspace) SignOff(ctx context.Context, p *model.Persona, gdID string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, personaName(p)+" signed off "+gdID, func(s *model.State, _ map[string]*model.Trace) error {
		g := s.GameDay(gdID)
		if g == nil {
			return refusal.Newf(refusal.NotFound, "pick an existing GameDay", "%s does not exist", gdID)
		}
		if p == nil || !model.Contains(g.RequiredSignoffs, p.Role) {
			return refusal.Newf(refusal.GameDaySignoffRole, "switch to a persona whose role is in the required sign-offs", "%s's role is not a required sign-off for %s", personaName(p), gdID)
		}
		for _, so := range g.Signoffs {
			if so.Role == p.Role {
				return refusal.Newf(refusal.GameDaySignoffDone, "no action needed", "%s already has a %s sign-off from %s", gdID, so.Role, so.PersonaName)
			}
		}
		g.Signoffs = append(g.Signoffs, model.Signoff{Role: p.Role, PersonaID: p.ID, PersonaName: p.Name, AtMs: now})
		audit(s, now, p, "gameday-signoff", gdID, "signed off as "+p.Role)
		return nil
	})
}

// SetGameDayStatus moves a plan through draft → ready → running → completed/aborted.
func (w *Workspace) SetGameDayStatus(ctx context.Context, p *model.Persona, gdID, status, abortCriterion, notes string) (*Outcome, error) {
	if err := checkRight(p, model.AreaGameDay, gdID); err != nil {
		return nil, err
	}
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, fmt.Sprintf("%s → %s", gdID, status), func(s *model.State, _ map[string]*model.Trace) error {
		g := s.GameDay(gdID)
		if g == nil {
			return refusal.Newf(refusal.NotFound, "pick an existing GameDay", "%s does not exist", gdID)
		}
		allowed := map[string][]string{"draft": {"ready"}, "ready": {"running", "draft"}, "running": {"completed", "aborted"}}
		if !model.Contains(allowed[g.Status], status) {
			return refusal.Newf(refusal.GameDayTransition, "follow draft → ready → running → completed or aborted", "%s cannot move from %s to %s", gdID, g.Status, status)
		}
		if status == "ready" {
			var missing []string
			for _, r := range g.RequiredSignoffs {
				found := false
				for _, so := range g.Signoffs {
					found = found || so.Role == r
				}
				if !found {
					missing = append(missing, r)
				}
			}
			if len(missing) > 0 {
				return refusal.Newf(refusal.GameDaySignoffsMissing, fmt.Sprintf("collect sign-offs from %v", missing), "%s is missing required sign-offs: %v", gdID, missing)
			}
		}
		if status == "aborted" {
			if !model.Contains(g.AbortCriteria, abortCriterion) {
				return refusal.Newf(refusal.GameDayAbortCriterion, "name one of the plan's abort criteria", "an abort must record which criterion fired")
			}
			g.Result = &model.GameDayResult{Provenance: model.ProvHandEntered, Notes: notes, AbortedCriterion: abortCriterion}
		}
		if status == "completed" && g.Result == nil {
			g.Result = &model.GameDayResult{Provenance: model.ProvHandEntered, Notes: notes}
		}
		g.Status = status
		audit(s, now, p, "gameday-"+status, gdID, notes)
		return nil
	})
}
