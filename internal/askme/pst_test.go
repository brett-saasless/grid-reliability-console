package askme

import (
	"testing"
	"time"
)

// Dates in the pack are PST dates: 03:30 UTC on 1 July is still 30 June.
func TestDateIsPST(t *testing.T) {
	ms := float64(time.Date(2027, 7, 1, 3, 30, 0, 0, time.UTC).UnixMilli())
	if got := date(ms); got != "2027-06-30" {
		t.Fatalf("date = %q, want 2027-06-30", got)
	}
}
