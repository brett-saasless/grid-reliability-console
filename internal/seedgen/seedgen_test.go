package seedgen

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"gridrc/fixtures"
	"gridrc/internal/bus"
	"gridrc/internal/workspace"
	"gridrc/specs"
)

// The committed fixture must equal a fresh generation: the generator is
// deterministic and the fixture is never hand-edited (Q1-ST-05).
func TestFixtureIsRegenerable(t *testing.T) {
	if testing.Short() {
		t.Skip("regenerates the full seed")
	}
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	b, err := bus.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Shutdown()
	bun, err := Build(context.Background(), sp, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(bun)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, fixtures.SeedV1) {
		t.Fatal("fixtures/seed/seed.v1.json is out of date or the generator is not deterministic; run make seed")
	}
}

// Seed integrity: references resolve, hard rules hold, every trace channel
// has a unit, every seeded number carries a source.
func TestSeedIntegrity(t *testing.T) {
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	bun, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		t.Fatal(err)
	}
	s := bun.State
	if err := workspace.Invariants(sp, s); err != nil {
		t.Fatal(err)
	}
	for _, b := range s.Buildings {
		for _, f := range []string{"itLoadMW", "mechLoadMW", "bessPowerMW", "bessDurationH"} {
			if b.Sources[f] == "" {
				t.Errorf("%s.%s has no source", b.ID, f)
			}
		}
	}
	for _, f := range s.Faults {
		if len(f.Params) > 0 && f.Sources["params"] == "" {
			t.Errorf("%s params have no source", f.ID)
		}
	}
	for _, a := range s.Assertions {
		if a.Source == "" {
			t.Errorf("%s has no source", a.ID)
		}
	}
	for _, x := range s.SLOs {
		for _, o := range x.Observed {
			if o.Source == "" {
				t.Errorf("%s %s has no source", x.ID, o.Window)
			}
		}
	}
	for _, tm := range s.Traces {
		if !tm.Fictional || tm.Source == "" {
			t.Errorf("trace %s must be labelled fictional with a source", tm.ID)
		}
		if bun.Traces[tm.ID] == nil {
			t.Errorf("trace %s has no samples", tm.ID)
		}
	}
	for k, p := range sp.Params {
		if _, ok := s.Head().Params[k]; !ok {
			t.Errorf("head lacks parameter %s", k)
		}
		if p.Source == "" || p.Unit == "" {
			t.Errorf("parameter %s lacks source or unit", k)
		}
	}
}
