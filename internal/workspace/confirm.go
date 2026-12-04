package workspace

import (
	"context"
	"fmt"
	"strings"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/tiers"
)

// MaxRationale caps a confirmation's rationale; it is a sentence, not a report.
const MaxRationale = 500

// checkRationale requires a short reason on every confirmation and returns
// it trimmed.
func checkRationale(rationale, target string) (string, error) {
	r := strings.TrimSpace(rationale)
	if r == "" {
		return "", refusal.New(refusal.ConfirmRationale, "a confirmation needs a rationale", "say in one sentence why you are confirming").With(target, "rationale")
	}
	if len(r) > MaxRationale {
		return "", refusal.Newf(refusal.ConfirmRationale, "shorten it to one or two sentences", "a rationale is at most %d characters", MaxRationale).With(target, "rationale")
	}
	return r, nil
}

// tierFn records one tier confirmation.
func tierFn(p *model.Persona, scenarioID, tier, rationale string, now int64) func(*model.State, map[string]*model.Trace) error {
	return func(s *model.State, _ map[string]*model.Trace) error {
		ls := s.Scenario(scenarioID)
		if ls == nil {
			return refusal.Newf(refusal.NotFound, "pick an existing loss scenario", "%s does not exist", scenarioID)
		}
		if err := tiers.CheckConfirm(s, ls, tier, p); err != nil {
			return err
		}
		// The role and hard rules refuse first; a missing reason is the last
		// thing a permitted confirmer is asked for.
		r, err := checkRationale(rationale, scenarioID)
		if err != nil {
			return err
		}
		rationale = r
		prop := tiers.Propose(s, ls)
		ls.Tier = &model.TierConfirmation{Tier: tier, State: model.ConfConfirmed, PersonaID: p.ID, PersonaName: p.Name, PersonaRole: p.Role,
			AtMs: now, ProposalAtConfirm: prop.Tier, UserEntered: p.UserEntered, Rationale: rationale}
		audit(s, now, p, "tier-confirmed", scenarioID, fmt.Sprintf("confirmed %s (proposed %s): %s", tier, prop.Tier, rationale))
		return nil
	}
}

// ConfirmTier records a named human's tier confirmation and the reason for it.
func (w *Workspace) ConfirmTier(ctx context.Context, p *model.Persona, scenarioID, tier, rationale string) (*Outcome, error) {
	return w.mutate(ctx, fmt.Sprintf("%s confirmed %s as %s", personaName(p), scenarioID, tier), tierFn(p, scenarioID, tier, rationale, w.deps.Clock.NowMs()))
}

// PreviewTier reports what confirming scenarioID as tier would change,
// without writing anything.
func (w *Workspace) PreviewTier(ctx context.Context, p *model.Persona, scenarioID, tier string) (*Impact, error) {
	return w.preview(tierFn(p, scenarioID, tier, "preview", w.deps.Clock.NowMs()))
}

// ClearTier removes a confirmation (same roles as confirming).
func (w *Workspace) ClearTier(ctx context.Context, p *model.Persona, scenarioID string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, fmt.Sprintf("%s cleared the tier on %s", personaName(p), scenarioID), func(s *model.State, _ map[string]*model.Trace) error {
		ls := s.Scenario(scenarioID)
		if ls == nil || ls.Tier == nil {
			return refusal.Newf(refusal.NotFound, "pick a scenario with a tier", "%s has no tier", scenarioID)
		}
		if err := tiers.CheckConfirm(s, ls, tiers.Propose(s, ls).Tier, p); err != nil {
			return err
		}
		ls.Tier = nil
		audit(s, now, p, "tier-cleared", scenarioID, "")
		return nil
	})
}

// ConfirmRecord confirms an imported evidence record or GameDay result.
// Plant-touching records need controls/EE.
func (w *Workspace) ConfirmRecord(ctx context.Context, p *model.Persona, id string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, personaName(p)+" confirmed "+id, func(s *model.State, _ map[string]*model.Trace) error {
		var conf **model.Confirmation
		roles := []string{model.RoleControlsEE}
		if e := s.EvidenceRecord(id); e != nil {
			conf = &e.Confirmation
		} else if g := s.GameDay(id); g != nil && g.Result != nil {
			conf = &g.Result.Confirmation
			plant := false
			for _, u := range g.UCAIDs {
				for _, ls := range s.ScenariosOf(u) {
					plant = plant || len(tiers.Propose(s, ls).TouchesPlant) > 0
				}
			}
			if !plant {
				roles = []string{model.RoleSRE, model.RoleInfra, model.RoleControlsEE}
			}
		} else {
			return refusal.Newf(refusal.NotFound, "pick an imported record", "%s has nothing to confirm", id)
		}
		if *conf == nil || (*conf).State != model.ConfImportedUnconfirmed {
			return refusal.Newf(refusal.ConfirmNotPending, "no action needed", "%s is not awaiting confirmation", id)
		}
		if p == nil || !model.Contains(roles, p.Role) {
			return refusal.Newf(refusal.ConfirmControlsEE, "switch to a persona with role "+fmt.Sprint(roles), "%s (%s) cannot confirm %s", personaName(p), roleOf(p), id)
		}
		*conf = &model.Confirmation{State: model.ConfConfirmed, PersonaID: p.ID, PersonaName: p.Name, PersonaRole: p.Role, AtMs: now}
		audit(s, now, p, "evidence-confirmed", id, "imported record confirmed")
		return nil
	})
}
