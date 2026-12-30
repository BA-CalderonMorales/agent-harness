package builtin

import (
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools/fs"
	"os"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
)

// FileWriteTool creates or overwrites a file with stale-write protection.
var FileWriteTool = tools.NewTool(tools.Tool{
	Name:        "write",
	Description: "Create or overwrite a file using file_path and content (the complete file text). content is required, including for an intentional empty file. old_string/new_string belong to edit, not write. Protected against concurrent modifications.",
	InputSchema: func() map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"file_path": map[string]any{"type": "string"},
				"content":   map[string]any{"type": "string", "description": "Complete file text. Required; use an explicit empty string only when intentionally emptying the file."},
			},
			"required": []string{"file_path", "content"},
		}
	},
	Capabilities: tools.CapabilityFlags{
		IsEnabled:         func() bool { return true },
		IsConcurrencySafe: func(map[string]any) bool { return false },
		IsReadOnly:        func(map[string]any) bool { return false },
		IsDestructive:     func(map[string]any) bool { return true },
		InterruptBehavior: func() string { return "cancel" },
	},
	ValidateInput: func(input map[string]any, ctx tools.Context) tools.ValidationResult {
		path := tools.SanitizeLLMToolArg(getString(input, "file_path"))
		if path == "" {
			return tools.ValidationResult{Valid: false, Message: "file_path is required"}
		}
		if _, err := requiredStringArgument(input, "content", "write"); err != nil {
			return tools.ValidationResult{Valid: false, Message: err.Error() + "; send the complete file text in content, or use edit for old_string/new_string replacements"}
		}
		// UNC path security
		if strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") {
			return tools.ValidationResult{Valid: false, Message: "UNC paths are not supported for security reasons"}
		}
		return tools.ValidationResult{Valid: true}
	},
	CheckPermissions: func(input map[string]any, ctx tools.Context) tools.PermissionDecision {
		return tools.PermissionDecision{Behavior: tools.Allow, UpdatedInput: input}
	},
	Call: func(input map[string]any, ctx tools.Context, canUse tools.CanUseToolFn, onProgress tools.OnProgress) (tools.ToolResult, error) {
		path := tools.SanitizeLLMToolArg(getString(input, "file_path"))
		content, inputErr := requiredStringArgument(input, "content", "write")
		if inputErr != nil {
			return tools.ToolResult{}, inputErr
		}

		// Check if file exists - if so, apply stale-write protection
		_, err := os.Stat(path)
		if err == nil {
			if err := fs.DefaultStaleTracker.CheckStale(path); err != nil {
				return tools.ToolResult{}, fmt.Errorf("stale write detected: %w; the file may have been modified by another process - please re-read and try again", err)
			}
		}

		// Atomic write: unique temp file then rename
		if err := fs.WriteFileAtomic(path, []byte(content), 0644); err != nil {
			return tools.ToolResult{}, fmt.Errorf("failed to write file: %w", err)
		}

		// Update stale tracker and invalidate cache
		info, _ := os.Stat(path)
		if info != nil {
			fs.DefaultStaleTracker.RecordRead(path, []byte(content), info)
		}
		fs.DefaultCache.InvalidatePath(path)

		return tools.ToolResult{Data: fmt.Sprintf("Wrote %s (%d bytes)", path, len(content))}, nil
	},
	MapResult: func(result any, toolUseID string) types.ToolResultBlock {
		return types.ToolResultBlock{ToolUseID: toolUseID, Content: result.(string)}
	},
	UserFacingName: func(map[string]any) string { return "Write" },
	GetActivityDescription: func(input map[string]any) string {
		path := tools.SanitizeLLMToolArg(getString(input, "file_path"))
		if path == "" {
			return "Writing file"
		}
		parts := strings.Split(path, "/")
		filename := parts[len(parts)-1]
		content, ok := input["content"].(string)
		if !ok {
			return fmt.Sprintf("Invalid write for %s: content must be supplied as a string", filename)
		}
		// Determine if creating or updating
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return fmt.Sprintf("Creating %s (%d bytes)", filename, len(content))
		}
		return fmt.Sprintf("Updating %s (%d bytes)", filename, len(content))
	},
	GetToolUseSummary: func(input map[string]any) string {
		path := tools.SanitizeLLMToolArg(getString(input, "file_path"))
		if path == "" {
			return ""
		}
		parts := strings.Split(path, "/")
		return parts[len(parts)-1]
	},
})
