package specs

import (
	"context"
	"os"
	"runtime"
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

func ruleOf(t *testing.T, err error) refusal.Code {
	t.Helper()
	r, ok := refusal.As(err)
	if !ok {
		t.Fatalf("expected a refusal, got %v", err)
	}
	return r.RuleID
}

// The compile runs in a child process, not in this one.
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
	cases := map[refusal.Code]string{
		refusal.SpecImport:    "import \"strings\"\n" + okSLO,
		refusal.SpecAttribute: "x: _ @embed(file=\"/etc/passwd\")\n" + okSLO,
		refusal.SpecTooLong:   okSLO + "\n// " + strings.Repeat("x", maxSourceBytes),
	}
	for want, src := range cases {
		_, err := CompileSLOWithin(context.Background(), src, SaveBudget)
		if got := ruleOf(t, err); got != want {
			t.Errorf("want %s, got %s", want, got)
		}
	}
	src := "@extern(embed)\n" + okSLO
	if _, err := CompileSLOWithin(context.Background(), src, SaveBudget); ruleOf(t, err) != refusal.SpecAttribute {
		t.Errorf("file-level @extern not refused: %v", err)
	}
}

// A compile past its budget is killed and refused with the budget's rule.
func TestCompileSLOBudgetKillsChild(t *testing.T) {
	_, err := CompileSLOWithin(context.Background(), okSLO, time.Millisecond)
	if got := ruleOf(t, err); got != refusal.ValidatorTimeout {
		t.Fatalf("want %s, got %s", refusal.ValidatorTimeout, got)
	}
}

// With every slot taken, a save is refused "busy, retry", not queued.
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
	if got := ruleOf(t, err); got != refusal.ValidatorBusy {
		t.Fatalf("want %s, got %s", refusal.ValidatorBusy, got)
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
	if got := ruleOf(t, err); got != refusal.ValidatorImportBudget {
		t.Fatalf("want %s, got %s", refusal.ValidatorImportBudget, got)
	}
}

// memoryBomb is a valid-looking SLO whose description forces CUE to build
// over a million structs, far past the child's memory cap.
const memoryBomb = `_d: [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
_b: [for a in _d for b in _d for c in _d for d in _d for e in _d {x: "padding-padding-padding"}]
service: "api-gateway"
name: "gateway-availability"
description: "\(len(_b))"
objectivePercent: 99.9
windowDays: 30
indicator: {
	good: "a"
	total: "b"
}`

// On Linux the child's RLIMIT_DATA stops a compile that would eat the
// server's memory, and the save is refused with the limit's rule. A
// race-detector build skips the cap (see limitChild), so this test runs in
// the normal-build CI step.
func TestValidatorMemoryCap(t *testing.T) {
	if runtime.GOOS != "linux" || raceDetector {
		t.Skip("RLIMIT_DATA is enforced only on Linux, in a normal build")
	}
	_, err := CompileSLOWithin(context.Background(), memoryBomb, SaveBudget)
	if got := ruleOf(t, err); got != refusal.ValidatorLimit {
		t.Fatalf("want %s, got %s (%v)", refusal.ValidatorLimit, got, err)
	}
}
