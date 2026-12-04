// Package assert evaluates temporal hazard assertions against traces, never a
// live stream. Every assertion has one shape:
//
//	whenever TRIGGER becomes true at t0, there is a t1 in [t0, t0+delay]
//	such that RESPONSE holds at every instant of [t1, t1+hold].
//
// Traces use sample-and-hold semantics, so "holds at every instant" means the
// response is true at the sample in force at t1 and at every sample in
// (t1, t1+hold]. A window that runs past the end of the trace without a
// violation is inconclusive, never a pass.
package assert

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"gridrc/internal/model"
)

// Verdicts.
const (
	Pass         = "pass"
	Fail         = "fail"
	NotTriggered = "not-triggered"
	Inconclusive = "inconclusive"
)

// Result is the outcome of one assertion on one trace.
type Result struct {
	AssertionID      string `json:"assertionId"`
	Verdict          string `json:"verdict"`
	Triggers         int    `json:"triggers"`
	FirstViolationMs int64  `json:"firstViolationMs,omitempty"`
	Detail           string `json:"detail"`
}

// DelayBound resolves an assertion's delay bound in ms.
func DelayBound(a *model.Assertion, params map[string]float64) float64 {
	if a.DelayParamRef != "" {
		if v, ok := params[a.DelayParamRef]; ok {
			return v
		}
	}
	return a.DelayBoundMs
}

// factor is the scale applied to a referenced signal; zero means unscaled.
func factor(c model.Condition) float64 {
	if c.Factor == 0 {
		return 1
	}
	return c.Factor
}

// rhs is the right-hand side of condition c at sample i.
func rhs(c model.Condition, tr *model.Trace, i int, params map[string]float64) (float64, error) {
	switch {
	case c.SignalRef != "":
		ch, ok := tr.Channels[c.SignalRef]
		if !ok {
			return 0, fmt.Errorf("trace has no channel %q", c.SignalRef)
		}
		return factor(c)*ch[i] + c.Offset, nil
	case c.ParamRef != "":
		v, ok := params[c.ParamRef]
		if !ok {
			return 0, fmt.Errorf("unknown parameter %q", c.ParamRef)
		}
		return v + c.Offset, nil
	default:
		return c.Value + c.Offset, nil
	}
}

// comparator returns the comparison for op, or false for an unknown op.
func comparator(op string) (func(a, b float64) bool, bool) {
	switch op {
	case "<=":
		return func(a, b float64) bool { return a <= b }, true
	case ">=":
		return func(a, b float64) bool { return a >= b }, true
	case "<":
		return func(a, b float64) bool { return a < b }, true
	case ">":
		return func(a, b float64) bool { return a > b }, true
	}
	return nil, false
}

// truth evaluates condition c at every sample of tr.
func truth(c model.Condition, tr *model.Trace, params map[string]float64) ([]bool, error) {
	ch, ok := tr.Channels[c.Signal]
	if !ok {
		return nil, fmt.Errorf("trace has no channel %q", c.Signal)
	}
	cmp, ok := comparator(c.Op)
	if !ok {
		return nil, fmt.Errorf("unknown comparison %q", c.Op)
	}
	out := make([]bool, len(tr.T))
	for i := range out {
		r, err := rhs(c, tr, i, params)
		if err != nil {
			return nil, err
		}
		out[i] = cmp(ch[i], r)
	}
	return out, nil
}

// Evaluate runs one assertion over one trace.
func Evaluate(a *model.Assertion, tr *model.Trace, params map[string]float64) (Result, error) {
	res := Result{AssertionID: a.ID}
	n := tr.Len()
	if n == 0 {
		res.Verdict = NotTriggered
		res.Detail = "empty trace"
		return res, nil
	}
	trig, err := truth(a.Trigger, tr, params)
	if err != nil {
		return res, fmt.Errorf("assertion %s trigger: %w", a.ID, err)
	}
	resp, err := truth(a.Response, tr, params)
	if err != nil {
		return res, fmt.Errorf("assertion %s response: %w", a.ID, err)
	}
	// falseCount[i] = number of false response samples in [0, i).
	falseCount := make([]int, n+1)
	for i, ok := range resp {
		falseCount[i+1] = falseCount[i]
		if !ok {
			falseCount[i+1]++
		}
	}
	delay := int64(math.Round(DelayBound(a, params)))
	hold := int64(math.Round(a.HoldMs))
	end := tr.T[n-1]
	inconclusive := false
	for i := 1; i < n; i++ {
		if !(trig[i] && !trig[i-1]) {
			continue
		}
		res.Triggers++
		t0 := tr.T[i]
		deadline := t0 + delay
		ok, pending := false, false
		firstTrue := -1 // first sample in the window where the response held
		for j := i; j < n && tr.T[j] <= deadline; j++ {
			if !resp[j] {
				continue
			}
			if firstTrue < 0 {
				firstTrue = j
			}
			t1 := tr.T[j]
			// last index with T <= t1+hold
			m := sort.Search(n, func(k int) bool { return tr.T[k] > t1+hold }) - 1
			if falseCount[m+1]-falseCount[j] != 0 {
				continue
			}
			if end < t1+hold {
				pending = true
				continue
			}
			ok = true
			break
		}
		if ok {
			continue
		}
		if pending || deadline > end {
			// the answer could still arrive after the trace ends
			inconclusive = true
			continue
		}
		res.Verdict = Fail
		res.FirstViolationMs = firstMiss(resp, tr.T, firstTrue, deadline)
		res.Detail = fmt.Sprintf("triggered at %d ms; response did not hold for %d ms starting within %d ms", t0, hold, delay)
		return res, nil
	}
	switch {
	case res.Triggers == 0:
		res.Verdict = NotTriggered
		res.Detail = "trigger never became true"
	case inconclusive:
		res.Verdict = Inconclusive
		res.Detail = "hold window runs past the end of the trace"
	default:
		res.Verdict = Pass
		res.Detail = fmt.Sprintf("%d trigger(s), all answered within %d ms and held %d ms", res.Triggers, delay, hold)
	}
	return res, nil
}

// satViol returns a value that satisfies "x op v" and one that violates it,
// 10 % of |v| (at least 1) either side of the threshold.
func satViol(op string, v float64) (sat, viol float64) {
	d := math.Max(1, math.Abs(v)*0.1)
	switch op {
	case ">=", ">":
		return v + d, v - d
	default:
		return v - d, v + d
	}
}

// SelfTraces synthesises the known-good and known-bad traces for an
// assertion. The good trace answers the trigger halfway through
// the delay bound and holds past the hold time; the bad trace never answers.
func SelfTraces(a *model.Assertion, params map[string]float64) (good, bad *model.Trace) {
	const refLevel = 100.0
	delay := int64(math.Round(DelayBound(a, params)))
	hold := int64(math.Round(a.HoldMs))
	chanUnits := map[string]string{a.Trigger.Signal: "synthetic", a.Response.Signal: "synthetic"}
	for _, c := range []model.Condition{a.Trigger, a.Response} {
		if c.SignalRef != "" {
			chanUnits[c.SignalRef] = "synthetic"
		}
	}
	// rv is the condition's threshold with every referenced signal held at refLevel.
	rv := func(c model.Condition) float64 {
		switch {
		case c.SignalRef != "":
			return factor(c)*refLevel + c.Offset
		case c.ParamRef != "":
			return params[c.ParamRef] + c.Offset
		}
		return c.Value + c.Offset
	}
	tSat, tViol := satViol(a.Trigger.Op, rv(a.Trigger))
	rSat, rViol := satViol(a.Response.Op, rv(a.Response))
	build := func(id string, answer bool) *model.Trace {
		tr := model.NewTrace(id, chanUnits)
		t0 := int64(1000)
		tAns := t0 + delay/2
		tEnd := t0 + delay + hold + 1000
		times := []int64{0, t0, tAns, tEnd}
		slices.Sort(times)
		last := int64(-1)
		for _, ms := range times {
			if ms == last {
				continue
			}
			last = ms
			vals := map[string]float64{}
			for ch := range chanUnits {
				vals[ch] = refLevel
			}
			vals[a.Trigger.Signal] = tViol
			if ms >= t0 {
				vals[a.Trigger.Signal] = tSat
			}
			r := rViol
			if answer && ms >= tAns {
				r = rSat
			}
			vals[a.Response.Signal] = r
			tr.Append(ms, vals)
		}
		return tr
	}
	return build(a.ID+"-known-good", true), build(a.ID+"-known-bad", false)
}

// SelfTest runs the known-good and known-bad self-tests. An assertion whose
// good trace does not pass or whose bad trace does not fail is malformed.
func SelfTest(a *model.Assertion, params map[string]float64) (goodVerdict, badVerdict string, err error) {
	good, bad := SelfTraces(a, params)
	g, err := Evaluate(a, good, params)
	if err != nil {
		return "", "", err
	}
	b, err := Evaluate(a, bad, params)
	if err != nil {
		return "", "", err
	}
	return g.Verdict, b.Verdict, nil
}

// firstMiss is when the response first missed its bound: the first false
// sample after it started holding, or the deadline when it never started
// within the delay bound. A long hold that breaks late (a battery reaching
// its reserve 77 minutes into an event) is reported where it broke, not at
// the start of the window.
func firstMiss(resp []bool, t []int64, firstTrue int, deadline int64) int64 {
	if firstTrue < 0 {
		return deadline
	}
	for k := firstTrue + 1; k < len(resp); k++ {
		if !resp[k] {
			return t[k]
		}
	}
	return deadline
}
