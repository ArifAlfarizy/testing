package store

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEverySQLStatementIsAConstant type-checks this package and asserts that
// the SQL argument of every Exec, Query and QueryRow call is a compile-time
// constant. User input can therefore only reach PostgreSQL as a $n parameter,
// never by string concatenation.
func TestEverySQLStatementIsAConstant(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(".", e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	if _, err := conf.Check("kakilima/api/internal/store", fset, files, info); err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Exec" && sel.Sel.Name != "Query" && sel.Sel.Name != "QueryRow") || len(call.Args) < 2 {
				return true
			}
			calls++
			if tv := info.Types[call.Args[1]]; tv.Value == nil {
				t.Errorf("%s: SQL passed to %s is not a constant", fset.Position(call.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
	if calls < 40 {
		t.Fatalf("found only %d SQL calls; the scan is not seeing the code", calls)
	}
}
