// Package evidence computes commissioning and ride-through evidence coverage
// against the requirement checklist. It shows evidence and
// coverage; it never claims "compliant".
package evidence

import (
	"errors"

	"gridrc/internal/model"
)

// Requirement coverage states.
const (
	StateEvidenced            = "evidenced"
	StateUnverifiedOnly       = "unverified-only"
	StateAwaitingConfirmation = "awaiting-confirmation"
	StateGap                  = "gap"
)

// RequirementStatus is the coverage of one checklist line.
type RequirementStatus struct {
	RequirementID string   `json:"requirementId"`
	State         string   `json:"state"` // evidenced | unverified-only | awaiting-confirmation | gap
	RecordIDs     []string `json:"recordIds"`
}

// Coverage is the ledger summary.
type Coverage struct {
	Requirements []RequirementStatus `json:"requirements"`
	Evidenced    int                 `json:"evidenced"`
	Unverified   int                 `json:"unverified"`
	Gaps         int                 `json:"gaps"`
	Total        int                 `json:"total"`
}

// TraceBearing reports whether a record can count as verified evidence:
// it carries a seeded or imported trace and, if imported, a confirmation.
func TraceBearing(s *model.State, e *model.EvidenceRecord) bool {
	if e.TraceID == "" || s.Trace(e.TraceID) == nil {
		return false
	}
	if e.Provenance != model.ProvSeeded && e.Provenance != model.ProvImported {
		return false
	}
	return e.Confirmation == nil || e.Confirmation.State == model.ConfConfirmed
}

// Compute evaluates the checklist.
func Compute(s *model.State) Coverage {
	var c Coverage
	for _, r := range s.Requirements {
		st := RequirementStatus{RequirementID: r.ID, State: StateGap}
		awaiting, unverified := false, false
		for _, e := range s.Evidence {
			if e.Type != r.EvidenceType || e.BuildingID != r.BuildingID {
				continue
			}
			st.RecordIDs = append(st.RecordIDs, e.ID)
			switch {
			case TraceBearing(s, e):
				st.State = StateEvidenced
			case e.Confirmation != nil && e.Confirmation.State == model.ConfImportedUnconfirmed:
				awaiting = true
			default:
				unverified = true
			}
		}
		if st.State != StateEvidenced {
			switch {
			case awaiting:
				st.State = StateAwaitingConfirmation
			case unverified:
				st.State = StateUnverifiedOnly
			}
		}
		switch st.State {
		case StateEvidenced:
			c.Evidenced++
		case StateGap:
			c.Gaps++
		default:
			c.Unverified++
		}
		c.Total++
		c.Requirements = append(c.Requirements, st)
	}
	return c
}

// Confirming is a record that can satisfy the fidelity gate.
type Confirming struct {
	TraceID      string
	UCAIDs       []string
	AssertionIDs []string
}

// ConfirmingRecord resolves a record ID (evidence or GameDay) that may
// satisfy the fidelity gate. The error says, in words for the person
// promoting, why a record that is not trace-bearing and confirmed does not.
func ConfirmingRecord(s *model.State, id string) (Confirming, error) {
	if e := s.EvidenceRecord(id); e != nil {
		if !TraceBearing(s, e) {
			if e.Provenance == model.ProvHandEntered || e.TraceID == "" {
				return Confirming{}, errors.New(id + " is unverified evidence (hand-entered or no trace) and never satisfies the gate")
			}
			return Confirming{}, errors.New(id + " is imported and unconfirmed; a correctly-roled persona must confirm it first")
		}
		return Confirming{TraceID: e.TraceID, UCAIDs: e.UCAIDs, AssertionIDs: e.AssertionIDs}, nil
	}
	if g := s.GameDay(id); g != nil {
		r := g.Result
		if r == nil {
			return Confirming{}, errors.New(id + " has no results record")
		}
		if r.TraceID == "" || r.Provenance == model.ProvHandEntered || s.Trace(r.TraceID) == nil {
			return Confirming{}, errors.New(id + " result is unverified evidence (hand-entered, no trace) and never satisfies the gate")
		}
		if r.Confirmation != nil && r.Confirmation.State != model.ConfConfirmed {
			return Confirming{}, errors.New(id + " result is imported and unconfirmed; a correctly-roled persona must confirm it first")
		}
		return Confirming{TraceID: r.TraceID, UCAIDs: g.UCAIDs, AssertionIDs: g.AssertionIDs}, nil
	}
	return Confirming{}, errors.New(id + " is not an evidence record or GameDay")
}
