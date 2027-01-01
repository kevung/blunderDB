package openapigen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

// collectTypeDecls records f's top-level `type` declarations into types. The
// caller merges every file first: a route may reference a type declared in
// another file.
func collectTypeDecls(f *ast.File, types map[string]typeInfo) {
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			info := typeInfo{name: ts.Name.Name}
			switch t := ts.Type.(type) {
			case *ast.StructType:
				info.fields = fieldsOf(t)
				// A struct that only wraps another type's fields reads, on
				// the wire, as that type.
				if embedded := soleEmbedded(t); embedded != "" && len(info.fields) == 1 && info.fields[0].Embedded {
					info.underlying = embedded
				}
			case *ast.IndexListExpr:
				// type X = iter.Seq2[T, error] — the shape every alias in
				// handlers_iters.go uses.
				if sel, ok := t.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Seq2" && len(t.Indices) == 2 {
					info.seq2Elem = exprText(t.Indices[0])
				} else {
					info.underlying = exprText(t)
				}
			default:
				info.underlying = exprText(ts.Type)
				if _, ok := ts.Type.(*ast.MapType); ok {
					info.isNamedMap = true
				}
			}
			types[ts.Name.Name] = info
		}
	}
}

// fieldsOf extracts a struct's JSON-relevant fields: wire name (json tag, else
// the Go field name as encoding/json does) and Go type text.
func fieldsOf(st *ast.StructType) []Field {
	var fields []Field
	if st.Fields == nil {
		return fields
	}
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			if name := jsonName(f.Tag); name == "-" {
				continue
			} else if name != "" {
				fields = append(fields, Field{Name: name, GoType: exprText(f.Type), Optional: true})
			} else {
				fields = append(fields, Field{GoType: exprText(f.Type), Embedded: true})
			}
			continue
		}
		goType := exprText(f.Type)
		_, isPointer := f.Type.(*ast.StarExpr)
		for _, name := range f.Names {
			if !name.IsExported() {
				continue
			}
			wireName := name.Name
			optional := isPointer
			if f.Tag != nil {
				if tagVal, err := strconv.Unquote(f.Tag.Value); err == nil {
					tag := reflect.StructTag(tagVal)
					if jsonTag, ok := tag.Lookup("json"); ok {
						parts := strings.Split(jsonTag, ",")
						if parts[0] == "-" {
							continue
						}
						if parts[0] != "" {
							wireName = parts[0]
						}
						for _, opt := range parts[1:] {
							if opt == "omitempty" {
								optional = true
							}
						}
					}
				}
			}
			fields = append(fields, Field{Name: wireName, GoType: goType, Optional: optional})
		}
	}
	return fields
}

// soleEmbedded returns the type text of st's only embedded field, "" when it
// embeds none or several.
func soleEmbedded(st *ast.StructType) string {
	embedded := ""
	for _, f := range st.Fields.List {
		if len(f.Names) != 0 {
			continue
		}
		if embedded != "" {
			return ""
		}
		embedded = exprText(f.Type)
	}
	return embedded
}

// jsonName is the name a json tag gives its field: "" when it gives none, "-"
// when the field is left out.
func jsonName(tag *ast.BasicLit) string {
	if tag == nil {
		return ""
	}
	v, err := strconv.Unquote(tag.Value)
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(reflect.StructTag(v).Get("json"), ",")
	return name
}

// collectEmbeddedForeign records, under its qualified name (domain.MatchVideo),
// every struct of this module that a local type embeds: its fields are on the
// wire beside the local ones. A type outside the module stays opaque.
func collectEmbeddedForeign(dir string, files map[string]*ast.File, types map[string]typeInfo) error {
	root, module, err := moduleOf(dir)
	if err != nil {
		return err
	}
	parsed := map[string]map[string]typeInfo{}
	for _, f := range files {
		imports := map[string]string{}
		for _, im := range f.Imports {
			path, _ := strconv.Unquote(im.Path.Value)
			name := path[strings.LastIndex(path, "/")+1:]
			if im.Name != nil {
				name = im.Name.Name
			}
			imports[name] = path
		}
		for _, info := range types {
			for _, fd := range info.fields {
				q := strings.TrimPrefix(fd.GoType, "*")
				pkg, typ, ok := strings.Cut(q, ".")
				if !fd.Embedded || !ok {
					continue
				}
				if _, done := types[q]; done {
					continue
				}
				path := imports[pkg]
				rel, inModule := strings.CutPrefix(path, module+"/")
				if !inModule {
					continue
				}
				decls, ok := parsed[path]
				if !ok {
					decls = map[string]typeInfo{}
					pkgFiles, err := filepath.Glob(filepath.Join(root, rel, "*.go"))
					if err != nil {
						return err
					}
					fset := token.NewFileSet()
					for _, p := range pkgFiles {
						if strings.HasSuffix(p, "_test.go") {
							continue
						}
						pf, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
						if err != nil {
							return fmt.Errorf("openapigen: parse %s: %w", p, err)
						}
						collectTypeDecls(pf, decls)
					}
					parsed[path] = decls
				}
				if ti, ok := decls[typ]; ok && ti.fields != nil {
					// Its fields name that package's types bare: qualify them,
					// or they would read as this package's.
					fields := make([]Field, len(ti.fields))
					for i, tf := range ti.fields {
						tf.GoType = qualify(tf.GoType, pkg)
						fields[i] = tf
					}
					ti.fields = fields
					types[q] = ti
				}
			}
		}
	}
	return nil
}

// moduleOf finds the go.mod above dir: the module's root and its path.
func moduleOf(dir string) (root, module string, err error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", "", err
	}
	for d := abs; ; d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if m, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
					return d, strings.TrimSpace(m), nil
				}
			}
			return "", "", fmt.Errorf("openapigen: %s/go.mod names no module", d)
		}
		if filepath.Dir(d) == d {
			return "", "", fmt.Errorf("openapigen: no go.mod above %s", dir)
		}
	}
}

// qualify prefixes with pkg the bare named types of a type expression written
// inside pkg: "[]*Play" becomes "[]*storage.Play"; builtins stay as they are.
func qualify(t, pkg string) string {
	for _, p := range []string{"*", "[]"} {
		if rest, ok := strings.CutPrefix(t, p); ok {
			return p + qualify(rest, pkg)
		}
	}
	if rest, ok := strings.CutPrefix(t, "map["); ok {
		if k, v, ok := strings.Cut(rest, "]"); ok {
			return "map[" + qualify(k, pkg) + "]" + qualify(v, pkg)
		}
	}
	if _, builtin := primitiveSchema(t); builtin || t == "error" || t == "struct{}" || strings.ContainsAny(t, ".{[(") {
		return t
	}
	return pkg + "." + t
}
