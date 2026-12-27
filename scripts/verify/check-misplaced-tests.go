// check-misplaced-tests detects Go test entry points accidentally compiled
// into production files after a test file is renamed or moved.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	problems, err := scan(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, problem)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
	fmt.Println("[OK] no testing entry points found in production Go files")
}

func scan(root string) ([]string, error) {
	fset := token.NewFileSet()
	var problems []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || entry.Name() == "build") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !isTestEntry(fn) {
				continue
			}
			pos := fset.Position(fn.Pos())
			problems = append(problems, fmt.Sprintf("%s: %s has a testing entry-point signature in a production file; rename the file with _test.go", pos, fn.Name.Name))
		}
		return nil
	})
	return problems, err
}

func isTestEntry(fn *ast.FuncDecl) bool {
	name := fn.Name.Name
	if len(name) < 5 || name[0] != 'T' && name[0] != 'B' && name[0] != 'F' {
		return false
	}
	if name[0] == 'T' && !strings.HasPrefix(name, "Test") ||
		name[0] == 'B' && !strings.HasPrefix(name, "Benchmark") ||
		name[0] == 'F' && !strings.HasPrefix(name, "Fuzz") {
		return false
	}
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel == nil {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "testing" {
		return false
	}
	want := map[byte]string{'T': "T", 'B': "B", 'F': "F"}[name[0]]
	return sel.Sel.Name == want
}
