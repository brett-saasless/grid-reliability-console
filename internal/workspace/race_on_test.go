//go:build race

package workspace_test

// budgetScale stretches the wall-clock budgets when the race detector is on.
// The detector slows this code several times over, and on a busy machine the
// 60 s re-analyse budget failed by a second or two on code that had not
// changed. The product promise (README: under 2 s and under 60 s) is checked
// unscaled by the non-race run in `make test-go`.
const budgetScale = 3
