package workspace

import (
	"context"

	"gridrc/internal/deploysafety"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
)

// slowedRolloutReason explains a "slowed" decision from the deploy-safety
// policy: a service with little error budget left rolls out as a small canary.
const slowedRolloutReason = "error budget below 25 %: canary at 5 % of traffic"

// StartRollout starts a rollout, applying the deploy-safety policy.
func (w *Workspace) StartRollout(ctx context.Context, p *model.Persona, id string) (*Outcome, error) {
	if err := checkRight(p, model.AreaDeploy, id); err != nil {
		return nil, err
	}
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, "rollout "+id, func(s *model.State, _ map[string]*model.Trace) error {
		var ro *model.Rollout
		for _, r := range s.Rollouts {
			if r.ID == id {
				ro = r
			}
		}
		if ro == nil {
			return refusal.Newf(refusal.NotFound, "pick an existing rollout", "%s does not exist", id)
		}
		// mutate holds w.mu, so w.derived is the state this write builds on.
		status, err := deploysafety.Decide(w.derived.DeploySafety, ro.ServiceID)
		if err != nil {
			return err
		}
		ro.Status, ro.Reason = status, ""
		if status == "slowed" {
			ro.Reason = slowedRolloutReason
		}
		audit(s, now, p, "rollout-"+status, id, ro.Reason)
		return nil
	})
}
