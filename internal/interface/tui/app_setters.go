package tui

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	tea "github.com/charmbracelet/bubbletea"
)

func (a *App) AddMessage(role, content string) {
	a.chatModel.AddMessage(role, content)
}

// SetInput sets the chat input text.
// SetReducedMotion turns the app's animation off. The information every
// animated element carries (the elapsed clock, the current beat) stays;
// only the movement goes.
func (a *App) SetReducedMotion(reduced bool) {
	a.reducedMotion = reduced
	a.chatModel.SetReducedMotion(reduced)
}

// SetLoopTrack opts the chat chrome into the Ask/Plan/Review/Try track.
// Off by default; the environment flag is the feature gate.
func (a *App) SetLoopTrack(enabled bool) {
	a.chatModel.SetLoopTrack(enabled)
}

func (a *App) SetInput(text string) {
	a.chatModel.SetInput(text)
}

// GetInput returns the current chat input.
func (a *App) GetInput() string {
	return a.chatModel.GetInput()
}

// ClearInput clears the chat input.
func (a *App) ClearInput() {
	a.chatModel.ClearInput()
}

// SetChatMessages replaces the visible chat transcript with session messages.
func (a *App) SetChatMessages(messages []types.Message) {
	a.chatModel.SetMessages(messages)
}

// RemoveLastUserMessage removes the most recent user message from chat display.
func (a *App) RemoveLastUserMessage() {
	a.chatModel.RemoveLastUserMessage()
}

// QueueSteer adds a message to the steer queue for auto-submission after the
// current agent turn completes.
func (a *App) QueueSteer(text string) {
	a.chatModel.QueueSteer(text)
}

// SetThinking sets the thinking state.
func (a *App) SetThinking(thinking bool, text string) {
	a.chatModel.SetThinking(thinking, text)
}

// SetThinkingText updates the live reasoning preview without resetting
// the thinking timer.
func (a *App) SetThinkingText(text string) {
	a.chatModel.SetThinkingText(text)
}

// ShowStatus shows a status message. Error details can carry values the
// user typed or a config layer supplied, so the flash gets the same
// terminal filter as transcript text.
func (a *App) ShowStatus(text string, statusType string) {
	a.statusMessage = SanitizeTerminalText(text)
	a.statusType = statusType
	a.statusGen++
}

// flashCopyStatus reports a 'y' copy: which record went to the
// clipboard, or that the clipboard was unreachable (no tool and no
// OSC 52 support — nothing was silently lost).
func (a *App) flashCopyStatus(label string, ok bool) {
	switch {
	case ok && label != "":
		a.ShowStatus(fmt.Sprintf("Copied %s to clipboard", label), "success")
	case ok:
		a.ShowStatus("Copied to clipboard", "success")
	default:
		a.ShowStatus("Clipboard unavailable — nothing copied", "error")
	}
}

// statusFlashCmd schedules the expiry of the current status: statuses
// are hints, not state — they clear after 3s unless replaced.
func (a App) statusFlashCmd() tea.Cmd {
	gen := a.statusGen
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return clearStatusMsg{generation: gen}
	})
}

// RefreshSessions refreshes the sessions list.
func (a *App) RefreshSessions(sessions []SessionInfo) {
	a.sessionsModel.SetSessions(sessions)
	a.homeModel.SetSessions(sessions)
}

// SetSettings sets the settings list.
func (a *App) SetSettings(settings []Setting) {
	a.settingsModel.SetSettings(settings)
}

// SetModels sets the available models for the model picker.
func (a *App) SetModels(models []ModelItem) {
	a.modelPicker.SetModels(models)
}

// SetChatModel sets the current model name for display in the status bar.
func (a *App) SetChatModel(model string) {
	if a.chatModel.model != model {
		a.localReply = ""
	}
	a.chatModel.SetModel(model)
}

// SetAgentMode forwards the agent mode chip to the chat composer.
func (a *App) SetAgentMode(mode string) {
	a.chatModel.SetAgentMode(mode)
}

// SetSessionAutoApproved updates the in-memory session approval badge on Chat and Home.
func (a *App) SetSessionAutoApproved(enabled bool) {
	a.chatModel.SetSessionAutoApproved(enabled)
	a.homeModel.SetSessionAutoApproved(enabled)
}

// SetHardwareInfo forwards detected machine info and current model fit badge to Home.
func (a *App) SetHardwareInfo(summary, fitBadge string) {
	a.homeModel.SetHardwareInfo(summary, fitBadge)
}

// SetProjectsDelegate wires user actions from the Projects tab to the host app.
func (a *App) SetProjectsDelegate(d ProjectsDelegate) {
	a.projectsModel.SetDelegate(d)
}

// RefreshProjects updates the Projects tab's entries.
func (a *App) RefreshProjects(entries []ProjectEntry) {
	a.projectsModel.SetProjects(entries)
}

// SetRuntimeContext sets compact runtime metadata for the bottom status line.
func (a *App) SetRuntimeContext(provider, effortProfile, workspacePath string) {
	if a.provider != provider {
		a.localReply = ""
	}
	a.provider = provider
	a.effortProfile = effortProfile
	a.workspacePath = workspacePath
	if workspacePath != "" {
		a.workspaceName = filepath.Base(workspacePath)
	}
	a.chatModel.SetProvider(provider)
	a.chatModel.SetEffort(effortProfile)
	a.homeModel.SetProvider(provider)
}

// SetTelemetry pushes context-usage and cost numbers for the bottom bar.
func (a *App) SetTelemetry(estTokens, contextLen int, cost float64) {
	a.estTokens = estTokens
	a.contextLen = contextLen
	a.costTotal = cost
}

// syncComposerContext refreshes the chat mode line from the app-level
// runtime context so the visible mode · model · provider · effort always
// reflects the active configuration. Some paths (login wizard, message
// events) skip the client rebuild that normally pushes this state.
func (a *App) syncComposerContext() {
	a.chatModel.SetProvider(a.provider)
	a.chatModel.SetEffort(a.effortProfile)
}

// logSystemMessage records a conversation-visible system note: it lands
// exactly once as the first note of the chat transcript. The durable
// copy is the diagnostics stream (the Logs tab) — callers mirror there
// with a site and level.
func (a *App) logSystemMessage(text string) {
	if text == "" {
		return
	}
	// Dedupe against the chat-head note: repeated provider probes must
	// not stack identical lines.
	if len(a.chatModel.messages) > 0 && a.chatModel.messages[0].Role == "system" && a.chatModel.messages[0].Content == text {
		return
	}

	a.chatModel.PrependSystemNote(text)
}

// SetChatPersona sets the current persona for contextual UI behavior.
func (a *App) SetChatPersona(persona string) {
	a.chatModel.SetPersona(persona)
}

// SetProjectInfo updates the home dashboard project context.
func (a *App) SetProjectInfo(info ProjectInfo) {
	a.homeModel.SetProjectInfo(info)
}

func (a *App) SetMachineHint(hint string) { a.homeModel.machine = hint; a.loginDialog.machine = hint }

func (a *App) SetHomeStatus(model, permissionMode, persona string, estimatedTokens int) {
	a.homeModel.SetStatus(model, permissionMode, persona, estimatedTokens)
}

// SetCommandCompletions sets available slash commands for inline autocomplete.
func (a *App) SetCommandCompletions(commands []string) {
	a.chatModel.SetCommandCompletions(commands)
}

// SetCommandDescriptions feeds the inline suggestion dropdown the same
// description source /help uses.
func (a *App) SetCommandDescriptions(descriptions map[string]string) {
	a.chatModel.SetCommandDescriptions(descriptions)
}

// SetCommands sets available slash commands for the command palette.
func (a *App) SetCommands(commands []CommandInfo) {
	a.commandPalette.SetCommands(commands)
}

// handlePaletteSelection handles a command selected from the palette.
// Commands with no arguments are executed immediately via UserCommandMsg.
// /model with no args opens the model picker.
// Everything else is inserted into the input with a trailing space.
func (a *App) handlePaletteSelection(selected *commandInfo) (App, tea.Cmd) {
	cmdName := selected.Command

	if cmdName == "/model" && selected.Args == "" {
		a.modelPicker.Open(a.width, a.height)
		return *a, nil
	}

	noArgCommands := map[string]bool{
		"/help":          true,
		"/status":        true,
		"/clear":         true,
		"/compact":       true,
		"/cost":          true,
		"/diff":          true,
		"/version":       true,
		"/config":        true,
		"/workspace":     true,
		"/quit":          true,
		"/current-model": true,
		"/reset":         true,
		"/agents":        true,
		"/skills":        true,
		"/settings":      true,
	}

	if selected.Args == "" || noArgCommands[cmdName] {
		a.chatModel.AddMessage("user", cmdName)
		return *a, func() tea.Msg {
			return UserCommandMsg{Command: cmdName}
		}
	}

	a.chatModel.SetInput(cmdName + " ")
	return *a, nil
}

// SetHomeTagline updates the workspace introduction shown on Home.
func (a *App) SetHomeTagline(tagline string) {
	a.homeModel.tagline = tagline
}
