package main

import (
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/audit"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
	"strings"
)

// createToolPermissionFunc creates the permission checking function for tools.
func (app *App) createToolPermissionFunc(tuiApp *tui.App) tools.CanUseToolFn {
	return func(toolName string, toolInput map[string]any, ctx tools.Context) (tools.PermissionDecision, error) {
		// Plan mode is read-only by construction: write-class tools are
		// denied up front so the agent plans instead of mutating, even if
		// it ignores the prompt guidance.
		if app.agentMode == AgentModePlan && !isReadOnlyTool(toolName) {
			return tools.PermissionDecision{
				Behavior: tools.Deny,
				Message:  fmt.Sprintf("plan mode is read-only: %s is not available (Shift+Tab to cycle modes)", toolName),
			}, nil
		}
		auditEvent := func(event tools.ToolAuditEvent) error {
			return app.logAudit(event)
		}
		checkpoint := func() (tools.PermissionDecision, error) {
			cmd := app.extractCommandForDisplay(toolName, toolInput)
			// No transcript line here: the tool-use block already
			// created one (handleToolUseStart). A second line keyed
			// without the block ID would duplicate every call.

			if app.executionMode == approval.ModeInteractive {
				decision, note, err := app.requestCommandApproval(toolName, cmd, toolInput)
				if err != nil {
					return tools.PermissionDecision{
						Behavior: tools.Deny,
						Message:  sprintf("Approval failed: %v", err),
					}, nil
				}
				if !decision.IsApproved() {
					// A user note ("Reject + Suggest") becomes the deny
					// reason the agent sees, so it can change course.
					message := "Command rejected by user"
					if note != "" {
						message = sprintf("Rejected by user: %s", note)
					}
					diag.Infof("permission.rejected", "%s — %s", toolName, message)
					return tools.PermissionDecision{
						Behavior: tools.Deny,
						Message:  message,
					}, nil
				}
			}
			return tools.PermissionDecision{
				Behavior:     tools.Allow,
				UpdatedInput: toolInput,
			}, nil
		}

		makeDecision := func(behavior tools.DecisionBehavior, message string) tools.PermissionDecision {
			// Explainability rides the diagnostics stream: a deny names
			// the rule that fired, an ask names the trigger — the user
			// reads the decision on the Logs tab, not in the dark.
			switch behavior {
			case tools.Deny:
				diag.Warnf("permission.deny", "%s — %s", toolName, message)
			case tools.Ask:
				diag.Infof("permission.ask", "%s — %s", toolName, message)
			}
			return tools.PermissionDecision{
				Behavior:     behavior,
				UpdatedInput: toolInput,
				Message:      message,
				Checkpoint:   checkpoint,
				Audit:        auditEvent,
			}
		}

		// Explicit deny rules are the first global-policy layer.
		for _, denied := range app.config.AlwaysDeny {
			if denied == toolName {
				return makeDecision(tools.Deny, "denied by always_deny"), nil
			}
		}

		toolDef, ok := app.toolRegistry.FindToolByName(toolName)
		if !ok {
			return makeDecision(tools.Deny, "unknown tool"), nil
		}

		for _, allowed := range app.config.AlwaysAllow {
			if allowed == toolName {
				return makeDecision(tools.Allow, ""), nil
			}
		}

		// Manual means manual: every tool call asks for approval, with
		// only two exceptions — the explicit always_allow rules above
		// and the always_deny rules (which short-circuit earlier). The
		// old fall-through allowed any non-destructive, non-listed tool
		// (e.g. bash) to run without asking when the permission preset
		// returned Allow, which made "manual" a lie (goal 0.3.29
		// steering finding: manual mode never showed the dialog).
		if app.agentMode == AgentModeManual {
			return makeDecision(tools.Ask, "manual mode — every tool call asks"), nil
		}

		permDecision := app.checkPermissionMode(toolName)
		if permDecision.Behavior == tools.Deny {
			return makeDecision(tools.Deny, permDecision.Message), nil
		}

		needsApproval := permDecision.Behavior == tools.Ask ||
			approval.RequiresApproval(toolName) ||
			strings.HasPrefix(toolName, "mcp_") ||
			(toolDef.Capabilities.IsDestructive != nil && toolDef.Capabilities.IsDestructive(toolInput))
		if needsApproval {
			return makeDecision(tools.Ask, permDecision.Message), nil
		}
		return makeDecision(tools.Allow, ""), nil
	}
}

// logAudit records a tool execution to the audit log.
func (app *App) logAudit(event tools.ToolAuditEvent) error {
	if app.auditLogger == nil {
		return fmt.Errorf("audit logger unavailable")
	}

	sessionID := ""
	personaName := ""
	if app.session != nil {
		sessionID = app.session.ID
		personaName = app.session.Persona
	}
	permissionMode := ""
	if app.config != nil {
		permissionMode = app.config.PermissionMode.String()
	}
	errorText := ""
	if event.Err != nil {
		errorText = event.Err.Error()
	}

	return app.auditLogger.Log(audit.Entry{
		SessionID:      sessionID,
		Event:          event.Event,
		ToolCallID:     event.ToolCallID,
		ToolName:       event.ToolName,
		InputHash:      audit.HashInput(event.Input),
		Approved:       event.Behavior == tools.Allow,
		Decision:       string(event.Behavior),
		DurationMillis: event.DurationMillis,
		Error:          errorText,
		Persona:        personaName,
		PermissionMode: permissionMode,
	})
}

// checkPermissionMode checks tool against permission mode and granular settings.
func (app *App) checkPermissionMode(toolName string) tools.PermissionDecision {
	// Granular toggles checked first: an explicit off is a hard deny.
	granular := app.checkGranularPermissions(toolName)
	if granular.Behavior != tools.Allow {
		return granular
	}

	switch app.config.PermissionMode {
	case config.PermissionReadOnly:
		// An explicitly enabled toggle outranks the preset's deny —
		// the user flipped it in settings, and a setting that does not
		// apply is the lie. The approval flow (interactive/yolo) still
		// gates the command downstream.
		if !isReadOnlyTool(toolName) && !isStateOnlyTool(toolName) && !app.granularAllows(toolName) {
			return tools.PermissionDecision{
				Behavior: tools.Deny,
				Message:  sprintf("Permission denied: %s", toolName),
			}
		}
	case config.PermissionWorkspaceWrite:
		if isDangerousTool(toolName) {
			return tools.PermissionDecision{
				Behavior: tools.Ask,
				Message:  sprintf("Confirm: %s", toolName),
			}
		}
	}
	return tools.PermissionDecision{Behavior: tools.Allow}
}

// isStateOnlyTool reports tools that change only in-session state (the plan
// checklist) and touch no files or shell. Read-only mode permits them so the
// agent can plan before it has write access. Kept apart from isReadOnlyTool
// because plan mode gates on that list. The repeated-read recovery does not
// use it: it reads each tool's Capabilities.IsReadOnly flag (agent/loop_repetition.go).
var stateOnlyTools = []string{"todo_write"}

func isStateOnlyTool(name string) bool {
	return stringSliceContains(stateOnlyTools, name)
}

// granularAllows reports whether the tool maps to a granular toggle
// and that toggle is enabled.
func (app *App) granularAllows(toolName string) bool {
	enabled, mapped := app.granularPermission(toolName)
	return mapped && enabled
}

// granularPermission returns the granular toggle for the tool's class
// and whether the tool maps to one at all.
func (app *App) granularPermission(toolName string) (enabled, mapped bool) {
	switch toolName {
	case "read", "glob", "grep", "search", "ls", "ls_recursive", "find", "web_fetch", "web_search":
		return app.config.PermRead, true
	case "write", "edit":
		return app.config.PermWrite, true
	case "delete", "rm", "mv":
		return app.config.PermDelete, true
	case "bash", "shell", "execute_command":
		return app.config.PermExecute, true
	}
	return false, false
}

// checkGranularPermissions checks individual permission toggles.
func (app *App) checkGranularPermissions(toolName string) tools.PermissionDecision {
	enabled, mapped := app.granularPermission(toolName)
	if mapped && !enabled {
		message := sprintf("%s permission disabled", strings.ToUpper(toolName))
		if toolName == "bash" || toolName == "shell" || toolName == "execute_command" {
			message += ": Settings > Workspace & Permissions > Allow Execute is off. Enable it to permit shell commands; choose manual mode to approve each command. No command was executed. This is an application permission, not evidence of an OS restriction"
		}
		return tools.PermissionDecision{Behavior: tools.Deny, Message: message}
	}
	return tools.PermissionDecision{Behavior: tools.Allow}
}

// effectiveGranularPermissions resolves the effective granular switches from
// explicit config flags or the active permission_mode preset.
func effectiveGranularPermissions(cfg *config.LayeredConfig) (read, write, del, exec bool) {
	if cfg.PermExplicit || cfg.PermRead || cfg.PermWrite || cfg.PermDelete || cfg.PermExecute {
		return cfg.PermRead, cfg.PermWrite, cfg.PermDelete, cfg.PermExecute
	}
	switch cfg.PermissionMode {
	case config.PermissionReadOnly:
		return true, false, false, false
	case config.PermissionWorkspaceWrite:
		return true, true, false, false
	case config.PermissionDangerFullAccess:
		return true, true, true, true
	}
	return false, false, false, false
}

// syncGranularPermissions initializes granular toggles from the active permission mode.
func (app *App) syncGranularPermissions() {
	app.config.PermRead, app.config.PermWrite, app.config.PermDelete, app.config.PermExecute =
		effectiveGranularPermissions(app.config)
}

// handleToolUseStart handles the start of a tool use.
func (app *App) handleToolUseStart(b types.ToolUseBlock, tuiApp *tui.App) {
	tool, ok := app.toolRegistry.FindToolByName(b.Name)
	displayName := b.Name
	activityDesc := ""
	// UserFacingName and GetActivityDescription are optional: several
	// builtin tools (web_fetch, ask, plan, todo, …) define neither, and
	// calling the nil func field panicked the whole turn (recovered at
	// agent.turn.panic in session 4d06abe0 — the tool display name fell
	// back to the raw name, which is exactly right).
	if ok {
		if tool.UserFacingName != nil {
			displayName = tool.UserFacingName(b.Input)
		}
		if tool.GetActivityDescription != nil {
			activityDesc = tool.GetActivityDescription(b.Input)
		}
	}

	tuiApp.Send(tui.AgentToolStartMsg{
		ToolID:       b.ID,
		ToolName:     b.Name,
		DisplayName:  displayName,
		ActivityDesc: activityDesc,
		Input:        b.Input,
	})
}

// validateConfig checks pre-flight configuration before calling LLM.
