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

func TestScanRequiresCompleteTestEntrySignatures(t *testing.T) {
	root := t.TempDir()
	writeScanFixture(t, root, map[string]string{
		"not_entries.go": "package sample\nimport \"testing\"\n" +
			"func TestResult(t *testing.T) bool { return true }\n" +
			"func TestGrouped(t, u *testing.T) {}\n" +
			"func TestGeneric[T any](t *testing.T) {}\n" +
			"func TestVariadic(ts ...*testing.T) {}\n",
		"real_entry.go": "package sample\nimport \"testing\"\nfunc TestReal(t *testing.T) {}\n",
	})
	problems, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "TestReal") {
		t.Fatalf("got findings %v, want only TestReal", problems)
	}
}

func TestScanResolvesTestingImportNames(t *testing.T) {
	root := t.TempDir()
	writeScanFixture(t, root, map[string]string{
		"alias.go":  "package sample\nimport tt \"testing\"\nfunc TestAlias(t *tt.T) {}\n",
		"dot.go":    "package sample\nimport . \"testing\"\nfunc TestDot(t *T) {}\n",
		"normal.go": "package sample\nimport \"testing\"\nfunc TestPlain(t *testing.T) {}\n",
		"other.go":  "package sample\nimport foo \"example.com/testing\"\nfunc TestOther(t *foo.T) {}\n",
		"fake.go":   "package sample\nimport tt \"example.com/not-testing\"\nfunc TestFake(t *tt.T) {}\n",
	})
	problems, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(problems, "\n")
	for _, name := range []string{"TestAlias", "TestDot", "TestPlain"} {
		if !strings.Contains(joined, name) {
			t.Errorf("testing entry %q missing from %s", name, joined)
		}
	}
	for _, name := range []string{"TestOther", "TestFake"} {
		if strings.Contains(joined, name) {
			t.Errorf("non-testing package entry %q falsely flagged: %s", name, joined)
		}
	}
	if len(problems) != 3 {
		t.Fatalf("got %d findings, want 3: %v", len(problems), problems)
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
