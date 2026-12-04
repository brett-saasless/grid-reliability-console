package recompute

import (
	"gridrc/internal/assert"
	"gridrc/internal/evidence"
	"gridrc/internal/model"
)

// UCAStatus is the coverage state of a UCA.
type UCAStatus struct {
	Confirmed   bool     `json:"confirmed"`
	Experiments []string `json:"experiments"`
	Covered     bool     `json:"covered"`
}

// RecordResult is an assertion evaluated on a trace-bearing record.
type RecordResult struct {
	RecordID    string `json:"recordId"`
	AssertionID string `json:"assertionId"`
	Verdict     string `json:"verdict"`
	Detail      string `json:"detail"`
}

// HazardStatus summarises assertion results for a hazard on the current head.
type HazardStatus struct {
	Assertions []string `json:"assertions"`
	Passing    []string `json:"passing"`
	Failing    []string `json:"failing"`
	// NotEvaluated lists assertions whose only results are stale: an input
	// changed and they have not been re-run on the head yet.
	NotEvaluated []string `json:"notEvaluated"`
	// State is passing | failing | not-evaluated | untested.
	State string `json:"state"`
}

// deriveUCAStatus marks a UCA covered when it has at least one loss
// scenario, every one of its scenarios has a confirmed tier, and at least
// one experiment targets it.
func deriveUCAStatus(s *model.State) map[string]UCAStatus {
	expsByUCA := map[string][]string{}
	for _, e := range s.Experiments {
		for _, u := range e.UCAIDs {
			expsByUCA[u] = append(expsByUCA[u], e.ID)
		}
	}
	out := map[string]UCAStatus{}
	for _, u := range s.UCAs {
		scs := s.ScenariosOf(u.ID)
		confirmed := len(scs) > 0
		for _, ls := range scs {
			if ls.Tier == nil || ls.Tier.State != model.ConfConfirmed {
				confirmed = false
			}
		}
		st := UCAStatus{Confirmed: confirmed, Experiments: expsByUCA[u.ID]}
		st.Covered = confirmed && len(st.Experiments) > 0
		out[u.ID] = st
	}
	return out
}

// assertionRuns is what the experiments say about each assertion ID.
type assertionRuns struct {
	passed   map[string]bool // passed at least once on the head, in an up-to-date result
	failed   map[string]bool // failed at least once on the head, in an up-to-date result
	staleRan map[string]bool // ran only in results that are stale or from an older version
}

// collectAssertionRuns reads the latest result of every experiment. Results
// that are stale, or were produced on a version other than the head, count
// only as "ran", never as a pass or a failure.
func collectAssertionRuns(s *model.State, stale map[string][]string) assertionRuns {
	r := assertionRuns{passed: map[string]bool{}, failed: map[string]bool{}, staleRan: map[string]bool{}}
	head := s.Head()
	for _, e := range s.Experiments {
		if e.Result == nil {
			continue
		}
		_, st := stale[e.ID]
		if st || head == nil || e.Result.ModelVersion != head.Version {
			for _, o := range e.Result.Assertions {
				r.staleRan[o.AssertionID] = true
			}
			continue
		}
		for _, o := range e.Result.Assertions {
			r.passed[o.AssertionID] = r.passed[o.AssertionID] || o.Pass > 0 && o.Verdict == assert.Pass
			r.failed[o.AssertionID] = r.failed[o.AssertionID] || o.Verdict == assert.Fail
		}
	}
	return r
}

// deriveHazardStatus rolls assertion results up to each hazard. An assertion
// counts as passing for a hazard when it passed in at least one up-to-date
// experiment on the head; failures are listed beside it. A hazard is
// passing if any assertion passes, else failing if any fails, else
// not-evaluated if any ran only in stale results, else untested.
func deriveHazardStatus(s *model.State, stale map[string][]string) map[string]HazardStatus {
	runs := collectAssertionRuns(s, stale)
	out := map[string]HazardStatus{}
	for _, h := range s.Hazards {
		hs := HazardStatus{}
		for _, a := range s.Assertions {
			if !model.Contains(a.HazardIDs, h.ID) {
				continue
			}
			hs.Assertions = append(hs.Assertions, a.ID)
			passed, failed := runs.passed[a.ID], runs.failed[a.ID]
			if passed {
				hs.Passing = append(hs.Passing, a.ID)
			}
			if failed {
				hs.Failing = append(hs.Failing, a.ID)
			}
			if !passed && !failed && runs.staleRan[a.ID] {
				hs.NotEvaluated = append(hs.NotEvaluated, a.ID)
			}
		}
		switch {
		case len(hs.Passing) > 0:
			hs.State = "passing"
		case len(hs.Failing) > 0:
			hs.State = "failing"
		case len(hs.NotEvaluated) > 0:
			hs.State = MetricNotEvaluated
		default:
			hs.State = "untested"
		}
		out[h.ID] = hs
	}
	return out
}

// deriveRecordResults evaluates the linked assertions against every
// trace-bearing evidence record and every GameDay whose result carries a
// recorded (not hand-entered) trace. Records whose trace is not stored are
// skipped. These results are shown on the records; they do not feed
// hazard status.
func deriveRecordResults(s *model.State, traces TraceSource, params map[string]float64) []RecordResult {
	var out []RecordResult
	runOn := func(recordID, traceID string, assertionIDs []string) {
		tr := traces(traceID)
		if tr == nil {
			return
		}
		for _, aid := range assertionIDs {
			a := s.Assertion(aid)
			if a == nil {
				continue
			}
			res, err := assert.Evaluate(a, tr, params)
			rr := RecordResult{RecordID: recordID, AssertionID: aid, Verdict: res.Verdict, Detail: res.Detail}
			if err != nil {
				rr.Verdict, rr.Detail = "error", err.Error()
			}
			out = append(out, rr)
		}
	}
	for _, e := range s.Evidence {
		if evidence.TraceBearing(s, e) {
			runOn(e.ID, e.TraceID, e.AssertionIDs)
		}
	}
	for _, g := range s.GameDays {
		if g.Result != nil && g.Result.TraceID != "" && g.Result.Provenance != model.ProvHandEntered {
			runOn(g.ID, g.Result.TraceID, g.AssertionIDs)
		}
	}
	return out
}

// deriveSelfTests runs each assertion's known-good and known-bad self-tests
// and keeps both verdicts, or "error" and the reason.
func deriveSelfTests(s *model.State, params map[string]float64) map[string][2]string {
	out := map[string][2]string{}
	for _, a := range s.Assertions {
		g, b, err := assert.SelfTest(a, params)
		if err != nil {
			g, b = "error", err.Error()
		}
		out[a.ID] = [2]string{g, b}
	}
	return out
}
