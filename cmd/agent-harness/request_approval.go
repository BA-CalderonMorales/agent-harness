package main

import (
	"context"
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"sync"
	"time"
)

var activeTurnContexts sync.Map // map[*App]context.Context

func beginApprovalTurn(app *App, ctx context.Context) { activeTurnContexts.Store(app, ctx) }
func endApprovalTurn(app *App)                        { activeTurnContexts.Delete(app) }
func approvalTurnContext(app *App) context.Context {
	if value, ok := activeTurnContexts.Load(app); ok {
		if ctx, ok := value.(context.Context); ok && ctx != nil {
			return ctx
		}
	}
	return context.Background()
}

func (app *App) setSessionAutoApproved(enabled bool, tuiApp *tui.App) {
	app.approvalMu.Lock()
	app.sessionAutoApproved = enabled
	app.approvalMu.Unlock()
	if tuiApp != nil {
		tuiApp.Send(tui.SessionAutoApprovedMsg{Enabled: enabled})
	}
}

func (app *App) isSessionAutoApproved() bool {
	app.approvalMu.Lock()
	defer app.approvalMu.Unlock()
	return app.sessionAutoApproved
}

// requestCommandApproval requests user approval for a command.
// Returns the decision and, for rejections, the optional free-text note
// the user attached ("Reject + Suggest") — the agent reads it as the
// deny reason and can adapt instead of retrying blind.
func (app *App) requestCommandApproval(toolName, command string, toolInput map[string]any) (approval.Decision, string, error) {
	if app.tuiApp == nil {
		return approval.DecisionReject, "", fmt.Errorf("TUI not available")
	}

	// Parallel tools share one dialog. Keep each prompt paired with its answer.
	ctx := approvalTurnContext(app)
	app.approvalMu.Lock()
	defer app.approvalMu.Unlock()
	if err := ctx.Err(); err != nil {
		return approval.DecisionReject, "", err
	}

	// Session-wide auto-approval (in-memory only; global settings unchanged).
	if app.sessionAutoApproved {
		app.tuiApp.Send(tui.StatusMsg{
			Text: sprintf("Auto-approved (session): %s", truncateRunes(command, 60)),
			Type: "info",
		})
		return approval.DecisionApprove, "", nil
	}

	// "Approve All" memory: the exact command was already approved this
	// session — don't ask again.
	if app.approvedCommands[command] {
		app.tuiApp.Send(tui.StatusMsg{
			Text: sprintf("Auto-approved (Approve All): %s", truncateRunes(command, 60)),
			Type: "info",
		})
		return approval.DecisionApprove, "", nil
	}

	cmdID := generateUUID()
	isDestructive := checkDestructive(toolName, command)

	preview := app.buildCommandPreview(toolName, toolInput)

	req := approval.NewApprovalRequest(approval.CommandInfo{
		ID:            cmdID,
		ToolName:      toolName,
		DisplayName:   toolName,
		Command:       command,
		Description:   approval.FormatCommandForDisplay(toolName, command),
		Preview:       preview,
		IsDestructive: isDestructive,
		Timestamp:     time.Now(),
	}, ctx)

	app.tuiApp.Send(tui.ApprovalRequestMsg{Request: req, Input: toolInput})

	select {
	case decision := <-req.Response:
		// Cancellation also sends a rejection. Both select arms may be ready.
		if err := req.Context.Err(); err != nil {
			return approval.DecisionReject, "", err
		}
		if decision == approval.DecisionApproveSession {
			app.sessionAutoApproved = true
			app.tuiApp.Send(tui.SessionAutoApprovedMsg{Enabled: true})
			app.tuiApp.Send(tui.AgentSystemNoteMsg{
				Text: "Session auto-approval enabled — future commands in this session will run without prompting (global settings unchanged).",
			})
			return approval.DecisionApprove, "", nil
		}
		if decision == approval.DecisionApproveAll {
			app.approvedCommands[command] = true
			app.tuiApp.Send(tui.StatusMsg{
				Text: "Same command won't ask again this session (Approve All).",
				Type: "info",
			})
			return approval.DecisionApprove, "", nil
		}
		return decision, req.Note, nil
	case <-req.Context.Done():
		return approval.DecisionReject, "", req.Context.Err()
	}
}

// truncateRunes shortens s to at most n runes with an ellipsis.
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// checkDestructive determines if a command is destructive.

// generateUUID generates a simple timestamp-based UUID.
func generateUUID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
