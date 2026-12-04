//go:build race

package document

// raceEnabled lets a test spare its slowest readings under the race
// detector, which slows the image work by an order of magnitude.
const raceEnabled = true
