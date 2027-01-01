package openapigen

import "go/ast"

// A hand-written handler's answer is opaque except for its framing, which a
// client must know before reading the body: NDJSON read as one JSON document
// fails on the second line. It is derived from the handler's code, so a new
// streaming handler needs no list to be kept up to date.

// ndjsonHandlers names the methods of the scanned files whose answer is NDJSON:
// they set ndjsonContentType or call streamSeq2, themselves or through another
// method of the same receiver.
func ndjsonHandlers(files map[string]*ast.File) map[string]bool {
	out := map[string]bool{}
	calls := map[string][]string{}
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil || len(fn.Recv.List[0].Names) == 0 {
				continue
			}
			recv, name := fn.Recv.List[0].Names[0].Name, fn.Name.Name
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.Ident:
					if v.Name == "ndjsonContentType" || v.Name == "streamSeq2" {
						out[name] = true
					}
				case *ast.SelectorExpr:
					if id, ok := v.X.(*ast.Ident); ok && id.Name == recv {
						calls[name] = append(calls[name], v.Sel.Name)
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

// handlerMethod is the method name behind a route's handler expression:
// s.handleX, or s.handleX(args) when the method builds the handler.
func handlerMethod(e ast.Expr) string {
	if call, ok := e.(*ast.CallExpr); ok {
		e = call.Fun
	}
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	return ""
}
