package openapigen

import (
	"fmt"
	"go/ast"
	"strings"
)

// A hand-written handler's answer is opaque except for its framing, which a
// client must know before reading the body: NDJSON read as one JSON document
// fails on the second line. It is derived from the handler's code, so a new
// streaming handler needs no list to be kept up to date.

// serverMethods scans the *Server methods of the parsed files and reports, for
// each, whether its answer is NDJSON: it sets ndjsonContentType or calls
// streamSeq2, itself or through another method of the Server.
func serverMethods(files map[string]*ast.File) map[string]bool {
	out := map[string]bool{}
	calls := map[string][]string{}
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !onServer(fn) {
				continue
			}
			recv, name := fn.Recv.List[0].Names[0].Name, fn.Name.Name
			out[name] = writesNDJSON(fn.Body)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == recv {
						calls[name] = append(calls[name], sel.Sel.Name)
					}
				}
				return true
			})
		}
	}
	for changed := true; changed; {
		changed = false
		for name, callees := range calls {
			for _, c := range callees {
				if out[c] && !out[name] {
					out[name], changed = true, true
				}
			}
		}
	}
	return out
}

func onServer(fn *ast.FuncDecl) bool {
	if fn.Recv == nil || len(fn.Recv.List[0].Names) == 0 {
		return false
	}
	star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	id, ok := star.X.(*ast.Ident)
	return ok && id.Name == "Server"
}

func writesNDJSON(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			switch id.Name {
			case "ndjsonContentType", "streamSeq2", "rpcStream":
				found = true
			}
		}
		return !found
	})
	return found
}

// handlerStreams follows a route's handler expression through its wrappers to
// the code that answers. An expression it cannot follow is an error: guessing
// JSON would generate a client method that fails on a stream.
func handlerStreams(e ast.Expr, methods map[string]bool) (bool, error) {
	switch v := e.(type) {
	case *ast.FuncLit:
		return writesNDJSON(v), nil
	case *ast.SelectorExpr:
		if streams, ok := methods[v.Sel.Name]; ok {
			return streams, nil
		}
	case *ast.CallExpr:
		switch fn := v.Fun.(type) {
		case *ast.SelectorExpr:
			// s.withX(next) wraps a handler; any other method builds one.
			if !strings.HasPrefix(fn.Sel.Name, "with") {
				return handlerStreams(fn, methods)
			}
		case *ast.Ident:
			if fn.Name == "rpcStream" {
				return true, nil
			}
		case *ast.IndexExpr, *ast.IndexListExpr:
		default:
			return false, fmt.Errorf("cannot follow the handler called at offset %d", v.Pos())
		}
		// rpc(fn), rpcGesture(s, fn), gesture(h): the handler comes last.
		if len(v.Args) > 0 {
			return handlerStreams(v.Args[len(v.Args)-1], methods)
		}
	}
	return false, fmt.Errorf("cannot tell what answers %q: register a method of Server, or a wrapper of one", exprText(e))
}
