package workspace

import (
	"fmt"

	"gridrc/internal/assert"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/internal/slo"
)

// kindHooks run kind-specific validation and derivation on an edited entity:
// first the bounds every kind shares, then the hook for next's kind. prev is
// the stored entity being replaced, or nil for a new one. changedNumbers
// names the fields the persona typed a new value into.
func (w *Workspace) kindHooks(s *model.State, k model.Kind, prev, next any, p *model.Persona, changedNumbers []string) error {
	// Edit-time bounds, the same as the import bounds.
	if lim := model.MaxEntities(k.Name); prev == nil && len(s.List(k)) >= lim {
		return refusal.Newf(refusal.WorkspaceFull, "delete some first", "this workspace already holds the limit of %d %s entities", lim, k.Name)
	}
	if f, n, over := model.FanOut(next); over {
		return refusal.Newf(refusal.Fanout, fmt.Sprintf("link at most %d ids from one list", model.MaxLinksPerList), "%d ids in %s", n, f).With("", f)
	}
	switch e := next.(type) {
	case *model.Site:
		w.stampSources(&e.Sources, p, changedNumbers)
	case *model.Building:
		w.stampSources(&e.Sources, p, changedNumbers)
	case *model.Service:
		w.stampSources(&e.Sources, p, changedNumbers)
	case *model.Live:
		w.stampSources(&e.Sources, p, changedNumbers)
	case *model.Fault:
		w.stampSources(&e.Sources, p, changedNumbers)
		return checkFaultPath(e)
	case *model.Rollout:
		old, _ := prev.(*model.Rollout)
		return checkRolloutEdit(e, old)
	case *model.Assertion:
		return checkSelfTest(e, s.Head().Params)
	case *model.Experiment:
		return w.checkExperiment(e)
	case *model.SLO:
		old, _ := prev.(*model.SLO)
		return w.applySLO(s, e, old, p)
	}
	return nil
}

// stampSources records the persona as the source of each changed field.
func (w *Workspace) stampSources(src *map[string]string, p *model.Persona, changed []string) {
	if len(changed) == 0 {
		return
	}
	if *src == nil {
		*src = map[string]string{}
	}
	for _, f := range changed {
		(*src)[f] = w.userSource(p)
	}
}

// checkRolloutEdit refuses an edit that moves a rollout out of "planned". A
// rollout only leaves "planned" through Start rollout, which applies the
// deploy-safety policy; a direct edit may only reset it.
func checkRolloutEdit(e, old *model.Rollout) error {
	if e.Status != "planned" && (old == nil || old.Status != e.Status) {
		return refusal.New(refusal.RolloutStatus, e.ID+" status can only be reset to planned by an edit", "use Start rollout, which applies the deploy-safety policy").With(e.ID, "status")
	}
	return nil
}

// checkFaultPath refuses a fault whose path type does not match its kind.
func checkFaultPath(e *model.Fault) error {
	if kind, ok := sim.FaultKinds[e.Kind]; ok && e.PathType != kind {
		return refusal.Newf(refusal.FaultPathType, "set pathType to "+kind, "a %s fault acts on the %s path, not %s", e.Kind, kind, e.PathType).With(e.ID, "pathType")
	}
	return nil
}

// checkSelfTest runs an assertion against its known-good and known-bad
// traces and refuses it unless it passes the first and fails the second.
func checkSelfTest(e *model.Assertion, params map[string]float64) error {
	g, b, err := assert.SelfTest(e, params)
	if err != nil {
		return refusal.Newf(refusal.AssertionSelfTest, "reference signals and parameters that exist", "%s self-test could not run: %v", e.ID, err).With(e.ID, "")
	}
	if g != assert.Pass || b != assert.Fail {
		return refusal.Newf(refusal.AssertionSelfTest, "use a trigger and response on different signals, with a satisfiable response",
			"%s self-test failed: known-good trace gave %s (want pass), known-bad gave %s (want fail)", e.ID, g, b).With(e.ID, "")
	}
	return nil
}

// checkExperiment validates an experiment's sweep, its parameter patches and
// that its horizon covers the flexibility request.
func (w *Workspace) checkExperiment(e *model.Experiment) error {
	if err := sim.ValidateSweep(e.Sweep); err != nil {
		if r, ok := refusal.As(err); ok {
			return r.With(e.ID, "sweep")
		}
		return err
	}
	for _, pt := range e.Patches {
		if err := w.deps.Specs.ValidateParam(pt.Param, pt.Value); err != nil {
			if r, ok := refusal.As(err); ok {
				return r.With(e.ID, "patches")
			}
			return err
		}
	}
	if e.Scenario.HorizonS < e.Scenario.DRStartS+e.Scenario.DRDurationS {
		return refusal.New(refusal.ExperimentHorizon, e.ID+" ends before its flexibility request does", "set horizonS to at least drStartS + drDurationS").With(e.ID, "scenario")
	}
	return nil
}

// applySLO compiles an SLO's CUE source and copies the result onto e. On an
// edit (old is non-nil) each observed window whose bad ratio changed is
// credited to the persona, and every bad ratio must lie in [0, 1].
func (w *Workspace) applySLO(s *model.State, e, old *model.SLO, p *model.Persona) error {
	spec, err := w.deps.Specs.CompileSLOUntil(e.CUE, w.cueDeadline)
	if err != nil {
		if r, ok := refusal.As(err); ok {
			return r.With(e.ID, "cue")
		}
		return err
	}
	svc := ""
	for _, x := range s.Services {
		if x.Name == spec.Service {
			svc = x.ID
		}
	}
	if svc == "" {
		return refusal.Newf(refusal.MissingRef, "add the service to the inventory first", "service %q is not in this workspace", spec.Service).With(e.ID, "cue")
	}
	slo.Apply(e, spec, svc)
	if old == nil {
		return nil
	}
	prevW := map[string]float64{}
	for _, ow := range old.Observed {
		prevW[ow.Window] = ow.BadRatio
	}
	for i := range e.Observed {
		if v, had := prevW[e.Observed[i].Window]; !had || v != e.Observed[i].BadRatio {
			e.Observed[i].Source = w.userSource(p)
		}
		if e.Observed[i].BadRatio < 0 || e.Observed[i].BadRatio > 1 {
			return refusal.Newf(refusal.SLOBadRatio, "enter a ratio between 0 and 1", "%s window %s bad ratio %g is not a ratio", e.ID, e.Observed[i].Window, e.Observed[i].BadRatio).With(e.ID, "observed")
		}
	}
	return nil
}
