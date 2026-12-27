package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanFindsMisplacedTestEntryPointsAndIgnoresHelpers(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"hidden.go":                      "package sample\nimport \"testing\"\nfunc TestHidden(t *testing.T) {}\nfunc BenchmarkHidden(b *testing.B) {}\nfunc FuzzHidden(f *testing.F) {}\n",
		"slash.go":                       "package sample\nimport \"testing\"\nfunc TestHandler() {}\nfunc TestWithWrongType(t int) {}\n",
		"helper.go":                      "package sample\nimport \"testing\"\nfunc helper(t *testing.T) {}\n",
		"normal_test.go":                 "package sample\nimport \"testing\"\nfunc TestFine(t *testing.T) {}\n",
		"internal/testharness/helper.go": "package testharness\nimport \"testing\"\nfunc helper(t *testing.T) {}\n",
	}
	for name, contents := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 3 {
		t.Fatalf("got %d findings, want the three misplaced entry points: %v", len(problems), problems)
	}
	joined := strings.Join(problems, "\n")
	for _, name := range []string{"TestHidden", "BenchmarkHidden", "FuzzHidden"} {
		if !strings.Contains(joined, name) {
			t.Errorf("missing %s from %s", name, joined)
		}
	}
}
