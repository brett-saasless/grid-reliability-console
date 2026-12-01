package workspace

import (
	"context"
	"testing"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
)

// D12: with every recompute slot taken, an edit is refused "retry", not queued.
func TestRecomputeCapRefuses(t *testing.T) {
	for i := 0; i < cap(recomputeSlots); i++ {
		recomputeSlots <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(recomputeSlots); i++ {
			<-recomputeSlots
		}
	}()
	_, err := acquireRecompute(context.Background())
	if r, ok := refusal.As(err); !ok || r.RuleID != "R61.recompute-busy" {
		t.Fatalf("want R61.recompute-busy, got %v", err)
	}
}

// C12: entries carry their generation, and the trail is capped.
func TestAuditGenerationAndCap(t *testing.T) {
	s := &model.State{}
	s.Meta.Generation = 2
	for i := 0; i < model.MaxAuditEntries+3; i++ {
		audit(s, int64(i), nil, "edit", "H-1", "")
	}
	if len(s.Audit) != model.MaxAuditEntries || s.Meta.AuditTrimmed != 3 {
		t.Fatalf("cap: %d entries, %d trimmed", len(s.Audit), s.Meta.AuditTrimmed)
	}
	if s.Audit[0].AtMs != 3 || s.Audit[len(s.Audit)-1].Generation != 2 {
		t.Fatalf("kept the wrong entries or lost the generation: first at %d, gen %d", s.Audit[0].AtMs, s.Audit[len(s.Audit)-1].Generation)
	}
}
