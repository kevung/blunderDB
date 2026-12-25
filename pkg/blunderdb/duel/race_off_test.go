//go:build !race

package duel

// raceEnabled lets the costly cases stand aside under the race detector,
// which slows a network evaluation by an order of magnitude.
const raceEnabled = false
