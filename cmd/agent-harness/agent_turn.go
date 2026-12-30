package main

import (
	"context"
	"errors"
	"fmt"
	agentloop "github.com/BA-CalderonMorales/agent-harness/internal/agent/loop"
	"github.com/BA-CalderonMorales/agent-harness/internal/agent/prompt"
	agentusage "github.com/BA-CalderonMorales/agent-harness/internal/agent/usage"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
	"strings"
	"time"
)

// handleAgentLoopAsync runs the full agent loop asynchronously.
//
// The turn runs on its own goroutine — outside the TUI's Update/View
// recover nets — so a panic here kills the whole program (bubbletea
// catches goroutine panics and exits). A turn that panics must cost
// the turn, not the session: the recover degrades the panic to an
// error message in the transcript and a diagnostics entry.
func (app *App) handleAgentLoopAsync(input string, tuiApp *tui.App) {
	defer func() {
		if r := recover(); r != nil {
			diag.Panic("agent.turn.panic", r)
			tuiApp.Send(tui.AgentErrorMsg{
				Error:     fmt.Errorf("internal error recovered (site: agent.turn.panic). Trace: ~/.agent-harness/logs"),
				Timestamp: time.Now(),
			})
		}
	}()
	app.runAgentTurn(input, tuiApp)
}

func (app *App) runAgentTurn(input string, tuiApp *tui.App) {
	// PRE-FLIGHT: Check common config issues before calling LLM
	if err := app.validateConfig(); err != nil {
		tuiApp.Send(tui.AgentErrorMsg{Error: err, Timestamp: time.Now()})
		return
	}

	target := tui.ReplyTarget{Provider: app.config.Provider, Model: app.session.Model, Endpoint: app.config.EndpointURL}
	tuiApp.Send(tui.AgentStartMsg{Timestamp: time.Now()})
	turnStarted := time.Now()
	// Show connecting state so user knows something is happening
	tuiApp.Send(tui.AgentConnectingMsg{Endpoint: app.config.Provider})

	sysPrompt, turnTools, maxOutput := app.turnProfile(input)
	promptTokens := prompt.EstimatePromptTokens(sysPrompt, turnTools)
	maxOutput = fitOutputBudget(app.config.ContextLength, promptTokens, app.session.EstimateTokens(), maxOutput)
	diag.Infof("agent.turn.request", "provider=%s model=%s system_chars=%d tools=%d prompt_tokens=%d max_output=%d", app.config.Provider, app.session.Model, len(sysPrompt), len(turnTools), promptTokens, maxOutput)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	beginApprovalTurn(app, ctx)
	defer endApprovalTurn(app)

	tuiApp.SetAgentCancelFunc(cancel)
	defer tuiApp.SetAgentCancelFunc(nil)
	canUseTool := app.createToolPermissionFunc(tuiApp)

	toolCtx := tools.Context{
		Options: tools.Options{
			MainLoopModel: target.Model,
			Tools:         turnTools,
			Debug:         false,
		},
		AbortController:   ctx,
		RequireCanUseTool: true,
	}
	toolCtx.SubAgentQuery = func(prompt string, agentType string) (string, error) {
		return app.runDelegatedAgent(ctx, prompt, agentType, toolCtx, canUseTool)
	}
	if tuiApp != nil {
		toolCtx.AskUser = app.requestUserQuestion
	}

	// The record compaction lab's gate lives in the agent loop (seedRecord);
	// this only forwards the user's choice.
	params := agentloop.QueryParams{
		Messages:         app.session.Messages,
		Record:           app.session.Record,
		RecordCompaction: app.config.LabEnabled(config.LabRecordCompaction),
		SystemPrompt:     sysPrompt,
		CanUseTool:       canUseTool,
		ToolUseContext:   toolCtx,
		MaxOutputTokens:  maxOutput,
		Temperature:      app.config.Temperature,
		TemperatureSet:   app.config.TemperatureSet,
		ReasoningEffort:  app.config.Effort,
		// The session-scoped /limit knob overrides the loop default.
		MaxToolCalls: app.session.ToolLimit,
		PromptTokens: promptTokens,
	}

	stream, err := app.loop.Query(ctx, params)
	if err != nil {
		tuiApp.Send(tui.AgentErrorMsg{Target: target, Error: err, Timestamp: time.Now()})
		return
	}

	var responseText strings.Builder
	// requestText is the prose streamed for the current provider
	// request. The final StreamMessage repeats that prose; comparing
	// the two lets the TUI render deltas without duplicating the
	// assembled message, while still falling back for providers that
	// never emit deltas.
	var requestText strings.Builder
	// announcedTools carries calls already reported by the transient
	// StreamToolUse event, so the final message does not open a second
	// row for the same call.
	announcedTools := map[string]bool{}
	toolCallCount := 0
	var persistenceErr error
	var terminal *types.StreamTerminal
	settlementSent := false
	firstOutput := false

	for event := range stream {
		// Keep draining after a persistence failure so the producer can close
		// cleanly, but do not apply or report later events as a successful turn.
		if persistenceErr != nil {
			continue
		}

		switch e := event.(type) {
		case types.StreamRequestStart:
			requestText.Reset()
		case types.StreamTextDelta:
			if e.Text == "" {
				break
			}
			if !firstOutput && strings.TrimSpace(e.Text) != "" {
				firstOutput = true
				diag.Infof("agent.turn.first_output", "first text after %s", time.Since(turnStarted).Round(time.Millisecond))
			}
			tuiApp.Send(tui.AgentChunkMsg{Text: e.Text, Timestamp: time.Now()})
			responseText.WriteString(e.Text)
			requestText.WriteString(e.Text)
		case types.StreamToolUse:
			if !announcedTools[e.Block.ID] {
				app.handleToolUseStart(e.Block, tuiApp)
				announcedTools[e.Block.ID] = true
			}
		case types.ProgressMessage:
			// Progress is temporary tool activity, never model speech or
			// session evidence. Strip terminal controls from server messages.
			text := strings.Join(strings.Fields(tui.SanitizeANSI(fmt.Sprint(e.Data))), " ")
			tuiApp.Send(tui.StatusMsg{Text: text, Type: "info"})
		case types.StreamContextCompacted:
			// Persist the exact message snapshot used by subsequent model
			// requests without replacing persona, plan mode, or session identity.
			app.session.Messages = append([]types.Message(nil), e.Messages...)
			app.session.UpdatedAt = time.Now()
			app.session.Version++
			app.sessionManager.SetCurrent(app.session)
			if _, err := app.sessionManager.SaveCurrent(); err != nil {
				persistenceErr = fmt.Errorf("persist compacted session: %w", err)
				cancel()
				tuiApp.Send(tui.AgentErrorMsg{Target: target,
					Error:     persistenceErr,
					Timestamp: time.Now(),
				})
			} else if e.Notice != "" {
				tuiApp.Send(tui.StatusMsg{Text: e.Notice, Type: "info"})
			}
		case types.StreamThinking:
			// Reasoning preview: update the badge text without touching
			// the thinking timer (SetThinking would reset the clock on
			// every reasoning delta). Rides the channel: the chat model
			// must only be touched on the event loop.
			tuiApp.Send(tui.AgentThinkingMsg{Text: e.Text})
		case types.StreamMessage:
			// System-role notices (tool-call limit, loop detection) are
			// loop announcements, not model speech: they must render as
			// system messages. Streaming them as AgentChunkMsg made a
			// fake assistant bubble out of "[Tool loop detected...]".
			if e.Message.Role == types.RoleSystem {
				for _, block := range e.Message.Content {
					if tb, ok := block.(types.TextBlock); ok && tb.Text != "" {
						tuiApp.Send(tui.AgentSystemNoteMsg{Text: tb.Text})
					}
				}
				break
			}
			alreadyStreamed := streamedTextMatches(e.Message, requestText.String())
			for _, block := range e.Message.Content {
				switch b := block.(type) {
				case types.TextBlock:
					if alreadyStreamed {
						break
					}
					if !firstOutput && strings.TrimSpace(b.Text) != "" {
						firstOutput = true
						diag.Infof("agent.turn.first_output", "first text after %s", time.Since(turnStarted).Round(time.Millisecond))
					}
					tuiApp.Send(tui.AgentChunkMsg{
						Text:      b.Text,
						Timestamp: time.Now(),
					})
					responseText.WriteString(b.Text)
				case types.ToolUseBlock:
					toolCallCount++
					if !announcedTools[b.ID] {
						app.handleToolUseStart(b, tuiApp)
						announcedTools[b.ID] = true
					}
				case types.ToolResultBlock:
					tuiApp.Send(tui.AgentToolDoneMsg{
						ToolID:  b.ToolUseID,
						Success: !b.IsError,
						Output:  fmt.Sprintf("%v", b.Content),
					})
				}
			}
			app.session.AddMessage(e.Message)
			app.recordMessage(e.Message)
			app.sessionManager.SetCurrent(app.session)
			if _, err := app.sessionManager.SaveCurrent(); err != nil {
				diag.Error("session.save.turn", err)
			}
		case types.StreamError:
			// Esc cancels the turn context; the loop reports that as a
			// provider error. The TUI already owns the cancellation notice,
			// so rendering "Error: context canceled" on top of it reads as a
			// second, contradictory failure.
			if userCancelled(ctx) {
				break
			}
			// The pane shows the actionable summary; the Logs tab keeps
			// the full provider sentence and limit metadata for diagnosis.
			diag.Errorf("provider.stream", "%v", e.Error)
			if !settlementSent {
				tuiApp.Send(tui.AgentErrorMsg{Target: target, Error: e.Error, Timestamp: time.Now()})
				settlementSent = true
			}
		case types.StreamTerminal:
			terminal = &e
		}
	}

	if persistenceErr != nil {
		return
	}
	if userCancelled(ctx) {
		diag.Infof("agent.turn.cancelled", "cancelled by user after %s", time.Since(turnStarted).Round(100*time.Millisecond))
		return
	}
	if terminal == nil {
		terminal = &types.StreamTerminal{Reason: string(agentloop.TerminalReasonError), Error: fmt.Errorf("agent stream ended without a terminal event")}
	}
	if terminal.Reason != string(agentloop.TerminalReasonComplete) {
		if !settlementSent {
			err := terminal.Error
			if err == nil {
				err = fmt.Errorf("agent turn ended: %s", terminal.Reason)
			}
			diag.Errorf("provider.turn", "%v", err)
			tuiApp.Send(tui.AgentErrorMsg{Target: target, Error: err, Timestamp: time.Now()})
		}
		return
	}

	// Feed provider-reported usage into the cost tracker, then close the turn.
	var turnOutputTokens int
	var turnDecodeTPS float64
	if app.loop != nil {
		usage := app.loop.LastTokenUsage()
		turnOutputTokens = usage.OutputTokens
		turnDecodeTPS = usage.DecodeTPS
		app.costTracker.AddToCurrentTurn(agentusage.TokenUsage{
			InputTokens:              usage.InputTokens,
			OutputTokens:             usage.OutputTokens,
			CacheReadInputTokens:     usage.CacheReadInputTokens,
			CacheCreationInputTokens: usage.CacheCreationInputTokens,
		})
	}
	if turnDecodeTPS <= 0 && turnOutputTokens >= 4 {
		if secs := time.Since(turnStarted).Seconds(); secs >= 0.15 {
			turnDecodeTPS = float64(turnOutputTokens) / secs
		}
	}
	app.costTracker.CompleteTurn()
	app.refreshTelemetry(tuiApp)

	tuiApp.Send(tui.AgentDoneMsg{
		Target:       target,
		FullResponse: responseText.String(),
		ToolCalls:    toolCallCount,
		OutputTokens: turnOutputTokens,
		DecodeTPS:    turnDecodeTPS,
		Timestamp:    time.Now(),
	})

	// Turn lifecycle lands in the diagnostics stream: one INFO line per
	// completed turn is the spine of the Logs tab's story.
	diag.Infof("agent.turn.complete", "turn finished in %s (%d tool calls, %d chars)",
		time.Since(turnStarted).Round(100*time.Millisecond), toolCallCount, responseText.Len())

	// Auto-save check: notices land in the chat pane + Settings system
	// log (deduped, once), never in the footer.
	if app.session.Turns%5 == 0 {
		if path, err := app.sessionManager.SaveCurrent(); err == nil {
			tuiApp.Send(tui.SessionsRefreshedMsg{
				Sessions:   app.getSessionInfos(),
				Notice:     sprintf("Auto-saved to %s", path),
				NoticeType: "info",
			})
		}
	}
}

// userCancelled reports the Esc path: the turn context was canceled by
// the user, not by a provider deadline or an internal failure.
func userCancelled(ctx context.Context) bool {
	return errors.Is(ctx.Err(), context.Canceled)
}

// createToolPermissionFunc creates the permission checking function for tools.

// streamedTextMatches reports whether a message's prose repeats exactly
// what was already streamed for this request. Providers emit deltas and
// then the assembled message; the TUI must not show the answer twice. An
// empty stream falls through to the message blocks, so a provider that
// never streams deltas still renders its answer.
func streamedTextMatches(message types.Message, streamed string) bool {
	var text strings.Builder
	for _, block := range message.Content {
		if tb, ok := block.(types.TextBlock); ok {
			text.WriteString(tb.Text)
		}
	}
	return text.Len() > 0 && text.String() == streamed
}
