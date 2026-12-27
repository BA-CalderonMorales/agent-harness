package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/state"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"slices"
)

func (app *App) initCommandsCore() {
	app.cmdRegistry = commands.NewSlashRegistry()

	app.cmdRegistry.Register("help", "Show available commands",
		commands.HelpHandler(app.cmdRegistry))

	app.cmdRegistry.Register("status", "Show session status",
		commands.StatusHandler(func() string {
			return app.sessionManager.FormatSessionReport()
		}))

	app.cmdRegistry.Register("clear", "Clear the session history",
		commands.ClearHandler(func() error {
			app.session = app.session.Clear()
			app.sessionManager.SetCurrent(app.session)
			if _, err := app.sessionManager.SaveCurrent(); err != nil {
				diag.Error("session.save.clear", err)
			}
			app.refreshTelemetry(app.tuiApp)
			return nil
		}, nil))

	app.cmdRegistry.Register("compact", "Compact session to reduce token usage",
		commands.CompactHandler(func() (string, error) {
			cfg := state.DefaultCompactionConfig()
			if app.client != nil {
				cfg.Summarizer = func(msgs []types.Message) (string, error) {
					return app.summarizeMessages(msgs)
				}
			}
			result := app.session.Compact(cfg)
			app.session = result.CompactedSession
			app.sessionManager.SetCurrent(app.session)
			if _, err := app.sessionManager.SaveCurrent(); err != nil {
				return "", fmt.Errorf("save compacted session: %w", err)
			}
			app.refreshTelemetry(app.tuiApp)
			return sprintf("Compacted: removed %d messages, kept %d", result.RemovedCount, result.KeptCount), nil
		}))

	app.cmdRegistry.Register("cost", "Show token usage and cost",
		commands.CostHandler(func() string {
			if app.costTracker == nil {
				return "Cost tracking is not active."
			}
			return app.costTracker.Summary()
		}))

	app.cmdRegistry.Register("model", "Cycle to the next model; /model <name> picks one, /current-model shows it",
		commands.ModelHandler(
			func() string { return app.session.Model },
			func(m string) error {
				app.session.Model = m
				app.config.Model = m
				app.applyModelContext(m)
				if app.costTracker != nil {
					app.costTracker.SetModel(m)
				}
				app.commitConfigChange()
				app.sessionManager.SetCurrent(app.session)
				if _, err := app.sessionManager.SaveCurrent(); err != nil {
					diag.Error("session.save.model", err)
				}
				app.refreshTelemetry(app.tuiApp)
				// Mirror the settings-delegate path: the composer mode
				// line reads chatModel.model, so the TUI must hear about
				// the switch or it keeps showing the old model.
				if app.tuiApp != nil {
					app.tuiApp.Send(tui.ModelChangedMsg{Model: m})
				}
				return nil
			},
			func() []string {
				items := app.getModelItems()
				names := make([]string, len(items))
				for i, item := range items {
					names[i] = item.ID
				}
				return names
			},
			"/current-model views without cycling; /model <name> picks a specific model",
		))

	app.cmdRegistry.Register("current-model", "Show the current model",
		commands.CurrentModelHandler(func() string { return app.session.Model }))

	app.cmdRegistry.Register("cleanup", "List saved sessions by size/age; delete with --confirm",
		commands.CleanupHandler(
			func() ([]commands.CleanupSession, error) {
				rows, err := app.sessionManager.ListSessionsWithSize()
				if err != nil {
					// Surface the listing failure: the handler turns it
					// into a command error instead of "no sessions".
					return nil, err
				}
				out := make([]commands.CleanupSession, 0, len(rows))
				for _, r := range rows {
					out = append(out, commands.CleanupSession{
						ID:           r.ID,
						UpdatedAt:    r.UpdatedAt,
						MessageCount: r.MessageCount,
						SizeBytes:    r.SizeBytes,
					})
				}
				return out, nil
			},
			func(id string) error {
				// SessionManager.DeleteSession: refuses the active
				// session and keeps the audit trail — never raw
				// os.Remove here.
				return app.sessionManager.DeleteSession(id)
			},
		))

	app.cmdRegistry.Register("effort", "Show or cycle reasoning effort (usage: /effort [low|medium|high])",
		commands.ModelHandler(
			func() string { return app.config.Effort },
			func(e string) error {
				if e == "" {
					e = nextEffort(app.config.Effort)
				} else if !slices.Contains(config.EffortLevels, e) {
					return fmt.Errorf("invalid effort '%s'. Available: low, medium, high", e)
				}
				app.config.Effort = e
				app.commitConfigChange()
				app.rebuildLLMClient()
				if app.tuiApp != nil {
					app.tuiApp.Send(tui.StatusMsg{Text: sprintf("Reasoning effort: %s", e), Type: "success"})
				}
				return nil
			},
			func() []string { return config.EffortLevels },
			"/effort <level> sets it directly (low, medium, high)",
		))

	app.cmdRegistry.Register("export", "Export conversation to file",
		commands.ExportHandler(func(args string) (string, error) {
			return exportSession(app.session, args, app.config.APIKey)
		}))

	app.cmdRegistry.Register("session", "Manage sessions",
		commands.SessionHandler(
			func() string {
				sessions, unreadable, err := app.sessionManager.ListSessionsWithIssues()
				if err != nil {
					return sprintf("Failed to list sessions: %v", err)
				}
				result := formatSessionList(sessions, app.session.ID)
				if unreadable > 0 {
					result += sprintf("\nWarning: %d saved session(s) could not be read; readable sessions are still shown.", unreadable)
				}
				return result
			},
			func(id string) error {
				loaded, err := app.sessionManager.LoadSession(id)
				if err != nil {
					return err
				}
				app.session = loaded
				rebuildRecord(loaded)
				app.sessionManager.SetCurrent(loaded)
				return nil
			},
		))

	app.cmdRegistry.Register("plan", "Toggle plan mode (outline before executing)",
		commands.PlanHandler(
			func() bool { return app.planMode },
			func(enabled bool) string {
				app.planMode = enabled
				if enabled {
					return "Plan mode enabled. Agent will outline steps before executing."
				}
				return "Plan mode disabled. Agent will execute directly."
			},
		))

	app.cmdRegistry.Register("mode", "Set or cycle the agent mode (manual/auto/plan/chat)",
		func(args string) (string, error) {
			var target agentMode
			switch strings.TrimSpace(args) {
			case "":
				target = agentMode(tui.NextDisplayMode(string(app.agentMode)))
			case "manual":
				target = AgentModeManual
			case "auto":
				target = AgentModeAuto
			case "plan":
				target = AgentModePlan
			case "chat":
				target = AgentModeChat
			default:
				return "", fmt.Errorf("unknown mode %q: want manual, auto, plan, or chat", args)
			}
			app.applyAgentMode(target)
			if app.tuiApp != nil {
				app.tuiApp.SetAgentMode(string(target))
			}
			return agentModeDescription(target), nil
		})

	app.cmdRegistry.Register("modes", "List agent modes, marking the active one",
		func(args string) (string, error) {
			var b strings.Builder
			for _, m := range []agentMode{AgentModeManual, AgentModeAuto, AgentModePlan, AgentModeChat} {
				marker := "  "
				if m == app.agentMode {
					marker = "→ "
				}
				fmt.Fprintf(&b, "%s%s\n", marker, agentModeDescription(m))
			}
			return strings.TrimSuffix(b.String(), "\n"), nil
		})

	app.cmdRegistry.Register("theme", "Cycle to the next theme, or set one by name",
		func(args string) (string, error) {
			name := strings.TrimSpace(args)
			if name == "" {
				// Bare /theme cycles: the next palette in the catalog,
				// wrapping — the list is one /theme away by name.
				names := tui.ThemeNames()
				if len(names) == 0 {
					return "", fmt.Errorf("no themes available")
				}
				current := app.config.Theme
				if current == "" {
					current = "default"
				}
				next := names[0]
				for i, t := range names {
					if t == current {
						next = names[(i+1)%len(names)]
						break
					}
				}
				name = next
			}
			applied := false
			if app.tuiApp != nil {
				applied = app.tuiApp.ApplyTheme(name)
			} else {
				// Headless registry (tests, non-TUI hosts): the palette
				// swap still applies; only the caret repaint is skipped.
				applied = tui.ApplyTheme(name)
			}
			if !applied {
				return "", fmt.Errorf("unknown theme %q: try /theme for the list", name)
			}
			theme, _ := tui.LookupTheme(name)
			app.config.Theme = theme.Name
			app.commitConfigChange()
			return sprintf("Theme set to %s", theme.Name), nil
		})

	registerDiagnoseCommand(app)
	registerFeedbackCommand(app)

	app.cmdRegistry.Register("memory", "Show system prompt and context state",
		commands.MemoryHandler(func() string {
			return app.getMemoryInfo()
		}))

	app.cmdRegistry.Register("limit", "Show or set the session tool-call limit",
		commands.LimitHandler(
			func() int {
				if app.session != nil {
					return app.session.ToolLimit
				}
				return 0
			},
			func(n int) error {
				app.session.ToolLimit = n
				app.session.UpdatedAt = time.Now()
				app.session.Version++
				app.sessionManager.SetCurrent(app.session)
				_, err := app.sessionManager.SaveCurrent()
				return err
			},
		))

	app.cmdRegistry.Register("init", "Initialize project with standard files",
		commands.InitHandler(func(projectType string) (string, error) {
			return app.initProject(projectType)
		}))

}
