package main

import (
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

func TestRequestCommandApprovalSessionWideAndSlashCommands(t *testing.T) {
	tuiApp := tui.NewApp()
	app := &App{
		tuiApp:           tuiApp,
		approvedCommands: make(map[string]bool),
		cmdRegistry:      commands.NewSlashRegistry(),
	}
	app.initCommandsForTUI(tuiApp)

	// Enable via /approve-all and verify a second distinct command bypasses prompting.
	msg, handled, err := app.cmdRegistry.Handle("/approve-all")
	if err != nil || !handled || msg == "" {
		t.Fatalf("/approve-all -> msg=%q handled=%v err=%v", msg, handled, err)
	}
	if !app.isSessionAutoApproved() {
		t.Fatal("expected sessionAutoApproved=true after /approve-all")
	}

	decision, _, err := app.requestCommandApproval("bash", "echo first", nil)
	if err != nil || decision != approval.DecisionApprove {
		t.Fatalf("first cmd: decision=%v err=%v", decision, err)
	}
	decision, _, err = app.requestCommandApproval("bash", "echo second-distinct-cmd", nil)
	if err != nil || decision != approval.DecisionApprove {
		t.Fatalf("second distinct cmd: decision=%v err=%v", decision, err)
	}

	// Revoke via /trust off.
	_, handled, err = app.cmdRegistry.Handle("/trust off")
	if err != nil || !handled {
		t.Fatalf("/trust off -> handled=%v err=%v", handled, err)
	}
	if app.isSessionAutoApproved() {
		t.Fatal("expected sessionAutoApproved=false after /trust off")
	}
}
