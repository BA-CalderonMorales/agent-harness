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
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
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
		testingName, imported := testingImportName(file)
		if !imported {
			return nil
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !isTestEntry(fn, testingName) {
				continue
			}
			pos := fset.Position(fn.Pos())
			problems = append(problems, fmt.Sprintf("%s: %s has a testing entry-point signature in a production file; rename the file with _test.go", pos, fn.Name.Name))
		}
		return nil
	})
	return problems, err
}

// testEntryPrefix matches Go's test-name rule: the name is the bare prefix
// (Test, Benchmark, Fuzz) or the next rune is not lowercase.
func testEntryPrefix(name string) (string, bool) {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz"} {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if len(name) == len(prefix) {
			return prefix, true
		}
		r, _ := utf8.DecodeRuneInString(name[len(prefix):])
		if !unicode.IsLower(r) {
			return prefix, true
		}
	}
	return "", false
}

// testingImportName returns the local name a file uses for the testing
// package: "testing" by default, an explicit alias, or "." for a dot import.
func testingImportName(file *ast.File) (string, bool) {
	for _, imp := range file.Imports {
		if imp.Path == nil {
			continue
		}
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != "testing" {
			continue
		}
		if imp.Name == nil {
			return "testing", true
		}
		if imp.Name.Name == "_" {
			return "", false
		}
		return imp.Name.Name, true
	}
	return "", false
}

func isTestEntry(fn *ast.FuncDecl, testingName string) bool {
	prefix, ok := testEntryPrefix(fn.Name.Name)
	if !ok {
		return false
	}
	// Only the full entry-point signature counts: no type parameters, no
	// results, and exactly one parameter (grouped names are two params).
	if fn.Type.TypeParams != nil && len(fn.Type.TypeParams.List) > 0 {
		return false
	}
	if fn.Type.Results != nil && len(fn.Type.Results.List) > 0 {
		return false
	}
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	if len(fn.Type.Params.List[0].Names) > 1 {
		return false
	}
	want := map[string]string{"Test": "T", "Benchmark": "B", "Fuzz": "F"}[prefix]
	return isTestingPointer(fn.Type.Params.List[0].Type, testingName, want)
}

func isTestingPointer(expr ast.Expr, testingName, typeName string) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	switch x := star.X.(type) {
	case *ast.SelectorExpr:
		pkg, ok := x.X.(*ast.Ident)
		return ok && testingName != "." && pkg.Name == testingName && x.Sel != nil && x.Sel.Name == typeName
	case *ast.Ident:
		return testingName == "." && x.Name == typeName
	}
	return false
}
