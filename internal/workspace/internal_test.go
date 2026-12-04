package workspace

import (
	"context"
	"testing"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
)

// With every recompute slot taken, an edit is refused with "retry", not queued.
func TestRecomputeCapRefusesWhenFull(t *testing.T) {
	for i := 0; i < cap(recomputeSlots); i++ {
		recomputeSlots <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(recomputeSlots); i++ {
			<-recomputeSlots
		}
	}()
	_, err := acquireRecompute(context.Background())
	if r, ok := refusal.As(err); !ok || r.RuleID != refusal.RecomputeBusy {
		t.Fatalf("want %s, got %v", refusal.RecomputeBusy, err)
	}
}

// Audit entries carry their generation, and the trail is capped, dropping
// the oldest entries first.
func TestAuditStampsGenerationAndDropsOldest(t *testing.T) {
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
