// Package designofrecord owns the versioned design of record:
// model versions, re-validation against the stored traces that validated
// them, the fidelity gate (an insight from an unvalidated model needs a
// confirming trace-bearing record) and gated promotion with the head-moved
// refusal. There is never a three-way merge.
package designofrecord

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strings"

	"gridrc/internal/assert"
	"gridrc/internal/bus"
	"gridrc/internal/evidence"
	"gridrc/internal/model"
	"gridrc/internal/recompute"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/specs"
)

// TraceSource returns sample data for a stored trace.
type TraceSource = recompute.TraceSource

// Validate re-runs a version against each candidate trace and sets its
// validation status. A version stays validated only if it reproduces every
// trace within the stated tolerance.
func Validate(ctx context.Context, b *bus.Bus, wsID string, s *model.State, v *model.ModelVersion, candidates []string, traces TraceSource) error {
	tol := v.Params[sim.PToleranceRMSEPercent]
	v.Reproductions = nil
	v.ValidatingTraceIDs = nil
	allOK, disturbance := true, false
	for _, id := range candidates {
		meta := s.Trace(id)
		data := traces(id)
		if meta == nil || data == nil || meta.Replay == nil {
			continue
		}
		if meta.Provenance != model.ProvSeeded && meta.Provenance != model.ProvImported {
			continue // only trace-bearing records validate a twin; never the twin's own runs
		}
		tw, err := sim.Run(ctx, b, sim.RunPrefix(wsID, fmt.Sprintf("validate-v%d-%s", v.Version, id), 0), v.Params, sim.ReplayScenario(meta.Replay), 1)
		if err != nil {
			return fmt.Errorf("validate v%d against %s: %w", v.Version, id, err)
		}
		nrmse, err := sim.NRMSEPercent(data, tw, meta.Replay.Channel)
		if err != nil {
			return fmt.Errorf("validate v%d against %s: %w", v.Version, id, err)
		}
		r := model.Reproduction{TraceID: id, NRMSEPercent: math.Round(nrmse*100) / 100, TolerancePercent: tol,
			Reproduced: nrmse <= tol, Channel: meta.Replay.Channel}
		v.Reproductions = append(v.Reproductions, r)
		v.ValidatingTraceIDs = append(v.ValidatingTraceIDs, id)
		if !r.Reproduced {
			allOK = false
		}
		if meta.Category == "disturbance" {
			disturbance = true
		}
	}
	switch {
	case len(v.Reproductions) == 0 || !allOK:
		v.ValidationStatus = model.ValUnvalidated
	case disturbance:
		v.ValidationStatus = model.ValDisturbance
	default:
		v.ValidationStatus = model.ValCommissioning
	}
	return nil
}

// Actor names who caused a version.
type Actor struct {
	Name string
	Role string
}

// NewVersion appends a version built from the head plus changes, then
// re-validates it automatically against the head's validating traces plus
// any extra candidates.
func NewVersion(ctx context.Context, b *bus.Bus, wsID string, s *model.State, nowMs int64, changes map[string]float64,
	causeKind, causeRef, summary string, actor Actor, twinValidated bool, extra []string, traces TraceSource) (*model.ModelVersion, error) {
	head := s.Head()
	if head == nil {
		return nil, fmt.Errorf("no design of record")
	}
	nv := &model.ModelVersion{Version: head.Version + 1, CreatedAtMs: nowMs, CauseKind: causeKind, CauseRef: causeRef,
		Summary: summary, ActorName: actor.Name, ActorRole: actor.Role, Params: map[string]float64{}, TwinValidated: twinValidated}
	maps.Copy(nv.Params, head.Params)
	for _, k := range model.SortedKeys(changes) {
		if nv.Params[k] != changes[k] {
			nv.Changes = append(nv.Changes, model.ParamChange{Param: k, From: nv.Params[k], To: changes[k]})
		}
		nv.Params[k] = changes[k]
	}
	nv.StructureHash = recompute.StructureHash(s)
	cands := append(append([]string{}, head.ValidatingTraceIDs...), extra...)
	if err := Validate(ctx, b, wsID, s, nv, dedupe(cands), traces); err != nil {
		return nil, err
	}
	s.Versions = append(s.Versions, nv)
	return nv, nil
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// SeedVersion builds version 1 from spec defaults.
func SeedVersion(sp *specs.Specs, s *model.State, nowMs int64) *model.ModelVersion {
	v := &model.ModelVersion{Version: 1, CreatedAtMs: nowMs, CauseKind: "seed", Summary: "Seed design of record (fictional building B-1)",
		Params: sp.Defaults(), TwinValidated: true, ValidationStatus: model.ValUnvalidated}
	v.StructureHash = recompute.StructureHash(s)
	return v
}

// GateResult says how a promotion satisfied the fidelity gate.
type GateResult struct {
	Gate          string
	ExtraTraceIDs []string
}

// CheckPromotion applies every promotion rule in order: edit rights, the
// head-moved refusal, a current design run, the safety-rule role rule, and
// the fidelity gate.
func CheckPromotion(s *model.State, e *model.Experiment, persona *model.Persona) (GateResult, error) {
	var g GateResult
	if persona == nil || !model.Contains(model.EditorRoles, persona.Role) {
		who := "no persona"
		if persona != nil {
			who = persona.Name + " (" + persona.Role + ")"
		}
		return g, refusal.Newf(refusal.EditRights, "switch to an SRE, infra or controls/EE persona", "%s cannot promote insights", who).With(e.ID, "stage")
	}
	if e.Stage == "promoted" {
		return g, refusal.Newf(refusal.PromoteDone, "start a new experiment for a further change", "%s was already promoted as v%d", e.ID, e.PromotedVersion).With(e.ID, "stage")
	}
	if len(e.Patches) == 0 {
		return g, refusal.New(refusal.PromoteNoPatches, e.ID+" has no design change to promote", "add a patch in blast-radius analysis and run it in the twin").With(e.ID, "patches")
	}
	head := s.Head()
	if head == nil {
		return g, fmt.Errorf("no design of record")
	}
	if e.StartedOnVersion != head.Version {
		return g, refusal.Newf(refusal.PromoteHeadMoved, "re-run on current head",
			"the design of record moved from v%d to v%d since %s started; there is no merge", e.StartedOnVersion, head.Version, e.ID).With(e.ID, "stage")
	}
	if e.DesignResult == nil || e.DesignResult.ModelVersion != head.Version || e.DesignResult.Basis["design-of-record"] != recompute.ExperimentBasis(s, e, true)["design-of-record"] {
		return g, refusal.New(refusal.PromoteNoDesignRun, e.ID+" has no current twin run of its design change", "run the design change in the twin on the current head").With(e.ID, "designResult")
	}
	for _, o := range e.DesignResult.Assertions {
		if o.Verdict == assert.Fail {
			return g, refusal.Newf(refusal.PromoteDesignFails, "iterate the design change in the twin until its assertions pass",
				"the design change still fails %s in %d of %d runs", o.AssertionID, o.Fail, e.DesignResult.Runs).With(e.ID, "designResult")
		}
	}
	for _, p := range e.Patches {
		if strings.HasPrefix(p.Param, "safety.") || p.Param == sim.PBMSTripC {
			if persona.Role != model.RoleControlsEE {
				return g, refusal.Newf(refusal.ConfirmSafetyRule, "switch to a controls/EE persona to promote",
					"%s changes parametric safety rule %s; only controls/EE can confirm it", e.ID, p.Param).With(e.ID, "patches")
			}
		}
	}
	if head.ValidationStatus != model.ValUnvalidated {
		g.Gate = "validated-twin"
		return g, nil
	}
	if e.ConfirmingRecordID == "" {
		return g, refusal.Newf(refusal.PromoteFidelityGate, "link a confirming trace-bearing GameDay or commissioning record, or validate the model first",
			"head v%d is unvalidated: an insight from an unvalidated model needs a confirming GameDay or commissioning test", head.Version).With(e.ID, "confirmingRecordId")
	}
	rec, err := evidence.ConfirmingRecord(s, e.ConfirmingRecordID)
	if err != nil {
		return g, refusal.New(refusal.EvidenceTraceOnly, err.Error(), "use a seeded or imported trace-bearing record, confirmed by a correctly-roled persona").With(e.ID, "confirmingRecordId")
	}
	related := false
	for _, u := range rec.UCAIDs {
		related = related || model.Contains(e.UCAIDs, u)
	}
	for _, a := range rec.AssertionIDs {
		related = related || model.Contains(e.AssertionIDs, a)
	}
	if !related {
		return g, refusal.Newf(refusal.EvidenceUnrelated, "link a record that covers one of this experiment's UCAs or assertions",
			"%s covers none of %s's UCAs or assertions", e.ConfirmingRecordID, e.ID).With(e.ID, "confirmingRecordId")
	}
	g.Gate, g.ExtraTraceIDs = "trace-evidence", []string{rec.TraceID}
	return g, nil
}
