//go:build !race

package workspace_test

// budgetScale is 1 without the race detector: the budgets are the product's
// own promise. See race_on_test.go.
const budgetScale = 1
