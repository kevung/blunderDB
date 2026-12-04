package ingest

// SetMarkerChunk sets how much IsArchiveFile reads at a time and returns
// what restores it, so a test can make a marker straddle two reads.
func SetMarkerChunk(n int) (restore func()) {
	old := markerChunk
	markerChunk = n
	return func() { markerChunk = old }
}
