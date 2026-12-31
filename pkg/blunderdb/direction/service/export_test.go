package service

import "testing"

// RaceEnabled is raceEnabled for the external tests.
const RaceEnabled = raceEnabled

// ObserveSimulation calls observe on every event of the runs simulated until the test ends.
func ObserveSimulation(t testing.TB, observe func()) {
	simulateObserve = observe
	t.Cleanup(func() { simulateObserve = nil })
}
