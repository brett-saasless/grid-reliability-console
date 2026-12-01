package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"gridrc/internal/assert"
	"gridrc/internal/deploysafety"
	"gridrc/internal/designofrecord"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/internal/slo"
	"gridrc/internal/tiers"
)

// systemFields are set only by domain actions, never by a generic edit.
var systemFields = map[string]map[string]string{
	"experiment":    {"result": "run it in the twin", "designResult": "run the design change in the twin", "promotedVersion": "promote it", "promotionGate": "promote it", "startedOnVersion": "run it in the twin", "stage": "run or promote it"},
	"uca":           {"analyzedBasis": "re-analyse"},
	"loss-scenario": {"analyzedBasis": "re-analyse", "tier": "use Confirm tier"},
	"evidence":      {"confirmation": "use Confirm evidence", "provenance": "import a trace-bearing record", "traceId": "import a trace-bearing record"},
	"gameday":       {"signoffs": "use Sign off", "result": "use Record result", "status": "use the status actions"},
	"slo":           {"objectivePercent": "edit the CUE source", "windowDays": "edit the CUE source", "name": "edit the CUE source", "description": "edit the CUE source", "goodQuery": "edit the CUE source", "totalQuery": "edit the CUE source", "serviceId": "edit the CUE source"},
}

func (w *Workspace) userSource(p *model.Persona) string {
	return fmt.Sprintf("user-entered by %s (%s), %s UTC", p.Name, p.Role, time.UnixMilli(w.deps.Clock.NowMs()).UTC().Format("2006-01-02 15:04"))
}

// Patch edits fields of one entity through the full validation path.
func (w *Workspace) Patch(ctx context.Context, p *model.Persona, kindName, id string, fields map[string]any) (*Outcome, error) {
	k, ok := model.KindByName(kindName)
	if !ok {
		return nil, refusal.Newf("R33.kind", "use one of the entity kinds listed by the API", "%q is not an entity kind", kindName)
	}
	if err := checkRight(p, k.Area, id); err != nil {
		return nil, err
	}
	for f := range fields {
		if why, sys := systemFields[k.Name][f]; sys {
			return nil, refusal.Newf("R33.system-field", why, "%s.%s is set by a domain action, not a direct edit", id, f).With(id, f)
		}
		if f == "id" && fields[f] != id {
			return nil, refusal.New("R33.id", "IDs are permanent", "create a new entity instead").With(id, "id")
		}
	}
	return w.mutate(ctx, fmt.Sprintf("%s edited %s", p.Name, id), func(s *model.State, _ map[string]*model.Trace) error {
		cur := s.Get(k, id)
		if cur == nil {
			return refusal.Newf("R33.not-found", "pick an existing entity", "%s %s does not exist", k.Name, id).With(id, "")
		}
		m, err := toMap(cur)
		if err != nil {
			return fmt.Errorf("encode %s: %w", id, err)
		}
		changedNumbers := []string{}
		for f, v := range fields {
			if _, isNum := v.(float64); isNum && !reflect.DeepEqual(m[f], v) {
				changedNumbers = append(changedNumbers, f)
			}
			if f == "params" || f == "observed" {
				changedNumbers = append(changedNumbers, f)
			}
			m[f] = v
		}
		next, err := decodeStrict(s, k, m)
		if err != nil {
			return refusal.Newf("SPEC."+k.Name+".shape", "send fields with the types the schema uses", "%s: %v", id, err).With(id, "")
		}
		if err := w.kindHooks(s, k, cur, next, p, changedNumbers); err != nil {
			return err
		}
		if err := w.deps.Specs.ValidateEntity(k.Def, next); err != nil {
			if r, ok := refusal.As(err); ok {
				return r.With(id, r.Field)
			}
			return err
		}
		s.Put(k, next)
		return nil
	})
}

func decodeStrict(s *model.State, k model.Kind, m map[string]any) (any, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	next := s.New(k, "")
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(next); err != nil {
		return nil, err
	}
	return next, nil
}

// kindHooks run kind-specific validation and derivation on an edited entity.
func (w *Workspace) kindHooks(s *model.State, k model.Kind, prev, next any, p *model.Persona, changedNumbers []string) error {
	// Edit-time bounds, the same as the import bounds (D12).
	if lim := model.MaxEntities(k.Name); prev == nil && len(s.List(k)) >= lim {
		return refusal.Newf("R61.entity-count", "delete some first", "this workspace already holds the limit of %d %s entities", lim, k.Name)
	}
	if f, n, over := model.FanOut(next); over {
		return refusal.Newf("R61.fanout", fmt.Sprintf("link at most %d ids from one list", model.MaxLinksPerList), "%d ids in %s", n, f).With("", f)
	}
	setSource := func(src *map[string]string) {
		if len(changedNumbers) == 0 {
			return
		}
		if *src == nil {
			*src = map[string]string{}
		}
		for _, f := range changedNumbers {
			(*src)[f] = w.userSource(p)
		}
	}
	params := s.Head().Params
	switch e := next.(type) {
	case *model.Site:
		setSource(&e.Sources)
	case *model.Building:
		setSource(&e.Sources)
	case *model.Service:
		setSource(&e.Sources)
	case *model.Live:
		setSource(&e.Sources)
	case *model.Rollout:
		// A rollout only leaves "planned" through Start rollout, which applies
		// the deploy-safety policy; a direct edit may only reset it.
		old, _ := prev.(*model.Rollout)
		if e.Status != "planned" && (old == nil || old.Status != e.Status) {
			return refusal.New("R29.use-start", e.ID+" status can only be reset to planned by an edit", "use Start rollout, which applies the deploy-safety policy").With(e.ID, "status")
		}
	case *model.Fault:
		setSource(&e.Sources)
		if kind, ok := sim.FaultKinds[e.Kind]; ok && e.PathType != kind {
			return refusal.Newf("R19.path-type", "set pathType to "+kind, "a %s fault acts on the %s path, not %s", e.Kind, kind, e.PathType).With(e.ID, "pathType")
		}
	case *model.Assertion:
		g, b, err := assert.SelfTest(e, params)
		if err != nil {
			return refusal.Newf("R21.self-test", "reference signals and parameters that exist", "%s self-test could not run: %v", e.ID, err).With(e.ID, "")
		}
		if g != assert.Pass || b != assert.Fail {
			return refusal.Newf("R21.self-test", "use a trigger and response on different signals, with a satisfiable response",
				"%s self-test failed: known-good trace gave %s (want pass), known-bad gave %s (want fail)", e.ID, g, b).With(e.ID, "")
		}
	case *model.Experiment:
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
			return refusal.New("R18.horizon", e.ID+" ends before its DR event does", "set horizonS to at least drStartS + drDurationS").With(e.ID, "scenario")
		}
	case *model.SLO:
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
			return refusal.Newf("RI.slo.service", "add the service to the inventory first", "service %q is not in this workspace", spec.Service).With(e.ID, "cue")
		}
		slo.Apply(e, spec, svc)
		if old, ok := prev.(*model.SLO); ok {
			prevW := map[string]float64{}
			for _, ow := range old.Observed {
				prevW[ow.Window] = ow.BadRatio
			}
			for i := range e.Observed {
				if v, had := prevW[e.Observed[i].Window]; !had || v != e.Observed[i].BadRatio {
					e.Observed[i].Source = w.userSource(p)
				}
				if e.Observed[i].BadRatio < 0 || e.Observed[i].BadRatio > 1 {
					return refusal.Newf("R26.bad-ratio", "enter a ratio between 0 and 1", "%s window %s bad ratio %g is not a ratio", e.ID, e.Observed[i].Window, e.Observed[i].BadRatio).With(e.ID, "observed")
				}
			}
		}
	}
	return nil
}

// Create adds an entity from a template merged with the given fields.
func (w *Workspace) Create(ctx context.Context, p *model.Persona, kindName string, fields map[string]any) (*Outcome, error) {
	k, ok := model.KindByName(kindName)
	if !ok {
		return nil, refusal.Newf("R33.kind", "use one of the entity kinds listed by the API", "%q is not an entity kind", kindName)
	}
	if err := checkRight(p, k.Area, kindName); err != nil {
		return nil, err
	}
	var newID string
	out, err := w.mutate(ctx, fmt.Sprintf("%s created a %s", p.Name, k.Name), func(s *model.State, _ map[string]*model.Trace) error {
		newID = s.NextID(k)
		m := template(s, k.Name, newID)
		for f, v := range fields {
			if f == "id" {
				continue
			}
			if why, sys := systemFields[k.Name][f]; sys {
				return refusal.Newf("R33.system-field", why, "%s.%s is set by a domain action", newID, f).With(newID, f)
			}
			m[f] = v
		}
		next, err := decodeStrict(s, k, m)
		if err != nil {
			return refusal.Newf("SPEC."+k.Name+".shape", "send fields with the types the schema uses", "%s: %v", newID, err)
		}
		if err := w.kindHooks(s, k, nil, next, p, nil); err != nil {
			return err
		}
		if err := w.deps.Specs.ValidateEntity(k.Def, next); err != nil {
			return err
		}
		s.Put(k, next)
		if k.Name == "experiment" {
			s.Experiment(newID).StartedOnVersion = s.Head().Version
		}
		return nil
	})
	if out != nil {
		out.Extra = map[string]string{"id": newID}
	}
	return out, err
}

// Delete removes an entity. References to it are refused by the invariants,
// naming what still points at it.
func (w *Workspace) Delete(ctx context.Context, p *model.Persona, kindName, id string) (*Outcome, error) {
	k, ok := model.KindByName(kindName)
	if !ok {
		return nil, refusal.Newf("R33.kind", "use one of the entity kinds listed by the API", "%q is not an entity kind", kindName)
	}
	if err := checkRight(p, k.Area, id); err != nil {
		return nil, err
	}
	return w.mutate(ctx, fmt.Sprintf("%s deleted %s", p.Name, id), func(s *model.State, _ map[string]*model.Trace) error {
		if !s.Delete(k, id) {
			return refusal.Newf("R33.not-found", "pick an existing entity", "%s does not exist", id)
		}
		return nil
	})
}

// SetParam edits a design-of-record parameter (brief R65). Plant and design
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
				return refusal.Newf("R65.no-change", "enter a different value", "%s is already %g %s", key, value, def.Unit)
			}
			pc := &model.PendingChange{ID: fmt.Sprintf("PEND-%d", len(s.Pending)+1+len(s.Versions)*100), Param: key, From: cur, To: value,
				RequestedByID: p.ID, RequestedBy: p.Name, RequestedRole: p.Role, AtMs: now}
			s.Pending = append(s.Pending, pc)
			audit(s, now, p, "safety-rule-requested", key, fmt.Sprintf("%g → %g %s, pending controls/EE confirmation", cur, value, def.Unit))
			return nil
		})
	}
	return w.newVersion(ctx, p, map[string]float64{key: value}, "edit", key,
		fmt.Sprintf("Direct edit: %s = %g %s (not twin-validated)", key, value, def.Unit))
}

func (w *Workspace) newVersion(ctx context.Context, p *model.Persona, changes map[string]float64, cause, ref, summary string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, summary, func(s *model.State, _ map[string]*model.Trace) error {
		for k, v := range changes {
			if s.Param(k) == v && len(changes) == 1 {
				return refusal.Newf("R65.no-change", "enter a different value", "%s is already %g", k, v)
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

// MaxRationale caps a confirmation's rationale; it is a sentence, not a report.
const MaxRationale = 500

// checkRationale requires a one-line reason on every confirmation.
func checkRationale(rationale, target string) (string, error) {
	r := strings.TrimSpace(rationale)
	if r == "" {
		return "", refusal.New("R62.rationale", "a confirmation needs a rationale", "say in one sentence why you are confirming").With(target, "rationale")
	}
	if len(r) > MaxRationale {
		return "", refusal.Newf("R62.rationale", "shorten it to one or two sentences", "a rationale is at most %d characters", MaxRationale).With(target, "rationale")
	}
	return r, nil
}

func checkPendingRole(p *model.Persona, id string) error {
	if p != nil && p.Role == model.RoleControlsEE {
		return nil
	}
	who := "no persona"
	if p != nil {
		who = p.Name + " (" + p.Role + ")"
	}
	return refusal.Newf("R65.safety-rule-controls-ee", "switch to a controls/EE persona", "%s cannot confirm a parametric safety-rule change; only controls/EE can", who).With(id, "")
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
			return refusal.Newf("R33.not-found", "pick a pending change", "%s is not pending", id)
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

// tierFn records one tier confirmation.
func tierFn(p *model.Persona, scenarioID, tier, rationale string, now int64) func(*model.State, map[string]*model.Trace) error {
	return func(s *model.State, _ map[string]*model.Trace) error {
		ls := s.Scenario(scenarioID)
		if ls == nil {
			return refusal.Newf("R33.not-found", "pick an existing loss scenario", "%s does not exist", scenarioID)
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

// ConfirmTier records a named human's tier confirmation and the reason for it
// (brief R17, R62).
func (w *Workspace) ConfirmTier(ctx context.Context, p *model.Persona, scenarioID, tier, rationale string) (*Outcome, error) {
	return w.mutate(ctx, fmt.Sprintf("%s confirmed %s as %s", personaName(p), scenarioID, tier), tierFn(p, scenarioID, tier, rationale, w.deps.Clock.NowMs()))
}

// PreviewTier reports what confirming scenarioID as tier would change,
// without writing anything.
func (w *Workspace) PreviewTier(ctx context.Context, p *model.Persona, scenarioID, tier string) (*Impact, error) {
	return w.preview(tierFn(p, scenarioID, tier, "preview", w.deps.Clock.NowMs()))
}

// PreviewPending reports what accepting a pending safety-rule change would
// change, without writing anything.
func (w *Workspace) PreviewPending(ctx context.Context, p *model.Persona, id string) (*Impact, error) {
	return w.preview(w.pendingFn(ctx, p, id, true, "preview", w.deps.Clock.NowMs()))
}

// ClearTier removes a confirmation (same roles as confirming).
func (w *Workspace) ClearTier(ctx context.Context, p *model.Persona, scenarioID string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, fmt.Sprintf("%s cleared the tier on %s", personaName(p), scenarioID), func(s *model.State, _ map[string]*model.Trace) error {
		ls := s.Scenario(scenarioID)
		if ls == nil || ls.Tier == nil {
			return refusal.Newf("R33.not-found", "pick a scenario with a tier", "%s has no tier", scenarioID)
		}
		if err := tiers.CheckConfirm(s, ls, tiers.Propose(s, ls).Tier, p); err != nil {
			return err
		}
		ls.Tier = nil
		audit(s, now, p, "tier-cleared", scenarioID, "")
		return nil
	})
}

func personaName(p *model.Persona) string {
	if p == nil {
		return "nobody"
	}
	return p.Name
}

// AddPersona creates a persona for role. The app chooses its name by the
// first-letter rule; a typed name is refused, never stored (D2, R62).
func (w *Workspace) AddPersona(ctx context.Context, actor *model.Persona, name, role string) (*Outcome, error) {
	if err := checkRight(actor, model.AreaWorkspace, "personas"); err != nil {
		return nil, err
	}
	if !model.Contains(model.Roles, role) {
		return nil, refusal.Newf("R62.role", "choose one of the roles: "+strings.Join(model.Roles, ", "), "%q is not a role", role)
	}
	if name != "" {
		return nil, refusal.New("R62.name", "persona names are chosen by the app, not typed", "send only the role; the app names the persona")
	}
	now := w.deps.Clock.NowMs()
	var id string
	out, err := w.mutate(ctx, "persona added", func(s *model.State, _ map[string]*model.Trace) error {
		id = fmt.Sprintf("P-%d", len(s.Personas)+1)
		for s.Persona(id) != nil {
			id += "x"
		}
		np := &model.Persona{ID: id, Name: model.PersonaName(s, role), Role: role, Avatar: role}
		s.Personas = append(s.Personas, np)
		audit(s, now, actor, "persona-created", id, fmt.Sprintf("%s (%s)", np.Name, role))
		return nil
	})
	if out != nil {
		out.Extra = map[string]string{"id": id}
	}
	return out, err
}

// SetPersonaRole changes a persona's role (audited). The persona is renamed
// so its name keeps the role's first letter (D2).
func (w *Workspace) SetPersonaRole(ctx context.Context, actor *model.Persona, id, role string) (*Outcome, error) {
	if err := checkRight(actor, model.AreaWorkspace, "personas"); err != nil {
		return nil, err
	}
	if !model.Contains(model.Roles, role) {
		return nil, refusal.Newf("R62.role", "choose one of the roles: "+strings.Join(model.Roles, ", "), "%q is not a role", role)
	}
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, "persona role changed", func(s *model.State, _ map[string]*model.Trace) error {
		t := s.Persona(id)
		if t == nil {
			return refusal.Newf("R33.not-found", "pick an existing persona", "%s does not exist", id)
		}
		if t.Role == role {
			return nil
		}
		old, oldName := t.Role, t.Name
		t.Role, t.Avatar = role, role
		// Someone must always be able to manage personas, reset and delete,
		// or the workspace is locked for good.
		manager := false
		for _, p := range s.Personas {
			manager = manager || CanEdit(p.Role, model.AreaWorkspace)
		}
		if !manager {
			return refusal.Newf("R62.last-manager", "keep at least one SRE or Infra persona",
				"%s is the last persona that can manage this workspace", oldName)
		}
		if !model.ValidPersonaName(t.Name, role) {
			t.Name = model.PersonaName(s, role)
		}
		audit(s, now, actor, "persona-role-changed", id, fmt.Sprintf("%s: %s → %s, now named %s", oldName, old, role, t.Name))
		return nil
	})
}

// SwitchPersona records a persona switch in the audit trail.
func (w *Workspace) SwitchPersona(ctx context.Context, to string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, "persona switched", func(s *model.State, _ map[string]*model.Trace) error {
		t := s.Persona(to)
		if t == nil {
			return refusal.Newf("R33.not-found", "pick an existing persona", "%s does not exist", to)
		}
		audit(s, now, t, "persona-switched", to, fmt.Sprintf("now acting as %s (%s)", t.Name, t.Role))
		return nil
	})
}

// SignOff adds the persona's sign-off to a GameDay plan.
func (w *Workspace) SignOff(ctx context.Context, p *model.Persona, gdID string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, personaName(p)+" signed off "+gdID, func(s *model.State, _ map[string]*model.Trace) error {
		g := s.GameDay(gdID)
		if g == nil {
			return refusal.Newf("R33.not-found", "pick an existing GameDay", "%s does not exist", gdID)
		}
		if p == nil || !model.Contains(g.RequiredSignoffs, p.Role) {
			return refusal.Newf("R24.signoff-role", "switch to a persona whose role is in the required sign-offs", "%s's role is not a required sign-off for %s", personaName(p), gdID)
		}
		for _, so := range g.Signoffs {
			if so.Role == p.Role {
				return refusal.Newf("R24.signoff-done", "no action needed", "%s already has a %s sign-off from %s", gdID, so.Role, so.PersonaName)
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
			return refusal.Newf("R33.not-found", "pick an existing GameDay", "%s does not exist", gdID)
		}
		allowed := map[string][]string{"draft": {"ready"}, "ready": {"running", "draft"}, "running": {"completed", "aborted"}}
		if !model.Contains(allowed[g.Status], status) {
			return refusal.Newf("R24.transition", "follow draft → ready → running → completed or aborted", "%s cannot move from %s to %s", gdID, g.Status, status)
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
				return refusal.Newf("R24.signoffs-missing", fmt.Sprintf("collect sign-offs from %v", missing), "%s is missing required sign-offs: %v", gdID, missing)
			}
		}
		if status == "aborted" {
			if !model.Contains(g.AbortCriteria, abortCriterion) {
				return refusal.Newf("R24.abort-criterion", "name one of the plan's abort criteria", "an abort must record which criterion fired")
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

// ConfirmRecord confirms an imported evidence record or GameDay result.
// Plant-touching records need controls/EE (brief R62).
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
			return refusal.Newf("R33.not-found", "pick an imported record", "%s has nothing to confirm", id)
		}
		if *conf == nil || (*conf).State != model.ConfImportedUnconfirmed {
			return refusal.Newf("R62.not-pending", "no action needed", "%s is not awaiting confirmation", id)
		}
		if p == nil || !model.Contains(roles, p.Role) {
			return refusal.Newf("R62.controls-ee", "switch to a persona with role "+fmt.Sprint(roles), "%s (%s) cannot confirm %s", personaName(p), roleOf(p), id)
		}
		*conf = &model.Confirmation{State: model.ConfConfirmed, PersonaID: p.ID, PersonaName: p.Name, PersonaRole: p.Role, AtMs: now}
		audit(s, now, p, "evidence-confirmed", id, "imported record confirmed")
		return nil
	})
}

func roleOf(p *model.Persona) string {
	if p == nil {
		return "none"
	}
	return p.Role
}

// StartRollout applies the deploy-safety policy (brief R29).
func (w *Workspace) StartRollout(ctx context.Context, p *model.Persona, id string) (*Outcome, error) {
	if err := checkRight(p, model.AreaDeploy, id); err != nil {
		return nil, err
	}
	w.mu.Lock()
	d := w.derived
	w.mu.Unlock()
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, "rollout "+id, func(s *model.State, _ map[string]*model.Trace) error {
		var ro *model.Rollout
		for _, r := range s.Rollouts {
			if r.ID == id {
				ro = r
			}
		}
		if ro == nil {
			return refusal.Newf("R33.not-found", "pick an existing rollout", "%s does not exist", id)
		}
		status, err := deploysafety.Decide(d.DeploySafety, ro.ServiceID)
		if err != nil {
			return err
		}
		ro.Status, ro.Reason = status, ""
		if status == "slowed" {
			ro.Reason = "error budget below 25 %: canary at 5 % of traffic"
		}
		audit(s, now, p, "rollout-"+status, id, ro.Reason)
		return nil
	})
}

// SetStaleNote records why an item remains stale after re-analyse (gap G8).
func (w *Workspace) SetStaleNote(ctx context.Context, p *model.Persona, id, note string) (*Outcome, error) {
	if err := checkRight(p, model.AreaSTPA, id); err != nil {
		return nil, err
	}
	return w.mutate(ctx, "stale note on "+id, func(s *model.State, _ map[string]*model.Trace) error {
		if ls := s.Scenario(id); ls != nil {
			ls.StaleNote = note
		} else if u := s.UCA(id); u != nil {
			u.StaleNote = note
		} else if e := s.Experiment(id); e != nil {
			e.StaleNote = note
		} else {
			return refusal.Newf("R33.not-found", "pick a UCA, loss scenario or experiment", "%s does not exist", id)
		}
		return nil
	})
}

func template(s *model.State, kind, id string) map[string]any {
	firstID := func(k string) string {
		kd, _ := model.KindByName(k)
		l := s.List(kd)
		if len(l) == 0 {
			return ""
		}
		return reflect.ValueOf(l[0]).Elem().FieldByName("ID").String()
	}
	switch kind {
	case "site":
		return map[string]any{"id": id, "name": "New site (fictional)", "utility": "Fictional utility", "status": "pre-operational"}
	case "building":
		return map[string]any{"id": id, "siteId": firstID("site"), "name": "New building", "itLoadMW": 50.0, "mechLoadMW": 20.0, "bessPowerMW": 75.0, "bessDurationH": 4.0, "status": "pre-operational"}
	case "service":
		return map[string]any{"id": id, "name": "new-service", "owned": true, "cluster": "eks-cloud", "zone": "IT"}
	case "node":
		return map[string]any{"id": id, "name": "New controller", "type": "controller", "zone": "IT", "plantAsset": "none", "layer": 2}
	case "control-action", "feedback":
		n := firstID("node")
		return map[string]any{"id": id, "name": "New path", "fromId": n, "toId": n, "via": "NATS"}
	case "loss":
		return map[string]any{"id": id, "title": "New loss"}
	case "hazard":
		return map[string]any{"id": id, "title": "New hazard", "severity": "marginal", "lossIds": []any{}}
	case "uca":
		return map[string]any{"id": id, "controlActionId": firstID("control-action"), "type": "not-provided", "text": "New unsafe control action", "context": "", "hazardIds": []any{firstID("hazard")}}
	case "loss-scenario":
		return map[string]any{"id": id, "ucaId": firstID("uca"), "text": "New loss scenario", "eventClass": "failure", "phase": "coping", "faultIds": []any{}, "thermalRunaway": false, "fireProtectionDefeat": false}
	case "fault":
		return map[string]any{"id": id, "name": "New fault", "kind": "setpoint-lost", "pathType": "control", "injector": "twin", "targetNodeId": firstID("node"), "params": map[string]any{"atS": 60.0, "durationMs": 10000.0}}
	case "assertion":
		return map[string]any{"id": id, "title": "New assertion", "hazardIds": []any{firstID("hazard")},
			"trigger": map[string]any{"signal": "dr_active", "op": ">=", "value": 1.0}, "delayBoundMs": 60000.0,
			"response": map[string]any{"signal": "grid_import_mw", "op": "<=", "value": 0.0}, "holdMs": 60000.0}
	case "experiment":
		return map[string]any{"id": id, "title": "New experiment", "ucaIds": []any{}, "lossScenarioIds": []any{}, "faultIds": []any{}, "assertionIds": []any{},
			"hypothesis": "", "baseline": "", "scenario": map[string]any{"drStartS": 60.0, "drDurationS": 3600.0, "horizonS": 4560.0}, "patches": []any{}, "stage": "hypothesis", "blastRadius": ""}
	case "requirement":
		return map[string]any{"id": id, "text": "New requirement", "evidenceType": "full-load", "buildingId": firstID("building"), "source": "user-entered"}
	case "evidence":
		return map[string]any{"id": id, "type": "full-load", "buildingId": firstID("building"), "title": "Hand-entered record", "result": "recorded", "provenance": "hand-entered", "ucaIds": []any{}, "assertionIds": []any{}, "userEntered": true}
	case "gameday":
		return map[string]any{"id": id, "title": "New GameDay", "scope": "", "blastRadius": "", "abortCriteria": []any{"any assertion fails"}, "requiredSignoffs": []any{"sre"}, "signoffs": []any{}, "ucaIds": []any{}, "assertionIds": []any{}, "status": "draft"}
	case "slo":
		return map[string]any{"id": id, "serviceId": firstID("service"), "name": "new-slo", "cue": "service: \"api-gateway\"\nname: \"new-slo\"\ndescription: \"New SLO\"\nobjectivePercent: 99.9\nwindowDays: 30\nindicator: {\n\tgood: \"sum(rate(http_requests_total{code!~\\\"5..\\\"}[{{.window}}]))\"\n\ttotal: \"sum(rate(http_requests_total[{{.window}}]))\"\n}\n", "observed": []any{}}
	case "incident":
		return map[string]any{"id": id, "title": "New incident", "status": "open", "startMs": 0, "stepMs": 1000, "workloadMW": []any{}, "poiImportMW": []any{}, "timeline": []any{}, "attribution": ""}
	case "grid-event":
		return map[string]any{"id": id, "kind": "dr", "title": "DR event", "startMs": 0, "endMs": 0, "active": false}
	case "rollout":
		return map[string]any{"id": id, "serviceId": firstID("service"), "version": "v0.0.1", "status": "planned"}
	case "live":
		return map[string]any{"id": id, "socPercent": 80.0}
	}
	return map[string]any{"id": id}
}
