package model

import (
	"encoding/json"
	"testing"
)

func TestBuildingWithoutOpportunisticLoads(t *testing.T) {
	var b Building
	raw := `{"id":"B-9","siteId":"SITE-1","name":"x","itLoadMW":1,"mechLoadMW":0,"bessPowerMW":0,"bessDurationH":0,"status":"lab"}`
	if err := json.Unmarshal([]byte(raw), &b); err != nil {
		t.Fatal(err)
	}
	if b.OpportunisticLoadMW != nil {
		t.Fatalf("OpportunisticLoadMW = %v, want nil", *b.OpportunisticLoadMW)
	}
	if got := b.OpportunisticMW(); got != 0 {
		t.Fatalf("OpportunisticMW() = %v, want 0", got)
	}
	v := 4.0
	b.OpportunisticLoadMW = &v
	if b.OpportunisticMW() != 4 {
		t.Fatal("OpportunisticMW() should return the set value")
	}
}
