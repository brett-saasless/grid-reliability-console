package evidence

import (
	"math"
	"testing"

	"gridrc/internal/model"
)

func TestCOMTRADERoundTrip(t *testing.T) {
	tr := model.NewTrace("TR-x", map[string]string{"voltage_pu": "pu", "grid_import_mw": "MW"})
	for i := int64(0); i < 50; i++ {
		v := 1.0
		if i >= 20 && i < 28 {
			v = 0.5
		}
		tr.Append(i*2, map[string]float64{"voltage_pu": v, "grid_import_mw": 69.8 - float64(i%3)*0.1})
	}
	cfg, dat := COMTRADE(tr, "Lab (fictional)", "01/01/2026,00:00:00.000000")
	back, err := ParseCOMTRADE(cfg, dat)
	if err != nil {
		t.Fatal(err)
	}
	if back.Len() != tr.Len() || back.Units["voltage_pu"] != "pu" {
		t.Fatalf("round trip lost samples or units")
	}
	for i := range tr.T {
		if back.T[i] != tr.T[i] {
			t.Fatalf("time %d: %d vs %d", i, back.T[i], tr.T[i])
		}
		for ch := range tr.Channels {
			if math.Abs(back.Channels[ch][i]-tr.Channels[ch][i]) > 1e-3 {
				t.Fatalf("%s[%d]: %g vs %g", ch, i, back.Channels[ch][i], tr.Channels[ch][i])
			}
		}
	}
	if _, err := ParseCOMTRADE("x\n1,1A,0D\n1,v,,,,1,0\n", ""); err == nil {
		t.Fatal("a channel with no unit must be refused")
	}
}

func TestTraceCSVNeedsUnits(t *testing.T) {
	if _, err := ParseTraceCSV("t_ms,voltage_pu\n0,1\n"); err == nil {
		t.Fatal("column without unit must be refused")
	}
	tr, err := ParseTraceCSV("t_ms,voltage_pu [pu]\n0,1\n10,0.5\n")
	if err != nil || tr.Len() != 2 || tr.Units["voltage_pu"] != "pu" {
		t.Fatalf("parse: %v", err)
	}
}
