package specs

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"gridrc/internal/refusal"
)

const okSLO = `service: "api-gateway"
name: "gateway-availability"
description: "Non-5xx responses"
objectivePercent: 99.9
windowDays: 30
indicator: {
	good: "a"
	total: "b"
}`

func ruleOf(t *testing.T, err error) string {
	t.Helper()
	r, ok := refusal.As(err)
	if !ok {
		t.Fatalf("expected a refusal, got %v", err)
	}
	return r.RuleID
}

// The compile runs in a child process, not in this one (D15).
func TestCompileSLORunsInChild(t *testing.T) {
	if os.Getenv(envChild) != "" {
		t.Fatal("test process must not be the validator child")
	}
	spec, err := CompileSLOWithin(context.Background(), okSLO, SaveBudget)
	if err != nil || spec.Name != "gateway-availability" {
		t.Fatalf("child compile: %+v %v", spec, err)
	}
}

func TestPrecheckRefusesImportsAttributesAndSize(t *testing.T) {
	cases := map[string]string{
		"R48.slo-import":    "import \"strings\"\n" + okSLO,
		"R48.slo-attribute": "x: _ @embed(file=\"/etc/passwd\")\n" + okSLO,
		"R48.slo-size":      okSLO + "\n// " + strings.Repeat("x", maxSourceBytes),
	}
	for want, src := range cases {
		_, err := CompileSLOWithin(context.Background(), src, SaveBudget)
		if got := ruleOf(t, err); got != want {
			t.Errorf("want %s, got %s", want, got)
		}
	}
	src := "@extern(embed)\n" + okSLO
	if _, err := CompileSLOWithin(context.Background(), src, SaveBudget); ruleOf(t, err) != "R48.slo-attribute" {
		t.Errorf("file-level @extern not refused: %v", err)
	}
}

// A compile past its budget is killed and refused with the budget's rule.
func TestCompileSLOBudgetKillsChild(t *testing.T) {
	_, err := CompileSLOWithin(context.Background(), okSLO, time.Millisecond)
	if got := ruleOf(t, err); got != "R60.validator-budget" {
		t.Fatalf("want R60.validator-budget, got %s", got)
	}
}

// With every slot taken, a save is refused "busy, retry", not queued (D17).
func TestCompileSLOAdmissionRefusesWhenBusy(t *testing.T) {
	for i := 0; i < validatorSlots; i++ {
		slots <- struct{}{}
	}
	defer func() {
		for i := 0; i < validatorSlots; i++ {
			<-slots
		}
	}()
	start := time.Now()
	_, err := CompileSLOWithin(context.Background(), okSLO, SaveBudget)
	if got := ruleOf(t, err); got != "R60.validator-busy" {
		t.Fatalf("want R60.validator-busy, got %s", got)
	}
	if d := time.Since(start); d > admissionWait+200*time.Millisecond {
		t.Fatalf("busy refusal took %s; it must not queue", d)
	}
}

// An unchanged SLO is answered from the cache without spawning a child, and
// an import past its shared budget is refused.
func TestCompileCacheAndImportBudget(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	src := okSLO + "\n// cache probe"
	if _, err := s.CompileSLO(src); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < validatorSlots; i++ {
		slots <- struct{}{}
	}
	_, err = s.CompileSLO(src) // all slots taken: only the cache can answer
	for i := 0; i < validatorSlots; i++ {
		<-slots
	}
	if err != nil {
		t.Fatalf("cached SLO spawned a child: %v", err)
	}
	_, err = s.CompileSLOUntil(okSLO+"\n// fresh", time.Now().Add(-time.Second))
	if got := ruleOf(t, err); got != "R60.import-cue-budget" {
		t.Fatalf("want R60.import-cue-budget, got %s", got)
	}
}
