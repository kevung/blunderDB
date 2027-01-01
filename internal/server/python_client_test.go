package server

import (
	"os"
	"os/exec"
	"testing"
)

// The routes that answer NDJSON from a hand-written handler, called through
// the generated client against a live daemon: a method that read such a body
// as one JSON document would fail after the server had done the work.
func TestPythonClientReadsNDJSONRoutes(t *testing.T) {
	python := python3(t)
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
	out, err := exec.Command(python, "-c", script, ts.URL).CombinedOutput()
	if err != nil {
		t.Fatalf("python client: %v\n%s", err, out)
	}
}

// python3 finds a Python 3 interpreter, which Windows installs as "python". A
// CI run without one fails: a skip there would leave the client unchecked.
func python3(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"python3", "python"} {
		if exec.Command(name, "-c", "import sys; sys.exit(sys.version_info[0] != 3)").Run() == nil {
			return name
		}
	}
	if os.Getenv("CI") != "" {
		t.Fatal("no Python 3 interpreter")
	}
	t.Skip("no Python 3 interpreter")
	return ""
}
