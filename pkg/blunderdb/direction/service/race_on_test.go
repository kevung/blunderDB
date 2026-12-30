//go:build race

package service

// raceEnabled lets a timing guard stand aside under the race detector, which slows the
// engine several times over: a draw the guard holds to a quarter of a second takes more.
// The simulations that count a format's work run on one goroutine, where the detector
// has nothing to see: they stand aside too, and run where it is off (test-os, nightly).
const raceEnabled = true
