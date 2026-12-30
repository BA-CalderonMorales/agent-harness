package main

import (
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

// initCommandsForTUI re-registers commands that need TUI integration.
func (app *App) initCommandsForTUI(tuiApp *tui.App) {
	app.cmdRegistry.Register("clear", "Clear the session history",
		commands.ClearHandler(
			func() error {
				app.session = app.session.Clear()
				app.sessionManager.SetCurrent(app.session)
				app.setSessionAutoApproved(false, tuiApp)
				return nil
			},
			func(msg string) {
				tuiApp.Send(tui.ClearChatMsg{FollowUpMsg: msg})
			},
		))

	app.cmdRegistry.Register("steer", "Queue a message for current turn",
		commands.SteerHandler(func(msg string) {
			if msg != "" {
				tuiApp.QueueSteer(msg)
				tuiApp.Send(tui.StatusMsg{Text: sprintf("Queued steer message: %s", msg), Type: "info"})
			}
		}))

	approveSessionHandler := func(args string) (string, error) {
		switch strings.ToLower(strings.TrimSpace(args)) {
		case "off", "false", "0", "reset", "ask":
			app.setSessionAutoApproved(false, tuiApp)
			return "Session auto-approval disabled — commands will prompt again.", nil
		default:
			app.setSessionAutoApproved(true, tuiApp)
			return "Session auto-approval enabled — future commands in this session will run without prompting (global settings unchanged).", nil
		}
	}
	app.cmdRegistry.Register("approve-all", "Approve all commands for this session (pass 'off' to revoke)", approveSessionHandler)
	app.cmdRegistry.Register("trust", "Alias for /approve-all (session-only auto-approval)", approveSessionHandler)
	app.cmdRegistry.Register("projects", "List projects (or press 6 for the Projects tab)", func(_ string) (string, error) {
		return app.handleProjectSlashCommand("", tuiApp)
	})
	app.cmdRegistry.Register("project", "Manage projects: /project [new <name> | add <name> | remove]", func(args string) (string, error) {
		return app.handleProjectSlashCommand(args, tuiApp)
	})
}

// requireGitRepo returns an error if the app is not inside a git repository.
