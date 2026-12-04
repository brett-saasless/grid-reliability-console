package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gridrc/internal/assert"
	"gridrc/internal/designofrecord"
	"gridrc/internal/jobs"
	"gridrc/internal/model"
	"gridrc/internal/recompute"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/internal/tiers"
)

// experimentInput resolves everything a run needs from a state snapshot.
func experimentInput(wsID string, s *model.State, e *model.Experiment, patched bool) (sim.ExperimentInput, map[string]string, error) {
	in := sim.ExperimentInput{WorkspaceID: wsID, RunKey: e.ID, Params: recompute.EffectiveParams(s, e, patched), Scenario: e.Scenario, Sweep: e.Sweep}
	if patched {
		in.RunKey += "-design"
	}
	var faults []*model.Fault
	for _, id := range e.FaultIDs {
		f := s.Fault(id)
		if f == nil {
			return in, nil, refusal.Newf(refusal.MissingRef, "fix the experiment's fault list", "%s references missing fault %s", e.ID, id).With(e.ID, "faultIds")
		}
		faults = append(faults, f)
	}
	in.Faults = sim.ResolveFaults(faults)
	for _, id := range e.AssertionIDs {
		a := s.Assertion(id)
		if a == nil {
			return in, nil, refusal.Newf(refusal.MissingRef, "fix the experiment's assertion list", "%s references missing assertion %s", e.ID, id).With(e.ID, "assertionIds")
		}
		in.Assertions = append(in.Assertions, a)
	}
	if len(in.Assertions) == 0 {
		return in, nil, refusal.New(refusal.ExperimentNoAssertions, e.ID+" has no linked assertions to evaluate", "link at least one temporal assertion")
	}
	if patched && len(e.Patches) == 0 {
		return in, nil, refusal.New(refusal.ExperimentNoPatches, e.ID+" has no design change to run", "add a patch first")
	}
	return in, recompute.ExperimentBasis(s, e, patched), nil
}

// runOne executes an experiment run synchronously (no locks held).
func runOne(ctx context.Context, w *Workspace, in sim.ExperimentInput, progress sim.Progress) (*model.ExpResult, error) {
	res, err := sim.RunExperiment(ctx, w.deps.Bus, in, progress)
	if err != nil {
		if errors.Is(err, sim.ErrIncomplete) {
			return nil, fmt.Errorf("%w: %v", jobs.ErrIncomplete, err)
		}
		return nil, err
	}
	return res, nil
}

// applyResult stores a finished run on e and advances its stage: a design
// run moves it to blast-radius review, a first fault run moves it to "ran".
func applyResult(s *model.State, e *model.Experiment, res *model.ExpResult, patched bool) {
	if patched {
		e.DesignResult = res
		if e.Stage != "promoted" {
			e.Stage = "blast-radius"
		}
		return
	}
	e.Result = res
	if e.Stage == "hypothesis" {
		e.Stage = "ran"
	}
	if e.Stage != "promoted" {
		e.StartedOnVersion = res.ModelVersion
	}
}

// RunExperiment queues a twin run (patched runs the design change).
func (w *Workspace) RunExperiment(ctx context.Context, p *model.Persona, id string, patched bool) (jobs.Job, error) {
	if err := checkRight(p, model.AreaExperiment, id); err != nil {
		return jobs.Job{}, err
	}
	w.mu.Lock()
	s := w.state.Clone()
	w.mu.Unlock()
	e := s.Experiment(id)
	if e == nil {
		return jobs.Job{}, refusal.Newf(refusal.NotFound, "pick an existing experiment", "%s does not exist", id)
	}
	in, basis, err := experimentInput(w.ID, s, e, patched)
	if err != nil {
		return jobs.Job{}, err
	}
	if err := sim.ValidateSweep(e.Sweep); err != nil {
		return jobs.Job{}, err
	}
	head := s.Head()
	kind := "run"
	if patched {
		kind = "design run"
	}
	label := fmt.Sprintf("%s %s on v%d", id, kind, head.Version)
	actor := *p
	return w.deps.Jobs.Submit(w.ID, "experiment", label, w.deps.SweepTimeout, func(jctx context.Context, progress func(int, int)) error {
		res, err := runOne(jctx, w, in, progress)
		if err != nil {
			return err
		}
		res.RanAtMs, res.ModelVersion, res.ValidationStatus, res.Patched, res.Basis = w.deps.Clock.NowMs(), head.Version, head.ValidationStatus, patched, basis
		_, err = w.mutate(jobWrite(context.Background()), label+" finished", func(s *model.State, _ map[string]*model.Trace) error {
			cur := s.Experiment(id)
			if cur == nil {
				return fmt.Errorf("%s was deleted while running", id)
			}
			applyResult(s, cur, res, patched)
			audit(s, res.RanAtMs, &actor, "experiment-run", id, label)
			return nil
		})
		return err
	}, w.jobNotify)
}

// jobNotify publishes a job's status change to the workspace's subscribers.
func (w *Workspace) jobNotify(j jobs.Job) {
	jj := j
	w.publish(Event{Type: "job", Job: &jj})
}

// Promote applies an experiment's patches as a new design-of-record version.
// It must first pass the fidelity gate: twin-only insights need real trace
// evidence, and a confirming record must not fail its linked assertions.
func (w *Workspace) Promote(ctx context.Context, p *model.Persona, id string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, personaName(p)+" promoted "+id, func(s *model.State, _ map[string]*model.Trace) error {
		e := s.Experiment(id)
		if e == nil {
			return refusal.Newf(refusal.NotFound, "pick an existing experiment", "%s does not exist", id)
		}
		gate, err := designofrecord.CheckPromotion(s, e, p)
		if err != nil {
			return err
		}
		if gate.Gate == "trace-evidence" {
			// mutate holds w.mu, so w.derived is the state this write builds on.
			for _, rr := range w.derived.RecordResults {
				if rr.RecordID == e.ConfirmingRecordID && rr.Verdict == assert.Fail {
					return refusal.Newf(refusal.EvidenceFails, "use a record whose linked assertions pass",
						"confirming record %s fails %s, so it does not confirm the insight", rr.RecordID, rr.AssertionID).With(id, "confirmingRecordId")
				}
			}
		}
		changes := map[string]float64{}
		var parts []string
		for _, pt := range e.Patches {
			changes[pt.Param] = pt.Value
			parts = append(parts, fmt.Sprintf("%s = %g", pt.Param, pt.Value))
		}
		summary := fmt.Sprintf("Promoted insight from %s: %s (gate: %s)", id, strings.Join(parts, ", "), gate.Gate)
		v, err := designofrecord.NewVersion(ctx, w.deps.Bus, w.ID, s, now, changes, "promotion", id, summary,
			designofrecord.Actor{Name: p.Name, Role: p.Role}, true, gate.ExtraTraceIDs, w.traceSource())
		if err != nil {
			return err
		}
		e.Stage, e.PromotedVersion, e.PromotionGate = "promoted", v.Version, gate.Gate
		audit(s, now, p, "insight-promoted", id, fmt.Sprintf("v%d: %s", v.Version, summary))
		return nil
	})
}

// Reanalyse re-runs every linked simulation experiment on the current head
// and re-baselines UCAs and loss scenarios. Items that stay
// stale (a tier proposal that changed since confirmation) get an explanation.
// Every persona may start one: it changes no input, only brings results up to
// date, so a read-only or controls/EE persona is never left looking at stale
// results it cannot refresh.
func (w *Workspace) Reanalyse(ctx context.Context, p *model.Persona) (jobs.Job, error) {
	w.mu.Lock()
	s := w.state.Clone()
	w.mu.Unlock()
	type task struct {
		id      string
		patched bool
		in      sim.ExperimentInput
		basis   map[string]string
	}
	var tasks []task
	for _, e := range s.Experiments {
		if e.Result == nil && e.Stage == "hypothesis" {
			continue
		}
		in, basis, err := experimentInput(w.ID, s, e, false)
		if err != nil {
			return jobs.Job{}, err
		}
		tasks = append(tasks, task{e.ID, false, in, basis})
		if e.DesignResult != nil && e.Stage != "promoted" && len(e.Patches) > 0 {
			in2, b2, err := experimentInput(w.ID, s, e, true)
			if err != nil {
				return jobs.Job{}, err
			}
			tasks = append(tasks, task{e.ID, true, in2, b2})
		}
	}
	head := s.Head()
	actor := *p
	total := 0
	for _, t := range tasks {
		if t.in.Sweep != nil {
			total += t.in.Sweep.Runs
		} else {
			total++
		}
	}
	return w.deps.Jobs.Submit(w.ID, "re-analyse", fmt.Sprintf("re-analyse %d experiment runs on v%d", len(tasks), head.Version), 2*w.deps.SweepTimeout+time.Minute,
		func(jctx context.Context, progress func(int, int)) error {
			results := make([]*model.ExpResult, len(tasks))
			var mu sync.Mutex
			done := 0
			for i, t := range tasks {
				res, err := runOne(jctx, w, t.in, func(int, int) {
					mu.Lock()
					done++
					progress(done, total)
					mu.Unlock()
				})
				if err != nil {
					return err
				}
				res.RanAtMs, res.ModelVersion, res.ValidationStatus, res.Patched, res.Basis = w.deps.Clock.NowMs(), head.Version, head.ValidationStatus, t.patched, t.basis
				results[i] = res
			}
			now := w.deps.Clock.NowMs()
			_, err := w.mutate(jobWrite(context.Background()), "re-analyse finished", func(s *model.State, _ map[string]*model.Trace) error {
				for i, t := range tasks {
					if e := s.Experiment(t.id); e != nil {
						applyResult(s, e, results[i], t.patched)
					}
				}
				Rebaseline(s)
				audit(s, now, &actor, "re-analyse", fmt.Sprintf("v%d", head.Version), fmt.Sprintf("%d experiment runs", len(tasks)))
				return nil
			})
			return err
		}, w.jobNotify)
}

// Rebaseline marks every UCA and loss scenario analysed against the current
// state, and explains anything that must stay stale.
func Rebaseline(s *model.State) {
	for _, u := range s.UCAs {
		u.AnalyzedBasis = recompute.UCABasis(s, u)
		u.StaleNote = ""
	}
	for _, ls := range s.LossScenarios {
		ls.AnalyzedBasis = recompute.ScenarioBasis(s, ls)
		prop := tiers.Propose(s, ls)
		if ls.Tier != nil && ls.Tier.State == model.ConfConfirmed && ls.Tier.ProposalAtConfirm != "" && ls.Tier.ProposalAtConfirm != prop.Tier {
			ls.StaleNote = fmt.Sprintf("Tier proposal moved from %s to %s after confirmation; needs re-confirmation by %s", ls.Tier.ProposalAtConfirm, prop.Tier, strings.Join(prop.ConfirmRoles, " or "))
		} else {
			ls.StaleNote = ""
		}
	}
}

// maxRepresentativeTraces bounds how many regenerated traces one workspace
// keeps in memory.
const maxRepresentativeTraces = 6

// repCache holds regenerated representative traces, evicting the oldest
// first. Traces are a pure function of their inputs, so they are a cache,
// never a source of truth.
type repCache struct {
	mu    sync.Mutex
	order []string
	m     map[string]*model.Trace
}

func (c *repCache) get(k string) *model.Trace {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[k]
}

func (c *repCache) put(k string, t *model.Trace) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[k]; !ok {
		c.order = append(c.order, k)
	}
	c.m[k] = t
	for len(c.order) > maxRepresentativeTraces {
		delete(c.m, c.order[0])
		c.order = c.order[1:]
	}
}

// ExperimentTrace regenerates a representative trace: "result" is the worst
// run of the fault run, "design" the worst design run, "baseline" the same
// scenario with no faults.
func (w *Workspace) ExperimentTrace(ctx context.Context, id, which string) (*model.Trace, error) {
	w.mu.Lock()
	s := w.state.Clone()
	w.mu.Unlock()
	e := s.Experiment(id)
	if e == nil {
		return nil, refusal.Newf(refusal.NotFound, "pick an existing experiment", "%s does not exist", id)
	}
	patched := which == "design"
	in, basis, err := experimentInput(w.ID, s, e, patched)
	if err != nil {
		return nil, err
	}
	run := 0
	switch which {
	case "baseline":
		in.Faults, in.Sweep = nil, nil
	case "design":
		if e.DesignResult != nil {
			run = e.DesignResult.WorstRun
		}
	default:
		if e.Result != nil {
			run = e.Result.WorstRun
		}
	}
	key := recompute.Hash([]any{id, which, basis, run, in.Faults == nil})
	if t := w.rep.get(key); t != nil {
		return t, nil
	}
	t, err := sim.Representative(ctx, w.deps.Bus, in, run)
	if err != nil {
		return nil, err
	}
	w.rep.put(key, t)
	return t, nil
}

// Decimate reduces a trace for charting, keeping each bucket's first, min and
// max samples so millisecond events (a 150 ms dip) stay visible.
func Decimate(t *model.Trace, maxPoints int) *model.Trace {
	n := t.Len()
	if n <= maxPoints {
		return t
	}
	buckets := maxPoints / 3
	keep := map[int]bool{0: true, n - 1: true}
	per := float64(n) / float64(buckets)
	for b := range buckets {
		lo, hi := int(float64(b)*per), min(n, int(float64(b+1)*per))
		if lo >= hi {
			continue
		}
		keep[lo] = true
		for _, ch := range t.Channels {
			mi, ma := lo, lo
			for i := lo; i < hi; i++ {
				if ch[i] < ch[mi] {
					mi = i
				}
				if ch[i] > ch[ma] {
					ma = i
				}
			}
			keep[mi], keep[ma] = true, true
		}
	}
	out := model.NewTrace(t.ID, t.Units)
	for i := range n {
		if !keep[i] {
			continue
		}
		vals := map[string]float64{}
		for k, ch := range t.Channels {
			vals[k] = ch[i]
		}
		out.Append(t.T[i], vals)
	}
	return out
}
