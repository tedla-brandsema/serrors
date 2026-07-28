package serrors

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// This file exists because the repository has repeatedly produced tests that
// print instead of asserting, twice in a task whose subject was replacing one.
// A test that cannot fail is worse than no test: it reports coverage of a
// behaviour nobody is checking.
//
// It catches the one shape of that mistake a parser can see, a Test function
// with no reachable assertion. It cannot catch a test that asserts the wrong
// thing, which is the other shape this repository has produced.

var assertionMethods = map[string]bool{
	"Error": true, "Errorf": true, "Fatal": true, "Fatalf": true,
	"Fail": true, "FailNow": true, "Skip": true, "Skipf": true, "SkipNow": true,
}

// TestEveryTestAsserts fails if any Test function in the package reaches no
// assertion, directly or through a helper it calls.
func TestEveryTestAsserts(t *testing.T) {
	for _, name := range assertionlessTests(t, ".") {
		t.Errorf("%s reaches no assertion: it cannot fail, so it is documenting nothing", name)
	}
}

func assertionlessTests(t *testing.T, dir string) []string {
	t.Helper()

	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", dir, err)
	}

	type fn struct {
		asserts bool     // calls an assertion method on a *testing.T itself
		calls   []string // package-local functions it calls
		isTest  bool
		where   string
	}
	funcs := map[string]*fn{}

	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				d, ok := decl.(*ast.FuncDecl)
				if !ok || d.Body == nil || d.Recv != nil {
					continue
				}
				asserts, calls := analyseCalls(d)
				pos := fset.Position(d.Pos())
				funcs[d.Name.Name] = &fn{
					asserts: asserts,
					calls:   calls,
					isTest:  isTestFunc(d),
					where:   pos.Filename + ":" + strconv.Itoa(pos.Line),
				}
			}
		}
	}

	// A function asserts if it does so itself or calls one that does. Iterate to
	// a fixpoint so a test delegating through several helpers still counts.
	for changed := true; changed; {
		changed = false
		for _, f := range funcs {
			if f.asserts {
				continue
			}
			for _, callee := range f.calls {
				if c, ok := funcs[callee]; ok && c.asserts {
					f.asserts = true
					changed = true
					break
				}
			}
		}
	}

	var bad []string
	for name, f := range funcs {
		if f.isTest && !f.asserts {
			bad = append(bad, name+" ("+f.where+")")
		}
	}
	return bad
}

// analyseCalls reports whether node calls an assertion method on one of its own
// testing parameters, and which package-local functions it calls.
//
// Assertion calls are matched against the names bound to *testing.T, *testing.B
// or testing.TB rather than against the method name alone, so that err.Error()
// is not mistaken for t.Error().
func analyseCalls(node ast.Node) (asserts bool, calls []string) {
	testing := testingParamNames(node)

	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch f := call.Fun.(type) {
		case *ast.SelectorExpr:
			if id, ok := f.X.(*ast.Ident); ok && testing[id.Name] && assertionMethods[f.Sel.Name] {
				asserts = true
			}
		case *ast.Ident:
			calls = append(calls, f.Name)
		}
		return true
	})
	return asserts, calls
}

// testingParamNames collects the identifiers bound to a testing type anywhere
// in node, including the parameters of function literals, so that a subtest
// closure's own t counts.
func testingParamNames(node ast.Node) map[string]bool {
	names := map[string]bool{}
	collect := func(params *ast.FieldList) {
		if params == nil {
			return
		}
		for _, p := range params.List {
			if !isTestingType(p.Type) {
				continue
			}
			for _, n := range p.Names {
				names[n.Name] = true
			}
		}
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.FuncDecl:
			collect(v.Type.Params)
		case *ast.FuncLit:
			collect(v.Type.Params)
		}
		return true
	})
	return names
}

func isTestFunc(d *ast.FuncDecl) bool {
	if !strings.HasPrefix(d.Name.Name, "Test") {
		return false
	}
	p := d.Type.Params
	return p != nil && len(p.List) == 1 && isTestingType(p.List[0].Type)
}

func isTestingType(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "testing" {
		return false
	}
	return sel.Sel.Name == "T" || sel.Sel.Name == "B" || sel.Sel.Name == "TB"
}
