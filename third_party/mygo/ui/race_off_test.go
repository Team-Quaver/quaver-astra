//go:build !race

package ui

// raceEnabled says the race detector is on, which allocates as code runs.
const raceEnabled = false
