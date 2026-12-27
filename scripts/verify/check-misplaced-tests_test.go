package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeScanFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, contents := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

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

func TestScanMatchesGoTestNameBoundaries(t *testing.T) {
	root := t.TempDir()
	writeScanFixture(t, root, map[string]string{
		"bare.go":    "package sample\nimport \"testing\"\nfunc Test(t *testing.T) {}\nfunc Fuzz(f *testing.F) {}\nfunc Benchmark(b *testing.B) {}\n",
		"helpers.go": "package sample\nimport \"testing\"\nfunc Testament(t *testing.T) {}\nfunc Benchmarking(b *testing.B) {}\nfunc Fuzzy(f *testing.F) {}\n",
	})
	problems, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(problems, "\n")
	for _, name := range []string{"Test ", "Fuzz ", "Benchmark "} {
		if !strings.Contains(joined, name) {
			t.Errorf("bare entry point %q missing from %s", name, joined)
		}
	}
	for _, name := range []string{"Testament", "Benchmarking", "Fuzzy"} {
		if strings.Contains(joined, name) {
			t.Errorf("non-test helper %q falsely flagged: %s", name, joined)
		}
	}
	if len(problems) != 3 {
		t.Fatalf("got %d findings, want 3 bare entry points: %v", len(problems), problems)
	}
}
