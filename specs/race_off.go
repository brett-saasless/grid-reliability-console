//go:build !race

package specs

// raceDetector is false in normal builds, including every shipped binary.
// See race_on.go.
const raceDetector = false
