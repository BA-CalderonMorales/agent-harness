package projects

import "testing"

func TestStoreCRUDAndUniqueAssignment(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	empty, err := st.Load()
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty Load() = %v %v", empty, err)
	}

	a, err := st.Create("Sprint 1", "Initial work")
	if err != nil {
		t.Fatalf("Create A: %v", err)
	}
	b, err := st.Create("Backend", "")
	if err != nil {
		t.Fatalf("Create B: %v", err)
	}

	if err := st.AssignSession(a.ID, "sess-1"); err != nil {
		t.Fatalf("Assign A: %v", err)
	}
	if p, ok := st.ProjectForSession("sess-1"); !ok || p.ID != a.ID {
		t.Fatalf("expected sess-1 in A, got %+v %v", p, ok)
	}

	// Reassigning moves membership uniquely to B.
	if err := st.AssignSession(b.ID, "sess-1"); err != nil {
		t.Fatalf("Assign B: %v", err)
	}
	list, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(list[0].SessionIDs) != 0 || len(list[1].SessionIDs) != 1 {
		t.Fatalf("expected unique membership in B, got %+v", list)
	}

	if err := st.Rename(b.ID, "Core API"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if err := st.SetDescription(b.ID, "API refactor chats"); err != nil {
		t.Fatalf("SetDescription: %v", err)
	}
	if p, ok := st.FindByName("core api"); !ok || p.Description != "API refactor chats" {
		t.Fatalf("FindByName = %+v %v", p, ok)
	}

	if err := st.UnassignSession("sess-1"); err != nil {
		t.Fatalf("UnassignSession: %v", err)
	}
	if _, ok := st.ProjectForSession("sess-1"); ok {
		t.Fatal("sess-1 should be unassigned")
	}

	if err := st.Delete(a.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	list, err = st.Load()
	if err != nil || len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("after delete list = %+v err=%v", list, err)
	}
}
