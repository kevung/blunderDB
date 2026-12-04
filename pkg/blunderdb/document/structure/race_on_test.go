//go:build race

package structure

// raceEnabled lets a test spare its slowest reference under the race
// detector, which slows the image work by an order of magnitude.
const raceEnabled = true
