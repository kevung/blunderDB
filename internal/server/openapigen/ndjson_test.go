package openapigen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"sort"
	"strconv"
	"testing"
)

// A hand-written route that starts or stops streaming changes what the Python
// client's method returns: the set is pinned, and every member must also have
// the long deadline streamingCustomPaths gives.
func TestHandWrittenNDJSONRoutes(t *testing.T) {
	want := []string{
		"/v1/exports.json",
		"/v1/gammonnet.analyzeMissing",
		"/v1/gammonnet.sweepStale",
		"/v1/imports.archive",
		"/v1/imports.bgf",
		"/v1/imports.db",
		"/v1/imports.gnubg",
		"/v1/imports.json",
		"/v1/imports.ogxm",
		"/v1/imports.position",
		"/v1/imports.xg",
		"/v1/maintenance.run",
		"/v1/rollout.filter",
		"/v1/search.query",
	}
	// Long-running, but answering a file or one JSON document.
	longNotStreamed := []string{
		"/v1/exports.archive",
		"/v1/exports.sqlite",
		"/v1/imports.batch",
		"/v1/imports.dbAnalyze",
		"/v1/matches.repair",
		"/v1/rollout.position",
	}

	model, err := Parse("internal/server")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var got []string
	for _, r := range model.Routes {
		if r.Kind == kindCustom && r.NDJSON {
			got = append(got, r.Pattern)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("hand-written NDJSON routes = %q, want %q", got, want)
	}

	long := append(slices.Clone(want), longNotStreamed...)
	sort.Strings(long)
	if keys := streamingCustomKeys(t); !slices.Equal(keys, long) {
		t.Errorf("streamingCustomPaths = %q, want %q", keys, long)
	}
}

// streamingCustomKeys reads the literal keys of internal/server's
// streamingCustomPaths; the one key written as a constant, the transfer's, is
// left out.
func streamingCustomKeys(t *testing.T) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "internal/server/routes.go", nil, 0)
	if err != nil {
		t.Fatalf("parse routes.go: %v", err)
	}
	var keys []string
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || vs.Names[0].Name != "streamingCustomPaths" {
			return true
		}
		for _, elt := range vs.Values[0].(*ast.CompositeLit).Elts {
			if bl, ok := elt.(*ast.KeyValueExpr).Key.(*ast.BasicLit); ok {
				key, err := strconv.Unquote(bl.Value)
				if err != nil {
					t.Fatal(err)
				}
				keys = append(keys, key)
			}
		}
		return false
	})
	sort.Strings(keys)
	return keys
}

func TestHandlerStreamsThroughWrappers(t *testing.T) {
	methods := map[string]bool{"handleStream": true, "withIdempotency": false}
	for _, src := range []string{
		"s.handleStream",
		"s.withIdempotency(s.withIfMatch(s.handleStream))",
		"gesture(s.handleStream)",
		"s.handleStream(format)",
	} {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if streams, err := handlerStreams(e, methods); err != nil || !streams {
			t.Errorf("%s: streams = %v, err = %v, want a stream", src, streams, err)
		}
	}
	e, err := parser.ParseExpr("gesture(h)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handlerStreams(e, methods); err == nil {
		t.Error("gesture(h): want an error for a handler that cannot be followed")
	}
}
