package workspace

import (
	"context"
	"fmt"

	"gridrc/internal/designofrecord"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
)

// SetParam edits a design-of-record parameter. Plant and design
// parameters create a new version at once, labelled "not twin-validated".
// A parametric safety rule is held pending controls/EE confirmation.
func (w *Workspace) SetParam(ctx context.Context, p *model.Persona, key string, value float64) (*Outcome, error) {
	def, ok := w.deps.Specs.Params[key]
	if !ok {
		return nil, w.deps.Specs.ValidateParam(key, value)
	}
	area := model.AreaPlant
	if def.Kind == "safety-rule" {
		area = model.AreaSafetyRule
	}
	if err := checkRight(p, area, key); err != nil {
		return nil, err
	}
	if err := w.deps.Specs.ValidateParam(key, value); err != nil {
		return nil, err
	}
	now := w.deps.Clock.NowMs()
	if def.Kind == "safety-rule" {
		return w.mutate(ctx, fmt.Sprintf("%s requested %s = %g %s (pending controls/EE)", p.Name, key, value, def.Unit), func(s *model.State, _ map[string]*model.Trace) error {
			cur := s.Param(key)
			if cur == value {
				return refusal.Newf(refusal.ChangeUnchanged, "enter a different value", "%s is already %g %s", key, value, def.Unit)
			}
			pc := &model.PendingChange{ID: pendingID(s), Param: key, From: cur, To: value,
				RequestedByID: p.ID, RequestedBy: p.Name, RequestedRole: p.Role, AtMs: now}
			s.Pending = append(s.Pending, pc)
			audit(s, now, p, "safety-rule-requested", key, fmt.Sprintf("%g → %g %s, pending controls/EE confirmation", cur, value, def.Unit))
			return nil
		})
	}
	return w.newVersion(ctx, p, map[string]float64{key: value}, "edit", key,
		fmt.Sprintf("Direct edit: %s = %g %s (not twin-validated)", key, value, def.Unit))
}

// pendingID names a new pending change. Each confirmed change becomes a
// version and leaves Pending, so the version count is folded in to keep a
// later request from reusing a consumed id.
func pendingID(s *model.State) string {
	return fmt.Sprintf("PEND-%d", len(s.Pending)+1+len(s.Versions)*100)
}

// newVersion writes changes as a new design-of-record version, refusing a
// single-parameter edit that would not change anything.
func (w *Workspace) newVersion(ctx context.Context, p *model.Persona, changes map[string]float64, cause, ref, summary string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, summary, func(s *model.State, _ map[string]*model.Trace) error {
		for k, v := range changes {
			if s.Param(k) == v && len(changes) == 1 {
				return refusal.Newf(refusal.ChangeUnchanged, "enter a different value", "%s is already %g", k, v)
			}
		}
		v, err := designofrecord.NewVersion(ctx, w.deps.Bus, w.ID, s, now, changes, cause, ref, summary,
			designofrecord.Actor{Name: p.Name, Role: p.Role}, false, nil, w.traceSource())
		if err != nil {
			return err
		}
		audit(s, now, p, "design-of-record-"+cause, fmt.Sprintf("v%d", v.Version), summary)
		return nil
	})
}

// checkPendingRole refuses anyone but controls/EE a pending safety-rule change.
func checkPendingRole(p *model.Persona, id string) error {
	if p != nil && p.Role == model.RoleControlsEE {
		return nil
	}
	who := "no persona"
	if p != nil {
		who = p.Name + " (" + p.Role + ")"
	}
	return refusal.Newf(refusal.ConfirmSafetyRule, "switch to a controls/EE persona", "%s cannot confirm a parametric safety-rule change; only controls/EE can", who).With(id, "")
}

// pendingFn applies or rejects one pending safety-rule change.
func (w *Workspace) pendingFn(ctx context.Context, p *model.Persona, id string, accept bool, rationale string, now int64) func(*model.State, map[string]*model.Trace) error {
	return func(s *model.State, _ map[string]*model.Trace) error {
		idx := -1
		for i, pc := range s.Pending {
			if pc.ID == id {
				idx = i
			}
		}
		if idx < 0 {
			return refusal.Newf(refusal.NotFound, "pick a pending change", "%s is not pending", id)
		}
		pc := s.Pending[idx]
		s.Pending = append(s.Pending[:idx], s.Pending[idx+1:]...)
		if !accept {
			audit(s, now, p, "safety-rule-rejected", pc.Param, fmt.Sprintf("%g → %g rejected: %s", pc.From, pc.To, rationale))
			return nil
		}
		summary := fmt.Sprintf("Safety rule %s %g → %g, requested by %s (%s), confirmed by %s (controls/EE); not twin-validated",
			pc.Param, pc.From, pc.To, pc.RequestedBy, pc.RequestedRole, p.Name)
		v, err := designofrecord.NewVersion(ctx, w.deps.Bus, w.ID, s, now, map[string]float64{pc.Param: pc.To}, "safety-rule", pc.ID, summary,
			designofrecord.Actor{Name: p.Name, Role: p.Role}, false, nil, w.traceSource())
		if err != nil {
			return err
		}
		audit(s, now, p, "safety-rule-confirmed", pc.Param, fmt.Sprintf("%g → %g as v%d: %s", pc.From, pc.To, v.Version, rationale))
		return nil
	}
}

// ConfirmPending applies a pending safety-rule change; controls/EE only.
func (w *Workspace) ConfirmPending(ctx context.Context, p *model.Persona, id string, accept bool, rationale string) (*Outcome, error) {
	if err := checkPendingRole(p, id); err != nil {
		return nil, err
	}
	r, err := checkRationale(rationale, id)
	if err != nil {
		return nil, err
	}
	return w.mutate(ctx, "safety-rule change "+id, w.pendingFn(ctx, p, id, accept, r, w.deps.Clock.NowMs()))
}

// PreviewPending reports what accepting a pending safety-rule change would
// change, without writing anything.
func (w *Workspace) PreviewPending(ctx context.Context, p *model.Persona, id string) (*Impact, error) {
	return w.preview(w.pendingFn(ctx, p, id, true, "preview", w.deps.Clock.NowMs()))
}
