package permissions

// Live tool policy is intentionally separate from the operation classifier.
// Plan mode also permits search. State-only writes stay outside plan mode.
// IsReadOnlyTool checks if a tool is read-only.
func IsReadOnlyTool(name string) bool {
	readOnly := []string{"read", "glob", "grep", "search", "web_fetch", "web_search"}
	return stringSliceContains(readOnly, name)
}

// IsDangerousTool checks if a tool is potentially dangerous.
func IsDangerousTool(name string) bool {
	dangerous := []string{"bash", "write", "edit"}
	return stringSliceContains(dangerous, name)
}

// stringSliceContains checks if string slice contains value.
func stringSliceContains(slice []string, val string) bool {
	for _, s := range slice {
		if s == val {
			return true
		}
	}
	return false
}

// IsStateOnlyTool reports tools that change only in-session state (the plan
// checklist) and touch no files or shell. Read-only mode permits them so the
// agent can plan before it has write access. Kept apart from IsReadOnlyTool
// because plan mode gates on that list. The repeated-read recovery does not
// use it: it reads each tool's Capabilities.IsReadOnly flag (agent/loop/repetition.go).
var stateOnlyTools = []string{"todo_write"}

func IsStateOnlyTool(name string) bool {
	return stringSliceContains(stateOnlyTools, name)
}
