package seedgen

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"gridrc/specs"
)

// The shared metrics fixture (testdata/plant-metrics.v1.json) is read by the
// console and Plant Desk tests. This pins its inputs to the seed, so the
// fixture cannot drift from the buildings it describes.
func TestPlantMetricsFixtureMatchesSeed(t *testing.T) {
	const path = "../../testdata/plant-metrics.v1.json"
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip(path + " is absent (public mirror)")
	}
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Rows []struct {
			ID            string  `json:"id"`
			ITMW          float64 `json:"itMW"`
			MechMW        float64 `json:"mechMW"`
			FirmMW        float64 `json:"firmMW"`
			Workload      string  `json:"workload"`
			BESSPowerMW   float64 `json:"bessPowerMW"`
			BESSDurationH float64 `json:"bessDurationH"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	if len(fx.Rows) == 0 {
		t.Fatal("fixture has no rows")
	}
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, _ := base(sp)
	near := func(a, b float64) bool { return math.Abs(a-b) <= 1e-9 }
	for _, row := range fx.Rows {
		found := false
		for i := range st.Buildings {
			b := st.Buildings[i]
			if b.ID != row.ID {
				continue
			}
			found = true
			if b.FlexLoadPercent == nil {
				t.Errorf("%s has no FlexLoadPercent in the seed", b.ID)
				continue
			}
			contracted := b.ITLoadMW
			if b.ContractedITMW != nil {
				contracted = *b.ContractedITMW
			}
			firm := (contracted - b.OpportunisticMW()) * (1 - *b.FlexLoadPercent/100)
			workload := "other"
			if b.WorkloadProfile == "ai-variable" {
				workload = "training"
			}
			for _, c := range []struct {
				field     string
				seed, fix float64
			}{
				{"itMW", b.ITLoadMW, row.ITMW},
				{"mechMW", b.MechLoadMW, row.MechMW},
				{"bessPowerMW", b.BESSPowerMW, row.BESSPowerMW},
				{"bessDurationH", b.BESSDurationH, row.BESSDurationH},
				{"firmMW", firm, row.FirmMW},
			} {
				if !near(c.seed, c.fix) {
					t.Errorf("%s %s: seed %v, fixture %v", b.ID, c.field, c.seed, c.fix)
				}
			}
			if workload != row.Workload {
				t.Errorf("%s workload: seed %q, fixture %q", b.ID, workload, row.Workload)
			}
		}
		if !found {
			t.Errorf("fixture row %s has no seed building", row.ID)
		}
	}
}
