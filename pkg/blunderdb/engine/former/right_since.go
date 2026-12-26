package former

import "time"

// rightSince is when the first release that names XG's levels and prices the
// cubeless equities right was cut (RFC 3339): empty until there is one.
// scripts/release.sh writes it with that release, and never again; both its
// --check and TestRightSinceFollowsTheReleases refuse a release without it.
const rightSince = "2026-12-26T12:39:08Z"

// RightSince is rightSince as a date, the zero one while no release writes
// right values: whatever comes without a stamp is then of an earlier one. A
// variable for the tests, which stand on either side of it.
var RightSince = func() time.Time {
	at, _ := time.Parse(time.RFC3339, rightSince)
	return at
}()

// provenByDate reports whether an analysis last modified at can only hold what
// an earlier release wrote. A release that never heard of the change goes on
// writing wrong values after the date, so a later one proves nothing.
func provenByDate(at time.Time) bool { return RightSince.IsZero() || at.Before(RightSince) }
