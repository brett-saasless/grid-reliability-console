package seedgen

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"strings"
	"testing"

	"gridrc/internal/model"
	"gridrc/specs"
)

// The console seed and the Plant Desk snapshot describe the same estate. This
// pins the facts the two apps share so they cannot drift apart.
func TestSeedAgreesWithPlantDeskSnapshot(t *testing.T) {
	const path = "../../pm/public/data/sre-snapshot.json"
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip("pm/public/data/sre-snapshot.json is absent (public mirror)")
	}
	if err != nil {
		t.Fatal(err)
	}
	var snap struct {
		State struct {
			Sites []struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				Utility string `json:"utility"`
			} `json:"sites"`
			Buildings []struct {
				ID            string  `json:"id"`
				ITLoadMW      float64 `json:"itLoadMW"`
				MechLoadMW    float64 `json:"mechLoadMW"`
				BESSPowerMW   float64 `json:"bessPowerMW"`
				BESSDurationH float64 `json:"bessDurationH"`
				EnergizeAtMs  *int64  `json:"energizeAtMs"`
			} `json:"buildings"`
			PlanDesk struct {
				Sites map[string]struct {
					LargeLoadTariff *struct {
						Name string `json:"name"`
					} `json:"largeLoadTariff"`
				} `json:"sites"`
				Tenancies []struct {
					BuildingID string `json:"buildingId"`
					Load       struct {
						FirmMW float64 `json:"firmMW"`
						FlexMW float64 `json:"flexMW"`
					} `json:"load"`
					OpportunisticMW float64 `json:"opportunisticMW"`
				} `json:"tenancies"`
			} `json:"planDesk"`
		} `json:"state"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, _ := base(sp)

	// Set equality.
	var seedS, snapS, seedB, snapB []string
	for _, s := range st.Sites {
		seedS = append(seedS, s.ID)
	}
	for _, s := range snap.State.Sites {
		snapS = append(snapS, s.ID)
	}
	for _, b := range st.Buildings {
		seedB = append(seedB, b.ID)
	}
	for _, b := range snap.State.Buildings {
		snapB = append(snapB, b.ID)
	}
	for _, l := range [][]string{seedS, snapS, seedB, snapB} {
		sort.Strings(l)
	}
	if !equal(seedS, snapS) {
		t.Errorf("site IDs differ: seed %v, snapshot %v", seedS, snapS)
	}
	if !equal(seedB, snapB) {
		t.Errorf("building IDs differ: seed %v, snapshot %v", seedB, snapB)
	}

	for _, ss := range snap.State.Sites {
		for _, s := range st.Sites {
			if s.ID == ss.ID {
				if s.Name != ss.Name {
					t.Errorf("%s name: seed %q, snapshot %q", s.ID, s.Name, ss.Name)
				}
				if s.Utility != ss.Utility {
					t.Errorf("%s utility: seed %q, snapshot %q", s.ID, s.Utility, ss.Utility)
				}
			}
		}
	}
	for _, sb := range snap.State.Buildings {
		for _, b := range st.Buildings {
			if b.ID != sb.ID {
				continue
			}
			var snapEnergize int64
			if sb.EnergizeAtMs != nil {
				snapEnergize = *sb.EnergizeAtMs
			}
			chk := func(field string, seed, snapV float64) {
				if seed != snapV {
					t.Errorf("%s %s: seed %v, snapshot %v", b.ID, field, seed, snapV)
				}
			}
			chk("ITLoadMW", b.ITLoadMW, sb.ITLoadMW)
			chk("MechLoadMW", b.MechLoadMW, sb.MechLoadMW)
			chk("BESSPowerMW", b.BESSPowerMW, sb.BESSPowerMW)
			chk("BESSDurationH", b.BESSDurationH, sb.BESSDurationH)
			chk("EnergizeAtMs", float64(b.EnergizeAtMs), float64(snapEnergize))
		}
	}
	// Flexible share from the tenancies for B-1, B-2 and B-6.
	for _, id := range []string{"B-1", "B-2", "B-6"} {
		var firm, flex float64
		for _, tn := range snap.State.PlanDesk.Tenancies {
			if tn.BuildingID == id {
				firm += tn.Load.FirmMW
				flex += tn.Load.FlexMW
			}
		}
		if firm+flex == 0 {
			t.Fatalf("%s has no tenancies in the snapshot", id)
		}
		want := 100 * flex / (firm + flex)
		for _, b := range st.Buildings {
			if b.ID == id {
				if b.FlexLoadPercent == nil || math.Abs(*b.FlexLoadPercent-want) > 1e-9 {
					t.Errorf("%s FlexLoadPercent: seed %v, snapshot tenancies give %v", id, b.FlexLoadPercent, want)
				}
			}
		}
	}

	// Opportunistic and contracted IT per building, from the tenancies.
	near := func(a, b float64) bool { return math.Abs(a-b) <= 1e-9 }
	for _, b := range st.Buildings {
		var opp, sold float64
		n := 0
		for _, tn := range snap.State.PlanDesk.Tenancies {
			if tn.BuildingID == b.ID {
				opp += tn.OpportunisticMW
				sold += tn.Load.FirmMW + tn.Load.FlexMW + tn.OpportunisticMW
				n++
			}
		}
		if !near(b.OpportunisticMW(), opp) {
			t.Errorf("%s OpportunisticMW: seed %v, snapshot tenancies %v", b.ID, b.OpportunisticMW(), opp)
		}
		// Buildings with no tenancies (B-3 unassigned, B-4 lab) have nothing sold to compare.
		if n == 0 {
			continue
		}
		contracted := b.ITLoadMW
		if b.ContractedITMW != nil {
			contracted = *b.ContractedITMW
		}
		if !near(contracted, sold) {
			t.Errorf("%s ContractedITMW: seed %v, snapshot tenancies sell %v", b.ID, contracted, sold)
		}
	}

	// SITE-2's large-load tariff.
	var seedTariff string
	for _, s := range st.Sites {
		if s.ID == "SITE-2" {
			seedTariff = s.LargeLoadTariff
		}
	}
	snapSite, ok := snap.State.PlanDesk.Sites["SITE-2"]
	if !ok || snapSite.LargeLoadTariff == nil {
		t.Fatal("snapshot SITE-2 has no largeLoadTariff")
	}
	if seedTariff == "" || seedTariff != snapSite.LargeLoadTariff.Name {
		t.Errorf("SITE-2 LargeLoadTariff: seed %q, snapshot %q", seedTariff, snapSite.LargeLoadTariff.Name)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// repoRoot is the repository root, seen from this package's directory.
const repoRoot = "../../"

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// TestSharedFactsAgree pins the shared-facts file, its two generated copies and
// the seed, the specs and the Plant Desk snapshot to each other. Every failure
// names the fact id.
func TestSharedFactsAgree(t *testing.T) {
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, _ := base(sp)
	want, err := SharedFactsFiles(st)
	if err != nil {
		t.Fatal(err)
	}

	// (a) The files on disk are what the generator writes, byte for byte.
	havePM := isDir(repoRoot + "pm")
	for path, w := range want {
		if !havePM && path == "pm/src/data/sharedFacts.gen.ts" {
			continue
		}
		got, err := os.ReadFile(repoRoot + path)
		if err != nil {
			t.Errorf("%s: %v (run make seed)", path, err)
			continue
		}
		if string(got) != string(w) {
			t.Errorf("%s differs from the generator output (run make seed)", path)
		}
	}

	raw, err := os.ReadFile(repoRoot + "testdata/shared-facts.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Facts []SharedFact `json:"facts"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	facts := map[string]SharedFact{}
	for _, f := range file.Facts {
		facts[f.ID] = f
	}
	num := func(id string) float64 {
		f, ok := facts[id]
		if !ok {
			t.Errorf("%s: missing from the shared-facts file", id)
			return math.NaN()
		}
		v, ok := f.Value.(float64)
		if !ok {
			t.Errorf("%s: value %v is not a number", id, f.Value)
			return math.NaN()
		}
		return v
	}
	str := func(id string) string {
		f, ok := facts[id]
		if !ok {
			t.Errorf("%s: missing from the shared-facts file", id)
			return ""
		}
		v, _ := f.Value.(string)
		return v
	}
	eq := func(id string, got, want float64) {
		if got != want {
			t.Errorf("%s: file %v, expected %v", id, got, want)
		}
	}

	// (b) Seed sites, buildings and batteries.
	for _, s := range st.Sites {
		if g := str("site." + s.ID + ".name"); g != s.Name {
			t.Errorf("site.%s.name: file %q, seed %q", s.ID, g, s.Name)
		}
	}
	for _, b := range st.Buildings {
		eq("building."+b.ID+".itMW", num("building."+b.ID+".itMW"), b.ITLoadMW)
		eq("building."+b.ID+".mechMW", num("building."+b.ID+".mechMW"), b.MechLoadMW)
		eq("building."+b.ID+".feedMW", num("building."+b.ID+".feedMW"), b.ITLoadMW+b.MechLoadMW)
		eq("battery."+b.ID+".mw", num("battery."+b.ID+".mw"), b.BESSPowerMW)
		eq("battery."+b.ID+".mwh", num("battery."+b.ID+".mwh"), b.BESSPowerMW*b.BESSDurationH)
		wantSrc := "sourced"
		if b.Status == "lab" {
			wantSrc = "assumed"
		}
		if g := facts["building."+b.ID+".itMW"].Source; g != wantSrc {
			t.Errorf("building.%s.itMW: source %q, expected %q", b.ID, g, wantSrc)
		}
	}

	// (c) Reserve, from the safety-rule default.
	reserve := sp.Params["safety.socReserveFloorPercent"]
	eq("battery.reservePct", num("battery.reservePct"), reserve.Default)
	if !strings.Contains(reserve.Source, "Assumption") {
		t.Errorf("battery.reservePct: param source %q does not say Assumption", reserve.Source)
	}
	// (d) Response deadline.
	curtail := sp.Params["safety.drCurtailWithinMs"]
	eq("request.responseWithinS", num("request.responseWithinS"), curtail.Default/1000)
	if !strings.HasPrefix(curtail.Source, "Public reporting") {
		t.Errorf("request.responseWithinS: param source %q does not start Public reporting", curtail.Source)
	}
	// (e) Longest request, from the seed's experiments.
	var maxDR float64
	for _, e := range st.Experiments {
		maxDR = math.Max(maxDR, e.Scenario.DRDurationS)
	}
	eq("request.maxDurationMin", num("request.maxDurationMin")*60, maxDR)
	// (f) Tariff.
	var site2 *model.Site
	for _, s := range st.Sites {
		if s.ID == "SITE-2" {
			site2 = s
		}
	}
	if site2 == nil {
		t.Fatal("seed has no SITE-2")
	}
	if g := str("tariff.SITE-2.name"); g != site2.LargeLoadTariff {
		t.Errorf("tariff.SITE-2.name: file %q, seed %q", g, site2.LargeLoadTariff)
	}
	if !strings.Contains(site2.Sources["largeLoadTariff"], "ssumed") {
		t.Errorf("tariff.SITE-2.name: seed source %q does not say assumed", site2.Sources["largeLoadTariff"])
	}

	// (g) The Plant Desk snapshot.
	if !havePM {
		return
	}
	snapRaw, err := os.ReadFile(repoRoot + "pm/public/data/sre-snapshot.json")
	if err != nil {
		t.Errorf("pm snapshot: %v", err)
		return
	}
	var snap struct {
		State struct {
			Sites []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"sites"`
			Buildings []struct {
				ID            string  `json:"id"`
				ITLoadMW      float64 `json:"itLoadMW"`
				MechLoadMW    float64 `json:"mechLoadMW"`
				BESSPowerMW   float64 `json:"bessPowerMW"`
				BESSDurationH float64 `json:"bessDurationH"`
			} `json:"buildings"`
			PlanDesk struct {
				Sites map[string]struct {
					LargeLoadTariff *struct {
						Name                string  `json:"name"`
						ThresholdMW         float64 `json:"thresholdMW"`
						MinDemandPct        float64 `json:"minDemandPct"`
						TermYears           float64 `json:"termYears"`
						FlexWaitMonthsSaved float64 `json:"flexWaitMonthsSaved"`
					} `json:"largeLoadTariff"`
				} `json:"sites"`
			} `json:"planDesk"`
		} `json:"state"`
	}
	if err := json.Unmarshal(snapRaw, &snap); err != nil {
		t.Fatal(err)
	}
	for _, s := range snap.State.Sites {
		if g := str("site." + s.ID + ".name"); g != s.Name {
			t.Errorf("site.%s.name: file %q, snapshot %q", s.ID, g, s.Name)
		}
	}
	for _, b := range snap.State.Buildings {
		eq("building."+b.ID+".itMW", num("building."+b.ID+".itMW"), b.ITLoadMW)
		eq("building."+b.ID+".mechMW", num("building."+b.ID+".mechMW"), b.MechLoadMW)
		eq("battery."+b.ID+".mw", num("battery."+b.ID+".mw"), b.BESSPowerMW)
		eq("battery."+b.ID+".mwh", num("battery."+b.ID+".mwh"), b.BESSPowerMW*b.BESSDurationH)
	}
	tf := snap.State.PlanDesk.Sites["SITE-2"].LargeLoadTariff
	if tf == nil {
		t.Error("tariff.SITE-2.name: snapshot SITE-2 has no largeLoadTariff")
		return
	}
	if g := str("tariff.SITE-2.name"); g != tf.Name {
		t.Errorf("tariff.SITE-2.name: file %q, snapshot %q", g, tf.Name)
	}
	eq("tariff.SITE-2.thresholdMW", num("tariff.SITE-2.thresholdMW"), tf.ThresholdMW)
	eq("tariff.SITE-2.minDemandPct", num("tariff.SITE-2.minDemandPct"), tf.MinDemandPct)
	eq("tariff.SITE-2.termYears", num("tariff.SITE-2.termYears"), tf.TermYears)
	eq("tariff.SITE-2.flexWaitMonthsSaved", num("tariff.SITE-2.flexWaitMonthsSaved"), tf.FlexWaitMonthsSaved)
}
