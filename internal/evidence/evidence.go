// Package evidence computes commissioning and ride-through evidence coverage
// against the requirement checklist (brief R28, R64). It shows evidence and
// coverage; it never claims "compliant".
package evidence

import (
	"gridrc/internal/model"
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
		st := RequirementStatus{RequirementID: r.ID, State: "gap"}
		awaiting, unverified := false, false
		for _, e := range s.Evidence {
			if e.Type != r.EvidenceType || e.BuildingID != r.BuildingID {
				continue
			}
			st.RecordIDs = append(st.RecordIDs, e.ID)
			switch {
			case TraceBearing(s, e):
				st.State = "evidenced"
			case e.Confirmation != nil && e.Confirmation.State == model.ConfImportedUnconfirmed:
				awaiting = true
			default:
				unverified = true
			}
		}
		if st.State != "evidenced" {
			switch {
			case awaiting:
				st.State = "awaiting-confirmation"
			case unverified:
				st.State = "unverified-only"
			}
		}
		switch st.State {
		case "evidenced":
			c.Evidenced++
		case "gap":
			c.Gaps++
		default:
			c.Unverified++
		}
		c.Total++
		c.Requirements = append(c.Requirements, st)
	}
	return c
}

// ConfirmingRecord resolves a record ID (evidence or GameDay) that may
// satisfy the fidelity gate, and reports whether it is trace-bearing and
// confirmed (brief R23, R64).
func ConfirmingRecord(s *model.State, id string) (traceID string, ucaIDs, assertionIDs []string, ok bool, why string) {
	if e := s.EvidenceRecord(id); e != nil {
		if !TraceBearing(s, e) {
			if e.Provenance == model.ProvHandEntered || e.TraceID == "" {
				return "", nil, nil, false, id + " is unverified evidence (hand-entered or no trace) and never satisfies the gate"
			}
			return "", nil, nil, false, id + " is imported and unconfirmed; a correctly-roled persona must confirm it first"
		}
		return e.TraceID, e.UCAIDs, e.AssertionIDs, true, ""
	}
	if g := s.GameDay(id); g != nil {
		r := g.Result
		if r == nil {
			return "", nil, nil, false, id + " has no results record"
		}
		if r.TraceID == "" || r.Provenance == model.ProvHandEntered || s.Trace(r.TraceID) == nil {
			return "", nil, nil, false, id + " result is unverified evidence (hand-entered, no trace) and never satisfies the gate"
		}
		if r.Confirmation != nil && r.Confirmation.State != model.ConfConfirmed {
			return "", nil, nil, false, id + " result is imported and unconfirmed; a correctly-roled persona must confirm it first"
		}
		return r.TraceID, g.UCAIDs, g.AssertionIDs, true, ""
	}
	return "", nil, nil, false, id + " is not an evidence record or GameDay"
}
