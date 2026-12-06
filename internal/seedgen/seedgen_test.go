package seedgen

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"gridrc/fixtures"
	"gridrc/internal/bus"
	"gridrc/internal/model"
	"gridrc/internal/workspace"
	"gridrc/specs"
)

// The committed fixture must equal a fresh generation: the generator is
// deterministic and the fixture is never hand-edited.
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

// TestSeedFacts pins the facts both apps share: battery, splits, energize
// dates and the estate (SITE-4, B-5).
func TestSeedFacts(t *testing.T) {
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	bun, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		t.Fatal(err)
	}
	s := bun.State
	bld := func(id string) *model.Building {
		for _, b := range s.Buildings {
			if b.ID == id {
				return b
			}
		}
		t.Fatalf("building %s missing", id)
		return nil
	}
	for _, id := range []string{"B-1", "B-2", "B-3"} {
		b := bld(id)
		if b.BESSPowerMW != 70 || b.BESSDurationH != 4 || b.ITLoadMW != 50 || b.MechLoadMW != 20 {
			t.Errorf("%s: battery/load = %v MW x %v h, IT %v, mech %v", id, b.BESSPowerMW, b.BESSDurationH, b.ITLoadMW, b.MechLoadMW)
		}
	}
	if f := bld("B-1").FlexLoadPercent; f == nil || *f != 60 {
		t.Errorf("B-1 flex = %v, want 60", f)
	}
	if f := bld("B-2").FlexLoadPercent; f == nil || *f != 20 {
		t.Errorf("B-2 flex = %v, want 20", f)
	}
	if e := bld("B-1").EnergizeAtMs; e != 1814428800000 {
		t.Errorf("B-1 energize = %d", e)
	}
	if e := bld("B-2").EnergizeAtMs; e != 1822374000000 {
		t.Errorf("B-2 energize = %d", e)
	}
	if b := bld("B-3"); b.EnergizeAtMs != 0 || b.Customer != "unassigned" {
		t.Errorf("B-3 energize %d customer %q", b.EnergizeAtMs, b.Customer)
	}
	var site4 *model.Site
	for _, x := range s.Sites {
		if x.ID == "SITE-4" {
			site4 = x
		}
	}
	if site4 == nil || site4.Name != "Sallow Ridge campus" || site4.Utility != "Brackwater Public Power (fictional)" {
		t.Errorf("SITE-4 = %+v", site4)
	}
	b5 := bld("B-5")
	if b5.SiteID != "SITE-1" || b5.Name != "Larch Hollow DH3" || b5.ITLoadMW != 50 || b5.MechLoadMW != 20 ||
		b5.BESSPowerMW != 70 || b5.BESSDurationH != 4 || b5.EnergizeAtMs != 1835510400000 ||
		b5.Customer != "Pell Inference and Kestrel Bank (fictional tenants)" || b5.FlexLoadPercent == nil || *b5.FlexLoadPercent != 0 {
		t.Errorf("B-5 = %+v", b5)
	}
	// B-4 mirrors the shared snapshot's lab rig.
	raw, err := os.ReadFile("../../pm/public/data/sre-snapshot.json")
	if os.IsNotExist(err) {
		t.Skip("pm/ not present")
	}
	if err != nil {
		t.Fatal(err)
	}
	var snap struct {
		State struct {
			Buildings []model.Building `json:"buildings"`
		} `json:"state"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	var sb4 *model.Building
	for i := range snap.State.Buildings {
		if snap.State.Buildings[i].ID == "B-4" {
			sb4 = &snap.State.Buildings[i]
		}
	}
	b4 := bld("B-4")
	if sb4 == nil || b4.ITLoadMW != sb4.ITLoadMW || b4.MechLoadMW != sb4.MechLoadMW || b4.BESSPowerMW != sb4.BESSPowerMW || b4.BESSDurationH != sb4.BESSDurationH {
		t.Errorf("B-4 %+v does not match snapshot %+v", b4, sb4)
	}
	if !strings.Contains(b4.Sources["bessPowerMW"], "emulates a 70 MW building") {
		t.Errorf("B-4 bessPowerMW source = %q", b4.Sources["bessPowerMW"])
	}
	for k, want := range map[string]float64{"bess.ratedPowerMW": 70, "building.flexLoadPercent": 60, "safety.socReserveFloorPercent": 20} {
		if got := sp.Params[k].Default; got != want {
			t.Errorf("%s default = %v, want %v", k, got, want)
		}
	}
}

// TestSeedSingleFacility pins the Wrenmoor Quay facility (SITE-5, B-6) and the
// Larch Hollow DH3 resize (B-5 to 50/20/70 x 4 h with 48 MW contracted).
func TestSeedSingleFacility(t *testing.T) {
	bun, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		t.Fatal(err)
	}
	s := bun.State
	var site5 *model.Site
	for _, x := range s.Sites {
		if x.ID == "SITE-5" {
			site5 = x
		}
	}
	if site5 == nil || site5.Name != "Wrenmoor Quay facility" || site5.Utility != "Harrow Bay Municipal Light (fictional)" || site5.Status != "commissioning" {
		t.Fatalf("SITE-5 = %+v", site5)
	}
	var b6, b5 *model.Building
	for _, b := range s.Buildings {
		switch b.ID {
		case "B-6":
			b6 = b
		case "B-5":
			b5 = b
		}
		if b.ID != "B-5" && b.ContractedITMW != nil {
			t.Errorf("%s ContractedITMW = %v, want nil", b.ID, *b.ContractedITMW)
		}
	}
	if b6 == nil {
		t.Fatal("B-6 missing")
	}
	if b6.SiteID != "SITE-5" || b6.Name != "Wrenmoor Quay" || b6.ITLoadMW != 50 || b6.MechLoadMW != 20 ||
		b6.BESSPowerMW != 70 || b6.BESSDurationH != 4 || b6.Status != "commissioning" ||
		b6.EnergizeAtMs != 1827648000000 || b6.Customer != "Quillon Markets (fictional tenant)" {
		t.Errorf("B-6 = %+v", b6)
	}
	if b6.FlexLoadPercent == nil || math.Abs(*b6.FlexLoadPercent-600.0/46) > 1e-9 {
		t.Errorf("B-6 flex = %v, want 600/46", b6.FlexLoadPercent)
	}
	if b5 == nil || b5.ITLoadMW != 50 || b5.MechLoadMW != 20 || b5.BESSPowerMW != 70 || b5.BESSDurationH != 4 {
		t.Fatalf("B-5 = %+v", b5)
	}
	if b5.ContractedITMW == nil || *b5.ContractedITMW != 48 {
		t.Errorf("B-5 ContractedITMW = %v, want 48", b5.ContractedITMW)
	}
}

func TestSeedOpportunistic(t *testing.T) {
	bun, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		t.Fatal(err)
	}
	s := bun.State
	for _, b := range s.Buildings {
		want := map[string]float64{"B-5": 6, "B-6": 4}[b.ID]
		switch b.ID {
		case "B-5", "B-6":
			if b.OpportunisticLoadMW == nil || *b.OpportunisticLoadMW != want {
				t.Errorf("%s OpportunisticLoadMW = %v, want %v", b.ID, b.OpportunisticLoadMW, want)
			}
		default:
			if b.OpportunisticLoadMW != nil {
				t.Errorf("%s OpportunisticLoadMW = %v, want nil", b.ID, *b.OpportunisticLoadMW)
			}
		}
	}
	var uca *model.UCA
	for _, u := range s.UCAs {
		if u.ID == "UCA-13" {
			uca = u
		}
	}
	if uca == nil || uca.ControlActionID != "CA-8" || uca.Type != "not-provided" ||
		uca.Text != "EMS does not cap opportunistic load first, so the battery discharges while opportunistic load still runs" ||
		uca.Context != "flexibility request starting" || !reflect.DeepEqual(uca.HazardIDs, []string{"H-1", "H-2"}) {
		t.Errorf("UCA-13 = %+v", uca)
	}
	var found bool
	for _, l := range s.LossScenarios {
		if l.ID == "LS-19" {
			found = true
			if l.UCAID != "UCA-13" || l.Text != "Opportunistic load keeps running at request start; the battery carries it and reaches its reserve sooner" {
				t.Errorf("LS-19 = %+v", l)
			}
		}
	}
	if !found {
		t.Error("LS-19 missing")
	}
}

func TestSeedTariff(t *testing.T) {
	bun, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range bun.State.Sites {
		want := ""
		if s.ID == "SITE-2" {
			want = "Tessel River Large Load Service (fictional)"
		}
		if s.LargeLoadTariff != want {
			t.Errorf("%s LargeLoadTariff = %q, want %q", s.ID, s.LargeLoadTariff, want)
		}
	}
}
