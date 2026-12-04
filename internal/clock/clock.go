// Package clock is the one injectable clock. Simulator, evaluator and tier
// code never call time.Now; they take a Clock, so runs are deterministic and
// tests can freeze or advance time.
package clock

import (
	"sync"
	"time"
)

// Clock returns the current UTC time in epoch milliseconds.
type Clock interface {
	NowMs() int64
}

// Wall is the real clock, used only at the process edge.
type Wall struct{}

// NowMs implements Clock.
func (Wall) NowMs() int64 { return time.Now().UTC().UnixMilli() }

// Fixed is a settable clock for tests and the seed generator.
type Fixed struct {
	mu sync.Mutex
	ms int64
}

// NewFixed returns a clock frozen at ms.
func NewFixed(ms int64) *Fixed { return &Fixed{ms: ms} }

// NowMs implements Clock.
func (f *Fixed) NowMs() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ms
}

// Advance moves the clock forward by d milliseconds.
func (f *Fixed) Advance(d int64) {
	f.mu.Lock()
	f.ms += d
	f.mu.Unlock()
}
