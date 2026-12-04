package assert

import (
	"math/rand/v2"
	"testing"

	"gridrc/internal/model"
)

var testUnits = map[string]string{"trig": "bool", "resp": "MW"}

func mk(samples [][3]float64) *model.Trace {
	tr := model.NewTrace("t", testUnits)
	for _, s := range samples {
		tr.Append(int64(s[0]), map[string]float64{"trig": s[1], "resp": s[2]})
	}
	return tr
}

func as(delay, hold float64) *model.Assertion {
	return &model.Assertion{ID: "AS-T",
		Trigger:      model.Condition{Signal: "trig", Op: ">=", Value: 1},
		DelayBoundMs: delay,
		Response:     model.Condition{Signal: "resp", Op: "<=", Value: 0},
		HoldMs:       hold}
}

func TestBoundaries(t *testing.T) {
	// Trigger at 1000 ms; delay bound 100 ms; hold 500 ms.
	cases := []struct {
		name    string
		samples [][3]float64
		want    string
	}{
		{"answered exactly at the delay bound", [][3]float64{{0, 0, 5}, {1000, 1, 5}, {1100, 1, 0}, {1600, 1, 0}, {2000, 1, 0}}, Pass},
		{"answered 1 ms after the delay bound", [][3]float64{{0, 0, 5}, {1000, 1, 5}, {1101, 1, 0}, {2000, 1, 0}}, Fail},
		{"held exactly the hold duration", [][3]float64{{0, 0, 5}, {1000, 1, 0}, {1501, 1, 5}, {2000, 1, 5}}, Pass},
		{"violated exactly at the end of the hold", [][3]float64{{0, 0, 5}, {1000, 1, 0}, {1500, 1, 5}, {2000, 1, 5}}, Fail},
		{"never triggered", [][3]float64{{0, 0, 5}, {1000, 0, 5}}, NotTriggered},
		{"hold window runs past trace end", [][3]float64{{0, 0, 5}, {1000, 1, 0}, {1200, 1, 0}}, Inconclusive},
		{"second trigger fails", [][3]float64{{0, 0, 5}, {1000, 1, 0}, {1600, 0, 0}, {2000, 1, 5}, {3000, 1, 5}}, Fail},
		{"trigger already true at start is not an edge", [][3]float64{{0, 1, 5}, {5000, 1, 5}}, NotTriggered},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := Evaluate(as(100, 500), mk(c.samples), nil)
			if err != nil {
				t.Fatal(err)
			}
			if r.Verdict != c.want {
				t.Fatalf("got %s (%s), want %s", r.Verdict, r.Detail, c.want)
			}
		})
	}
}

func TestRefsAndMissingChannels(t *testing.T) {
	a := as(0, 100)
	a.Response = model.Condition{Signal: "resp", Op: ">=", ParamRef: "floor"}
	tr := mk([][3]float64{{0, 0, 0}, {10, 1, 60}, {500, 1, 60}})
	r, err := Evaluate(a, tr, map[string]float64{"floor": 50})
	if err != nil || r.Verdict != Pass {
		t.Fatalf("param ref: %v %v", r.Verdict, err)
	}
	if _, err := Evaluate(a, tr, map[string]float64{}); err == nil {
		t.Fatal("expected error for unknown parameter")
	}
	a.Response = model.Condition{Signal: "nope", Op: ">=", Value: 1}
	if _, err := Evaluate(a, tr, nil); err == nil {
		t.Fatal("expected error for missing channel")
	}
}

// Property: for random traces, the evaluator agrees with a brute-force
// millisecond-by-millisecond reference implementation.
func TestPropertyAgainstBruteForce(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for iter := 0; iter < 400; iter++ {
		var samples [][3]float64
		tms := 0.0
		for i := 0; i < 2+rng.IntN(12); i++ {
			samples = append(samples, [3]float64{tms, float64(rng.IntN(2)), float64(rng.IntN(2))})
			tms += float64(1 + rng.IntN(60))
		}
		tr := mk(samples)
		a := as(float64(rng.IntN(40)), float64(rng.IntN(60)))
		a.Response.Op = "<="
		got, err := Evaluate(a, tr, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := brute(a, tr)
		if got.Verdict != want {
			t.Fatalf("iter %d: got %s want %s; delay=%v hold=%v samples=%v", iter, got.Verdict, want, a.DelayBoundMs, a.HoldMs, samples)
		}
	}
}

func brute(a *model.Assertion, tr *model.Trace) string {
	val := func(ch string, ms int64) float64 { v, _ := tr.At(ch, ms); return v }
	end := tr.T[len(tr.T)-1]
	triggers, inconc := 0, false
	for i := 1; i < len(tr.T); i++ {
		if !(tr.Channels["trig"][i] >= 1 && tr.Channels["trig"][i-1] < 1) {
			continue
		}
		triggers++
		t0 := tr.T[i]
		ok, pending := false, false
		for t1 := t0; t1 <= t0+int64(a.DelayBoundMs); t1++ {
			holds := true
			for x := t1; x <= t1+int64(a.HoldMs) && x <= end; x++ {
				if !(val("resp", x) <= 0) {
					holds = false
					break
				}
			}
			if !holds {
				continue
			}
			if end < t1+int64(a.HoldMs) {
				pending = true
				continue
			}
			ok = true
			break
		}
		if ok {
			continue
		}
		if pending {
			inconc = true
			continue
		}
		return Fail
	}
	if triggers == 0 {
		return NotTriggered
	}
	if inconc {
		return Inconclusive
	}
	return Pass
}

func TestSelfTests(t *testing.T) {
	a := as(100, 500)
	g, b, err := SelfTest(a, nil)
	if err != nil || g != Pass || b != Fail {
		t.Fatalf("self-test good=%s bad=%s err=%v", g, b, err)
	}
	// Trigger and response on the same signal cannot both be synthesised.
	bad := as(100, 500)
	bad.Response.Signal = "trig"
	g, b, err = SelfTest(bad, nil)
	if err == nil && g == Pass && b == Fail {
		t.Fatal("expected a malformed assertion to fail its self-test")
	}
}

// A response that starts holding and breaks later is reported where it broke.
func TestFirstViolationIsWhereTheHoldBroke(t *testing.T) {
	tr := model.NewTrace("t", map[string]string{"dr_active": "bool", "x": "MW"})
	for _, s := range []struct {
		t     int64
		dr, x float64
	}{{0, 0, 5}, {1000, 1, 5}, {2000, 1, 0}, {60000, 1, 0}, {77000, 1, 9}, {90000, 1, 0}, {200000, 0, 0}} {
		tr.Append(s.t, map[string]float64{"dr_active": s.dr, "x": s.x})
	}
	a := &model.Assertion{ID: "A", Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1}, DelayBoundMs: 5000,
		Response: model.Condition{Signal: "x", Op: "<=", Value: 0}, HoldMs: 100000}
	r, err := Evaluate(a, tr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Verdict != Fail || r.FirstViolationMs != 77000 {
		t.Fatalf("got %s at %d ms, want fail at 77000 ms where the hold broke", r.Verdict, r.FirstViolationMs)
	}
	a.DelayBoundMs = 500 // the response never starts within the bound
	if r, _ := Evaluate(a, tr, nil); r.Verdict != Fail || r.FirstViolationMs != 1500 {
		t.Fatalf("got %s at %d ms, want fail at the 1500 ms deadline", r.Verdict, r.FirstViolationMs)
	}
}
