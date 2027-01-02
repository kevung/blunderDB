// Package openapigen builds a machine-readable model of blunderDB's /v1 API
// surface (method, pattern, request/response shape) by parsing the Go source
// of internal/server's handlers_*.go files — not by reflecting on a running
// Server, since the generic rpc[Req,Resp]/rpcVoid[Req]/rpcStream[Req,T]
// builders erase their type parameters from a compiled binary's
// runtime-visible function names (Go's dictionary-based generics render
// them as "rpc[...]", not the real instantiated types). Source-level
// analysis is the only way to recover Req/Resp without hand-maintaining a
// second, parallel declaration of every route's types next to the real one.
//
// cmd/openapi-gen drives this package to (re)generate openapi.yaml (repo
// root) and doc/source/api_reference.rst; openapigen_test.go's
// TestGeneratedFilesAreUpToDate is the non-drift guard both files' package
// doc comments point back to.
package openapigen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
)

// Route is one parsed /v1 domain route.
type Route struct {
	Method  string // "GET" | "POST"
	Pattern string // "/v1/positions.save"
	Family  string // "positions"
	Op      string // "save"

	// Kind is "json" (rpc/rpcVoid: decode Req, encode Resp as one JSON
	// object), "stream" (rpcStream: decode Req, stream NDJSON items of
	// ItemType), or "custom" (a hand-written handler — schema unknown from
	// source alone, e.g. a file upload/download or a loop-registered
	// family sharing one handler function).
	Kind string

	// ReqType/RespType/ItemType are Go type expressions rendered to source
	// text (e.g. "*domain.Position", "[]int64", "struct{}"), empty when not
	// applicable to Kind. ItemType is the streamed element type for
	// Kind == "stream".
	ReqType  string
	RespType string
	ItemType string

	// NDJSON is true when the answer is one JSON object per line: every
	// "stream" route, and the "custom" ones ndjsonHandlers recognises.
	NDJSON bool
	// handler is the registered expression of a hand-written route, what
	// NDJSON is derived from.
	handler ast.Expr

	// IdempotencyKeySupported is true for the routes whose handler is wrapped
	// with internal/server's withIdempotency — detected structurally (the
	// wrapper call itself), not guessed, so this can never silently drift
	// from the real code the way a hand-maintained list would.
	IdempotencyKeySupported bool
	// IfMatchRequired is true for the routes wrapped with withIfMatch: a
	// gesture that names the revision it was typed against (ADR-0057).
	IfMatchRequired bool

	// Conditional is true for the read routes built with rpcRead: they answer
	// with an ETag and turn a matching If-None-Match into 304.
	Conditional bool

	// Gesture is true for the versioned gestures built with rpcGesture: they
	// require If-Match (428 without it) and answer 409 when it is stale.
	Gesture bool
	// Preview is true for the gestures built with rpcPreview: checked like a gesture, rolled
	// back, so the answer carries no Direction-Version.
	Preview bool
	// BodyRequired is true for the routes that refuse an empty body
	// (BodyRequiredRoutes): the Python client then takes no default payload.
	BodyRequired bool

	// Description is the "API:" comment written above the route in its
	// handler table (apiDescription): what the route does, said where it is
	// coded.
	Description string
}

const (
	kindJSON   = "json"
	kindStream = "stream"
	kindCustom = "custom"
)

// typeInfo is what Parse collects about every top-level type declaration in
// the scanned files: struct fields (for named Req/Resp structs) and, for a
// `type X = iter.Seq2[T, error]` alias, the element type text (for
// resolving an rpcStream route whose return type is the alias name, not the
// literal iter.Seq2[...] expression).
type typeInfo struct {
	name       string
	fields     []Field // nil for a non-struct type (e.g. an iterX alias)
	seq2Elem   string  // non-empty for a `type X = iter.Seq2[T, error]` alias
	isNamedMap bool    // "type X map[K]V" — rendered as an object schema with additionalProperties
	underlying string  // source text of the RHS, used for a non-struct, non-alias named type (e.g. a []string or map[K]V based type)
}

// Field is one struct field relevant to a JSON schema: its wire name (the
// json tag, or the Go field name when untagged) and its Go type rendered to
// source text.
type Field struct {
	Name     string // JSON wire name
	GoType   string // e.g. "*domain.Position", "int64", "[]int64"
	Optional bool   // json tag carried ",omitempty", or the field is a pointer
	// Embedded marks an anonymous field without a JSON name: encoding/json
	// promotes its fields, so the schema takes them in place of it.
	Embedded bool
}

// Model is the fully parsed result: every /v1 route plus every named type
// referenced by one, ready for a renderer.
type Model struct {
	Routes []Route
	Types  map[string]typeInfo
}

// familyOf splits "/v1/positions.save" into ("positions", "save"), and
// "/ops/tenant.purge" into ("tenant", "purge").
func familyOf(pattern string) (family, op string) {
	p := strings.TrimPrefix(strings.TrimPrefix(pattern, "/v1/"), "/ops/")
	if i := strings.Index(p, "."); i >= 0 {
		return p[:i], p[i+1:]
	}
	return p, ""
}

// parseSources parses the non-test files matching pattern, by path.
func parseSources(fset *token.FileSet, pattern string) (map[string]*ast.File, error) {
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	files := make(map[string]*ast.File, len(paths))
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("openapigen: parse %s: %w", p, err)
		}
		files[p] = f
	}
	return files, nil
}

// Parse walks every handlers_*.go file (handlers_*_test.go excluded) under
// dir (internal/server) and returns the parsed Model.
func Parse(dir string) (*Model, error) {
	fset := token.NewFileSet()
	files, err := parseSources(fset, filepath.Join(dir, "handlers_*.go"))
	if err != nil {
		return nil, err
	}

	types := make(map[string]typeInfo)
	// Pass 1: collect every named type declaration across every file, so a
	// route in one file can reference a struct or alias declared in
	// another (e.g. handlers_iters.go's iterX aliases, handlers_rpc.go's
	// okResp/idResp/idReq).
	for _, f := range files {
		collectTypeDecls(f, types)
	}
	if err := collectEmbeddedForeign(dir, files, types); err != nil {
		return nil, err
	}

	// Pass 2 (also needed before route extraction): resolve
	// uploadRoutes-style "for _, u := range XS { rs = append(rs, route{...,
	// u.pattern, ...}) }" loops, which have no string literal pattern to
	// read directly.
	loopPatterns := make(map[string][]string) // range-variable slice name -> patterns
	for _, f := range files {
		collectLoopSlicePatterns(f, loopPatterns)
	}

	var routes []Route
	for path, f := range files {
		rs, err := extractRoutes(fset, f, types, loopPatterns)
		if err != nil {
			return nil, fmt.Errorf("openapigen: %s: %w", path, err)
		}
		routes = append(routes, rs...)
	}

	// A handler may be a method declared outside handlers_*.go.
	all, err := parseSources(fset, filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	methods := serverMethods(all)
	for i := range routes {
		r := &routes[i]
		r.NDJSON = r.Kind == kindStream
		if r.Kind == kindCustom {
			if r.NDJSON, err = handlerStreams(r.handler, methods); err != nil {
				return nil, fmt.Errorf("openapigen: %s: %w", r.Pattern, err)
			}
		}
	}

	sort.Slice(routes, func(i, j int) bool { return routes[i].Pattern < routes[j].Pattern })
	return &Model{Routes: routes, Types: types}, nil
}
