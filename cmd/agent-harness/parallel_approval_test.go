package main

import (
	"context"
	"testing"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

func TestParallelReadsRespectFirstApproveAll(t *testing.T) {
	app := &App{tuiApp: tui.NewApp(), approvedCommands: make(map[string]bool)}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	beginApprovalTurn(app, ctx)
	defer endApprovalTurn(app)
	defer cancel()

	// Get the TUI's listener before starting the concurrent reads.
	_, listen := app.tuiApp.Update(tui.ToolExecutingMsg{ToolName: "read", ToolID: "test"})
	prompt := make(chan tui.ApprovalRequestMsg, 1)
	go func() { prompt <- listen().(tui.ApprovalRequestMsg) }()
	results := make(chan approval.Decision, 2)
	for range 2 {
		go func() {
			decision, _, _ := app.requestCommandApproval("read", "file_path=names.py", map[string]any{"file_path": "names.py"})
			results <- decision
		}()
	}
	select {
	case msg := <-prompt:
		msg.Request.Respond(approval.DecisionApproveAll)
	case <-ctx.Done():
		t.Fatal("no approval prompt")
	}
	for range 2 {
		if decision := <-results; decision != approval.DecisionApprove {
			t.Fatalf("second read must honor the first decision, got %v", decision)
		}
	}
}
