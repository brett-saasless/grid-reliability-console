//go:build race

package specs

// raceDetector is true in a build with the race detector. Its runtime maps a
// shadow of the whole heap address space, so no RLIMIT_DATA small enough to
// mean anything lets such a child start. See limitChild.
const raceDetector = true
