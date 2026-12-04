// Package trace writes the timings of a document's reading, one JSON object
// a line, to the file the environment variable BLUNDERDB_DOCUMENT_TRACE
// names ("-" for standard error). Unset, it writes nothing and costs a
// boolean test: it serves the measure of the import, never its result.
package trace

import (
	"encoding/json"
	"io"
	"os"
	"runtime"
	"sync"
	"time"
)

var (
	start = time.Now()
	mu    sync.Mutex
	out   = sync.OnceValue(func() io.Writer {
		switch p := os.Getenv("BLUNDERDB_DOCUMENT_TRACE"); p {
		case "":
			return nil
		case "-":
			return os.Stderr
		default:
			f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				return nil
			}
			return f
		}
	})
)

// On reports whether the timings are written.
func On() bool { return out() != nil }

// Event writes the event ev with its fields, the seconds since the process
// started (t) and the heap in use (heap, in MB). Durations are written in
// seconds.
func Event(ev string, fields map[string]any) {
	w := out()
	if w == nil {
		return
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	line := map[string]any{"ev": ev, "t": time.Since(start).Seconds(), "heap": ms.HeapInuse >> 20}
	for k, v := range fields {
		if d, ok := v.(time.Duration); ok {
			v = d.Seconds()
		}
		line[k] = v
	}
	b, err := json.Marshal(line)
	if err != nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	_, _ = w.Write(append(b, '\n'))
}
