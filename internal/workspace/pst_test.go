package workspace

import (
	"testing"
	"time"

	"gridrc/internal/model"
)

type fixedClock int64

func (c fixedClock) NowMs() int64 { return int64(c) }

// Times people see are fixed UTC-8 labelled PST; 03:30 UTC is the previous evening.
func TestUserSourceIsPST(t *testing.T) {
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2027, 7, 1, 3, 30, 0, 0, time.UTC), "user-entered by Sasha (sre), 2027-06-30 19:30 PST"},
		{time.Date(2027, 1, 15, 20, 0, 0, 0, time.UTC), "user-entered by Sasha (sre), 2027-01-15 12:00 PST"},
	} {
		w := &Workspace{deps: &Deps{}}
		w.deps.Clock = fixedClock(c.at.UnixMilli())
		if got := w.userSource(&model.Persona{Name: "Sasha", Role: "sre"}); got != c.want {
			t.Fatalf("userSource = %q, want %q", got, c.want)
		}
	}
}
