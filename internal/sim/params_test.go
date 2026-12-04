package sim

import (
	"strings"
	"testing"
)

func TestDecodeTwinParams(t *testing.T) {
	tp, err := decodeTwinParams(testParams())
	if err != nil {
		t.Fatal(err)
	}
	if !tp.GridForming || tp.PlausibilityCheck || tp.AckTimeoutMs != 2000 || tp.MaxRetries != 3 {
		t.Fatalf("decoded %+v", tp)
	}
}

func TestDecodeTwinParamsRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]float64)
		want string
	}{
		{"missing key", func(p map[string]float64) { delete(p, PAckTimeoutMs) }, PAckTimeoutMs + " is missing"},
		{"missing switch", func(p map[string]float64) { delete(p, PDedupe) }, PDedupe + " is missing"},
		{"switch not 0 or 1", func(p map[string]float64) { p[PGridForming] = 0.5 }, PGridForming + " is an on/off switch; 0.5 is not 0 or 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testParams()
			tc.edit(p)
			_, err := decodeTwinParams(p)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestDecodeTwinParamsNamesEveryMissingKey(t *testing.T) {
	_, err := decodeTwinParams(map[string]float64{})
	if err == nil {
		t.Fatal("empty map decoded without error")
	}
	for _, k := range []string{PITLoadMW, PGridForming, PBMSTripC} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error does not name %s: %v", k, err)
		}
	}
}

func TestRunRefusesBadParams(t *testing.T) {
	p := testParams()
	delete(p, PSoCFloor)
	if _, err := Run(t.Context(), testBus, "ws.t.run.badparams", p, drScenario(), 1); err == nil {
		t.Fatal("Run accepted a parameter map without " + PSoCFloor)
	}
}
