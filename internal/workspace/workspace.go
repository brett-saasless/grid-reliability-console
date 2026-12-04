// Package workspace is the domain layer every write goes through, whether it
// comes from the UI, the API or an import. It checks edit rights, validates
// against the CUE specs and the safety hard rules, writes the workspace's
// SQLite file, recomputes derived state and publishes what changed.
//
// Workspaces are fully isolated from each other: each has its own database
// file, and they share no mutable state.
package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"gridrc/internal/bus"
	"gridrc/internal/clock"
	"gridrc/internal/hardrules"
	"gridrc/internal/jobs"
	"gridrc/internal/model"
	"gridrc/internal/recompute"
	"gridrc/internal/refusal"
	"gridrc/internal/tiers"
	"gridrc/specs"
)

// Deps are the process-wide services a workspace uses.
type Deps struct {
	// Specs holds the compiled CUE schemas and parameter definitions.
	Specs *specs.Specs
	// Bus is the embedded NATS bus the simulator and design-of-record use.
	Bus *bus.Bus
	// Clock supplies the time stamped on audit entries, results and events.
	Clock clock.Clock
	// Jobs runs simulation jobs, at most one per workspace.
	Jobs *jobs.Queue
	// Seed returns a fresh copy of the seed state and its traces.
	Seed func() (*model.State, map[string]*model.Trace, error)
	// SweepTimeout bounds one experiment run, including its sweep.
	SweepTimeout time.Duration
	// Publish, if set, delivers each Event to the workspace's subscribers.
	Publish func(wsID string, ev Event)
	// AutoReanalyse is how long after an edit that leaves experiments stale
	// the app re-analyses on its own; 0 turns it off (tests, the seed).
	AutoReanalyse time.Duration

	seedOnce sync.Once
	seedIDs  map[string]bool
}

// fromSeed reports whether a loss scenario or node id is one the seed
// defines. Seed items carry the hard rules that no edit may weaken. The seed
// is read once; if it cannot be read, the set stays empty and every id is
// treated as a seed id, so the check fails closed.
func (d *Deps) fromSeed(id string) bool {
	d.seedOnce.Do(func() {
		d.seedIDs = map[string]bool{}
		s, _, err := d.Seed()
		if err != nil {
			slog.Error("workspace: cannot read seed; treating every id as seed", "err", err)
			return
		}
		for _, ls := range s.LossScenarios {
			d.seedIDs[ls.ID] = true
		}
		for _, n := range s.Nodes {
			d.seedIDs[n.ID] = true
		}
	})
	if len(d.seedIDs) == 0 {
		return true
	}
	return d.seedIDs[id]
}

// Event is pushed to the browser over SSE, via the workspace's NATS subject.
// Type is "changed" after a write, "job" when a job's status moves, and
// "reset" after the workspace is reset to the seed.
type Event struct {
	Type    string    `json:"type"`
	IDs     []string  `json:"ids,omitempty"`
	Version int       `json:"version,omitempty"`
	Summary string    `json:"summary,omitempty"`
	Job     *jobs.Job `json:"job,omitempty"`
	AtMs    int64     `json:"atMs"`
}

// Outcome is returned by every successful write.
type Outcome struct {
	// Changes lists the ids whose derived state changed.
	Changes []string `json:"changes"`
	// Version is the design-of-record head version after the write.
	Version int `json:"version"`
	// Summary is the one-line description published with the change.
	Summary string `json:"summary"`
	// Extra carries operation-specific data. Writes that create an entity
	// set it to map[string]string{"id": newID}.
	Extra any `json:"extra,omitempty"`
}

// Workspace is one loaded workspace.
type Workspace struct {
	ID   string
	deps *Deps
	path string

	mu      sync.Mutex
	st      *store
	state   *model.State
	traces  map[string]*model.Trace
	derived *recompute.Derived
	rep     *repCache
	// deleted is set under mu when the manager removes the workspace, so a
	// handler still holding it cannot write or reset the file back.
	deleted bool
	// cueDeadline, set under mu for the length of one import, makes every SLO
	// compile in that import share specs.ImportCUEBudget.
	cueDeadline time.Time
	// autoTimer is the pending automatic re-analyse, under mu.
	autoTimer *time.Timer
}

func (w *Workspace) traceSource() func(string) *model.Trace {
	return func(id string) *model.Trace { return w.traces[id] }
}

// Snapshot returns a deep copy of the state and the current derived view.
func (w *Workspace) Snapshot() (*model.State, *recompute.Derived) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state.Clone(), w.derived
}

// TraceData returns stored samples for a trace-bearing record.
func (w *Workspace) TraceData(id string) *model.Trace {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.traces[id]
}

func (w *Workspace) publish(ev Event) {
	if w.deps.Publish != nil {
		ev.AtMs = w.deps.Clock.NowMs()
		w.deps.Publish(w.ID, ev)
	}
}

// mutate runs fn on a clone of the state. If fn and the invariants pass, the
// clone is written to SQLite, becomes current, and derived state is
// recomputed. A refused edit never reaches the write step.
//
// The recompute slot is taken before w.mu, so waiting for one never stalls
// this workspace's readers, and every path takes slot then lock in that order.
func (w *Workspace) mutate(ctx context.Context, summary string, fn func(s *model.State, nt map[string]*model.Trace) error) (*Outcome, error) {
	release, err := acquireRecompute(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.deleted {
		return nil, refusal.New(refusal.WorkspaceNotFound, "this workspace was deleted", "start a new workspace")
	}
	return w.mutateLocked(ctx, summary, fn)
}

// maxConcurrentRecomputes caps recomputes running at once across every
// workspace on the machine, so one busy tenant cannot starve the others of CPU.
const maxConcurrentRecomputes = 4

// recomputeSlots is the semaphore behind maxConcurrentRecomputes. An edit
// that cannot get a slot within recomputeWait is refused with "retry" before
// anything is written, never queued unboundedly. A finished job's write waits
// for a slot instead (see jobWrite): its result was already paid for, and a
// refusal would throw it away with nothing to retry.
var recomputeSlots = make(chan struct{}, maxConcurrentRecomputes)

// recomputeWait is how long an interactive edit waits for a recompute slot.
const recomputeWait = 250 * time.Millisecond

type jobWriteKey struct{}

// jobWrite marks ctx as a finished job's result write.
func jobWrite(ctx context.Context) context.Context {
	return context.WithValue(ctx, jobWriteKey{}, true)
}

func acquireRecompute(ctx context.Context) (func(), error) {
	if ctx.Value(jobWriteKey{}) != nil {
		select {
		case recomputeSlots <- struct{}{}:
			return func() { <-recomputeSlots }, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	t := time.NewTimer(recomputeWait)
	defer t.Stop()
	select {
	case recomputeSlots <- struct{}{}:
		return func() { <-recomputeSlots }, nil
	case <-t.C:
		return nil, refusal.New(refusal.RecomputeBusy, "the machine is recomputing other workspaces", "retry in a moment")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (w *Workspace) mutateLocked(ctx context.Context, summary string, fn func(s *model.State, nt map[string]*model.Trace) error) (*Outcome, error) {
	s := w.state.Clone()
	nt := map[string]*model.Trace{}
	if err := fn(s, nt); err != nil {
		return nil, err
	}
	// Hard-rule status is one-way, whatever path made the write. It is
	// checked first so its refusal, not a side effect, names the rule.
	if err := hardrules.CheckNoDowngrade(w.state, s, w.deps.fromSeed); err != nil {
		return nil, err
	}
	if err := Invariants(w.deps.Specs, s); err != nil {
		return nil, err
	}
	if err := w.st.save(ctx, s, nt); err != nil {
		return nil, fmt.Errorf("save workspace %s: %w", w.ID, err)
	}
	w.state = s
	for id, t := range nt {
		w.traces[id] = t
	}
	before := w.derived
	w.derived = recompute.Derive(s, w.deps.Specs, w.traceSource())
	out := &Outcome{Changes: recompute.Changes(before, w.derived), Version: w.derived.HeadVersion, Summary: summary}
	w.publish(Event{Type: "changed", IDs: out.Changes, Version: out.Version, Summary: summary})
	if ctx.Value(jobWriteKey{}) == nil && hasStaleExperiment(s, w.derived) {
		w.scheduleAutoReanalyse()
	}
	return out, nil
}

// MetricDelta is one scorecard metric a previewed change would move.
type MetricDelta struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Unit      string   `json:"unit"`
	From      *float64 `json:"from"`
	To        *float64 `json:"to"`
	FromState string   `json:"fromState"`
	ToState   string   `json:"toState"`
}

// Impact is what a change would do, computed on a clone and never written:
// the confirm sheet shows it before a human signs off.
type Impact struct {
	NewVersion int           `json:"newVersion,omitempty"`
	NewlyStale []string      `json:"newlyStale"`
	Metrics    []MetricDelta `json:"metrics"`
	Changes    int           `json:"changes"`
}

// preview runs fn on a clone and derives the result without saving,
// publishing or scheduling anything. A refusal fn or the invariants raise is
// returned as is, so the sheet can show it before the button is pressed.
func (w *Workspace) preview(fn func(s *model.State, nt map[string]*model.Trace) error) (*Impact, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.state.Clone()
	nt := map[string]*model.Trace{}
	if err := fn(s, nt); err != nil {
		return nil, err
	}
	if err := hardrules.CheckNoDowngrade(w.state, s, w.deps.fromSeed); err != nil {
		return nil, err
	}
	if err := Invariants(w.deps.Specs, s); err != nil {
		return nil, err
	}
	src := func(id string) *model.Trace {
		if t, ok := nt[id]; ok {
			return t
		}
		return w.traces[id]
	}
	before, after := w.derived, recompute.Derive(s, w.deps.Specs, src)
	im := &Impact{NewlyStale: []string{}, Metrics: []MetricDelta{}, Changes: len(recompute.Changes(before, after))}
	if after.HeadVersion != before.HeadVersion {
		im.NewVersion = after.HeadVersion
	}
	for id := range after.Stale {
		if _, was := before.Stale[id]; !was {
			im.NewlyStale = append(im.NewlyStale, id)
		}
	}
	slices.Sort(im.NewlyStale)
	old := map[string]recompute.Metric{}
	for _, m := range before.Scorecard {
		old[m.ID] = m
	}
	for _, m := range after.Scorecard {
		o, ok := old[m.ID]
		if ok && sameValue(o.Value, m.Value) && o.State == m.State {
			continue
		}
		im.Metrics = append(im.Metrics, MetricDelta{ID: m.ID, Label: m.Label, Unit: m.Unit, From: o.Value, To: m.Value, FromState: o.State, ToState: m.State})
	}
	return im, nil
}

func sameValue(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// autoPersona is the actor recorded on re-analyses the app starts itself.
var autoPersona = &model.Persona{ID: "auto", Name: "Auto re-analyse", Role: model.RoleSRE}

// scheduleAutoReanalyse queues a re-analyse a short while after an edit left
// experiments stale, so derived results catch up without anyone pressing
// Re-analyse. Edits inside the delay fold into one run; a job already running
// pushes it back. Callers hold w.mu.
func (w *Workspace) scheduleAutoReanalyse() {
	if w.deps.AutoReanalyse <= 0 {
		return
	}
	if w.autoTimer != nil {
		w.autoTimer.Stop()
	}
	w.autoTimer = time.AfterFunc(w.deps.AutoReanalyse, w.runAutoReanalyse)
}

// stopAutoReanalyseLocked cancels a pending automatic re-analyse. The manager
// calls it, holding w.mu, before it closes the workspace's store.
func (w *Workspace) stopAutoReanalyseLocked() {
	if w.autoTimer != nil {
		w.autoTimer.Stop()
		w.autoTimer = nil
	}
}

func (w *Workspace) runAutoReanalyse() {
	w.mu.Lock()
	gone := w.deleted
	w.mu.Unlock()
	if gone {
		return
	}
	if _, busy := w.deps.Jobs.Active(w.ID); busy {
		w.mu.Lock()
		w.scheduleAutoReanalyse()
		w.mu.Unlock()
		return
	}
	if _, err := w.Reanalyse(context.Background(), autoPersona); err != nil {
		slog.Warn("workspace: automatic re-analyse not started", "workspace", w.ID, "err", err)
	}
}

func hasStaleExperiment(s *model.State, d *recompute.Derived) bool {
	for _, e := range s.Experiments {
		if _, st := d.Stale[e.ID]; st {
			return true
		}
	}
	return false
}

// Invariants are checked on the whole state after every edit: references
// resolve, and the hard rules hold for every scenario and fault. Since every
// write checks them, any violation was caused by the edit being made.
func Invariants(sp *specs.Specs, s *model.State) error {
	if err := References(sp, s); err != nil {
		return err
	}
	for _, f := range s.Faults {
		if err := tiers.CheckInjector(s, f); err != nil {
			return err
		}
	}
	for _, ls := range s.LossScenarios {
		if err := tiers.CheckStoredTier(s, ls); err != nil {
			return err
		}
	}
	return nil
}

type refCheck struct {
	kind, field string
	ids         []string
	target      string
	exists      func(string) bool
	owner       string
}

// References verifies every cross-reference resolves.
func References(sp *specs.Specs, s *model.State) error {
	has := func(k string) func(string) bool {
		kd, _ := model.KindByName(k)
		return func(id string) bool { return s.Get(kd, id) != nil }
	}
	var checks []refCheck
	add := func(owner, kind, field, target string, ids ...string) {
		checks = append(checks, refCheck{kind: kind, field: field, ids: ids, target: target, exists: has(target), owner: owner})
	}
	for _, b := range s.Buildings {
		add(b.ID, "building", "siteId", "site", b.SiteID)
	}
	for _, c := range s.ControlActions {
		add(c.ID, "control-action", "fromId", "node", c.FromID)
		add(c.ID, "control-action", "toId", "node", c.ToID)
	}
	for _, f := range s.Feedback {
		add(f.ID, "feedback", "fromId", "node", f.FromID)
		add(f.ID, "feedback", "toId", "node", f.ToID)
	}
	for _, h := range s.Hazards {
		add(h.ID, "hazard", "lossIds", "loss", h.LossIDs...)
	}
	for _, u := range s.UCAs {
		add(u.ID, "uca", "controlActionId", "control-action", u.ControlActionID)
		add(u.ID, "uca", "hazardIds", "hazard", u.HazardIDs...)
	}
	for _, l := range s.LossScenarios {
		add(l.ID, "loss-scenario", "ucaId", "uca", l.UCAID)
		add(l.ID, "loss-scenario", "faultIds", "fault", l.FaultIDs...)
	}
	for _, f := range s.Faults {
		add(f.ID, "fault", "targetNodeId", "node", f.TargetNodeID)
	}
	for _, a := range s.Assertions {
		add(a.ID, "assertion", "hazardIds", "hazard", a.HazardIDs...)
	}
	for _, e := range s.Experiments {
		add(e.ID, "experiment", "ucaIds", "uca", e.UCAIDs...)
		add(e.ID, "experiment", "lossScenarioIds", "loss-scenario", e.LossScenarioIDs...)
		add(e.ID, "experiment", "faultIds", "fault", e.FaultIDs...)
		add(e.ID, "experiment", "assertionIds", "assertion", e.AssertionIDs...)
	}
	for _, r := range s.Requirements {
		add(r.ID, "requirement", "buildingId", "building", r.BuildingID)
	}
	for _, e := range s.Evidence {
		add(e.ID, "evidence", "buildingId", "building", e.BuildingID)
		add(e.ID, "evidence", "ucaIds", "uca", e.UCAIDs...)
		add(e.ID, "evidence", "assertionIds", "assertion", e.AssertionIDs...)
	}
	for _, g := range s.GameDays {
		add(g.ID, "gameday", "ucaIds", "uca", g.UCAIDs...)
		add(g.ID, "gameday", "assertionIds", "assertion", g.AssertionIDs...)
	}
	for _, x := range s.SLOs {
		add(x.ID, "slo", "serviceId", "service", x.ServiceID)
	}
	for _, r := range s.Rollouts {
		add(r.ID, "rollout", "serviceId", "service", r.ServiceID)
	}
	for _, c := range checks {
		for _, id := range c.ids {
			if !c.exists(id) {
				return refusal.Newf(refusal.MissingRef, fmt.Sprintf("point %s at an existing %s, or create %s first", c.field, c.target, id),
					"%s.%s references %s %s, which does not exist", c.owner, c.field, c.target, id).With(c.owner, c.field)
			}
		}
	}
	for _, e := range s.Evidence {
		if e.TraceID != "" && s.Trace(e.TraceID) == nil {
			return refusal.Newf(refusal.MissingRef, "import the trace first", "%s references trace %s, which does not exist", e.ID, e.TraceID).With(e.ID, "traceId")
		}
	}
	for _, a := range s.Assertions {
		for _, ref := range []string{a.DelayParamRef, a.Trigger.ParamRef, a.Response.ParamRef} {
			if ref != "" {
				if _, ok := sp.Params[ref]; !ok {
					return refusal.Newf(refusal.MissingRef, "reference a parameter defined in specs/params.cue", "%s references parameter %s, which does not exist", a.ID, ref).With(a.ID, "paramRef")
				}
			}
		}
	}
	return nil
}

// rights maps each role to the edit areas it may change; "*" means every
// area. The UI hides what a persona cannot use, and the server still refuses
// it here, naming the rule.
var rights = map[string][]string{
	model.RoleSRE:         {"*"},
	model.RoleInfra:       {"*"},
	model.RoleControlsEE:  {model.AreaStructure, model.AreaPlant, model.AreaSafetyRule},
	model.RoleServiceTeam: {model.AreaSLO, model.AreaAssertions},
	model.RoleCompliance:  {},
	model.RoleLeadership:  {},
	model.RoleProduct:     {},
}

// Rights returns a copy of the edit areas of each role, for the UI.
func Rights() map[string][]string { return maps.Clone(rights) }

// CanEdit reports whether a role may edit an area.
func CanEdit(role, area string) bool {
	for _, a := range rights[role] {
		if a == "*" || a == area {
			return true
		}
	}
	return false
}

func checkRight(p *model.Persona, area, target string) error {
	if p == nil {
		return refusal.New(refusal.NoPersona, "no persona is signed in", "pick a persona in the top bar")
	}
	if !CanEdit(p.Role, area) {
		allowed := []string{}
		for _, r := range model.Roles {
			if CanEdit(r, area) {
				allowed = append(allowed, r)
			}
		}
		return refusal.Newf(refusal.EditRights, "switch to a persona with role "+strings.Join(allowed, " or "),
			"%s (%s) cannot edit %s", p.Name, p.Role, area).With(target, "")
	}
	return nil
}

// Persona resolves an actor in this workspace.
func (w *Workspace) Persona(id string) *model.Persona {
	w.mu.Lock()
	defer w.mu.Unlock()
	if p := w.state.Persona(id); p != nil {
		c := *p
		return &c
	}
	return nil
}

func audit(s *model.State, now int64, p *model.Persona, action, target, detail string) {
	e := &model.AuditEntry{Seq: len(s.Audit) + 1, AtMs: now, Action: action, Target: target, Detail: detail}
	if len(s.Audit) > 0 {
		e.Seq = s.Audit[len(s.Audit)-1].Seq + 1
	}
	if p != nil {
		e.PersonaID, e.PersonaName, e.PersonaRole, e.UserEntered = p.ID, p.Name, p.Role, p.UserEntered
	}
	e.Generation = s.Meta.Generation
	s.Audit = append(s.Audit, e)
	if over := len(s.Audit) - model.MaxAuditEntries; over > 0 {
		s.Audit = append([]*model.AuditEntry(nil), s.Audit[over:]...)
		s.Meta.AuditTrimmed += over
	}
}

func toMap(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	return m, json.Unmarshal(b, &m)
}

// changesSince lists what changed between before and the current derived
// state, or nil when there is no earlier state to compare with.
func (w *Workspace) changesSince(before *recompute.Derived) []string {
	if before == nil {
		return nil
	}
	return recompute.Changes(before, w.derived)
}
