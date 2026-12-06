package seedgen

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"testing"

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
