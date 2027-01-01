package server

import (
	"os/exec"
	"testing"
)

// The routes that answer NDJSON from a hand-written handler, called through
// the generated client against a live daemon: a method that read such a body
// as one JSON document would fail after the server had done the work.
func TestPythonClientReadsNDJSONRoutes(t *testing.T) {
	if err := exec.Command("python3", "-c", "").Run(); err != nil {
		t.Skip("python3 not available")
	}
	ts := newTestServer(t)
	const script = `
import sys
sys.dont_write_bytecode = True
sys.path.insert(0, "../../clients/python")
from blunderdb import Client

c = Client(sys.argv[1])
for sweep in (c.gammonnet_sweep_stale, c.gammonnet_analyze_missing):
    events = [e["event"] for e in sweep({"library": True})]
    assert events[0] == "started" and events[-1] == "done", events
assert list(c.search_query({"query": ""})) == []
list(c.exports_json())
`
	out, err := exec.Command("python3", "-c", script, ts.URL).CombinedOutput()
	if err != nil {
		t.Fatalf("python client: %v\n%s", err, out)
	}
}
