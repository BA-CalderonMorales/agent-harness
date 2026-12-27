package permissions

import (
	"reflect"
	"testing"
)

func TestIsReadOnlyTool(t *testing.T) {
	readOnly := []string{"read", "glob", "grep", "search", "web_fetch", "web_search"}
	for _, name := range readOnly {
		t.Run(name, func(t *testing.T) {
			if !IsReadOnlyTool(name) {
				t.Errorf("expected %s to be read-only", name)
			}
		})
	}

	notReadOnly := []string{"bash", "write", "edit", "delete"}
	for _, name := range notReadOnly {
		t.Run("not_"+name, func(t *testing.T) {
			if IsReadOnlyTool(name) {
				t.Errorf("expected %s to NOT be read-only", name)
			}
		})
	}
}

func TestIsDangerousTool(t *testing.T) {
	dangerous := []string{"bash", "write", "edit"}
	for _, name := range dangerous {
		t.Run(name, func(t *testing.T) {
			if !IsDangerousTool(name) {
				t.Errorf("expected %s to be dangerous", name)
			}
		})
	}

	notDangerous := []string{"read", "glob", "grep", "search"}
	for _, name := range notDangerous {
		t.Run("not_"+name, func(t *testing.T) {
			if IsDangerousTool(name) {
				t.Errorf("expected %s to NOT be dangerous", name)
			}
		})
	}
}

func TestStringSliceContains(t *testing.T) {
	slice := []string{"a", "b", "c"}

	if !stringSliceContains(slice, "a") {
		t.Error("expected 'a' to be found")
	}
	if !stringSliceContains(slice, "c") {
		t.Error("expected 'c' to be found")
	}
	if stringSliceContains(slice, "d") {
		t.Error("expected 'd' to NOT be found")
	}
	if stringSliceContains([]string{}, "a") {
		t.Error("expected empty slice to not contain anything")
	}
}

// TestStateOnlyToolListIsExactlyTodoWrite pins the full contents of the
// allowance list, not a sample of names. Write and shell tools are covered by
// granular toggles, so a mutation that adds them is behaviorally invisible
// through checkPermissionMode; comparing the whole list is what catches it.
func TestStateOnlyToolListIsExactlyTodoWrite(t *testing.T) {
	want := []string{"todo_write"}
	if !reflect.DeepEqual(stateOnlyTools, want) {
		t.Fatalf("stateOnlyTools = %v, want exactly %v", stateOnlyTools, want)
	}
}
