package tui

import (
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
)

// Update processes messages. The receiver is a pointer so the model's
// identity survives every update: cmd-side handlers (wizard, delegates)
// hold *App references and mutate them expecting the changes to render.
// With a value receiver those mutations landed on the pre-update copy
// and vanished — the /login wizard's messages never appeared. Value
// sub-models that return fresh copies (handleKeys, resize) are copied
// back into the live model with *a = next.
func (a *App) Update(msg tea.Msg) (model tea.Model, cmd tea.Cmd) {
	// Defensive: recover from any panic during update to prevent total app
	// crash. The named returns are the point: a recovered panic otherwise
	// leaves the zero values behind, and bubbletea then dereferences a nil
	// model right after Update returns (a second, confusing crash).
	defer func() {
		if r := recover(); r != nil {
			diag.Panic("tui.app_update", r)
			// Durable + visible: the panic site is in the diagnostics
			// log, and the transcript says so — a silently-swallowed
			// panic is a bug report nobody can reproduce.
			a.chatModel.AddMessage("system", "Internal error recovered (site: tui.app_update). Trace: ~/.agent-harness/logs")
			model = a
			cmd = nil
		}
	}()

	if cmd, handled := a.handleLoginLinkMessage(msg); handled {
		return a, cmd
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	// -------------------------------------------------------------------------
	// Global keys (dispatched in app_keys.go)
	// -------------------------------------------------------------------------
	case tea.KeyMsg:
		var cmd tea.Cmd
		var handled bool
		next, cmd, handled := a.handleKeys(msg)
		*a = next
		if handled {
			return a, cmd
		}
		cmds = append(cmds, cmd)

	// -------------------------------------------------------------------------
	// Window resize (propagated in app_keys.go)
	// -------------------------------------------------------------------------
	case tea.WindowSizeMsg:
		next, cmd := a.resize(msg.Width, msg.Height)
		*a = next
		if a.showHelp {
			a.helpModel.Open(msg.Width, msg.Height, "")
		}
		return a, cmd

	// -------------------------------------------------------------------------
	// Status messages
	// -------------------------------------------------------------------------
	case StatusMsg:
		a.statusMessage = SanitizeTerminalText(msg.Text)
		a.statusType = msg.Type
		a.statusGen++
		// Hints expire: a status is a flash, not a state. The
		// generation guard keeps a slow tick from clearing a newer
		// status.
		cmds = append(cmds, a.statusFlashCmd(), a.listenForMessages())
		// Return early - status is handled at app level
		return a, tea.Batch(cmds...)

	case clearStatusMsg:
		// A newer status superseded this expiry.
		if msg.generation == a.statusGen {
			a.statusMessage = ""
			a.statusType = ""
		}
		return a, nil

	// -------------------------------------------------------------------------
	// User submission - handled synchronously so mutations are captured
	// -------------------------------------------------------------------------
	case UserSubmitMsg:
		if a.onUserSubmit != nil {
			a.onUserSubmit(msg.Text, a)
		}

	// -------------------------------------------------------------------------
	// View switching request
	// -------------------------------------------------------------------------
	case SwitchViewMsg:
		return a, a.switchView(msg.View)

	// -------------------------------------------------------------------------
	// User command - handled synchronously so mutations are captured
	// -------------------------------------------------------------------------
	case UserCommandMsg:
		if msg.Command == "/settings" {
			a.switchView(viewSettings)
			a.chatModel.AddMessage("system", "Switched to Settings tab.")
		}
		if a.onUserCommand != nil {
			a.onUserCommand(msg.Command, a)
		}

	// -------------------------------------------------------------------------
	// Streaming messages from agent loop - forward to chat
	// These are handled HERE ONLY to avoid double-processing
	// -------------------------------------------------------------------------
	case StreamStartMsg, StreamChunkMsg, StreamMessageMsg, StreamErrorMsg, StreamDoneMsg,
		AgentStartMsg, AgentChunkMsg, AgentToolStartMsg, AgentToolDoneMsg, AgentDoneMsg, AgentErrorMsg, AgentConnectingMsg,
		AgentThinkingMsg, AgentSystemNoteMsg:
		a.observeReply(msg)
		if done, ok := msg.(AgentDoneMsg); ok && done.DecodeTPS > 0 {
			a.homeModel.SetLastDecodeTPS(done.DecodeTPS)
		}
		if chatModel, cmd := a.chatModel.Update(msg); chatModel != nil {
			if m, ok := chatModel.(ChatModel); ok {
				a.chatModel = m
			}
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		// Continue listening for more messages
		cmds = append(cmds, a.listenForMessages())
		// Return early - do NOT delegate to active view (would cause duplicates)
		return a, tea.Batch(cmds...)

	// -------------------------------------------------------------------------
	// Login completed - land in chat, ready to type
	// -------------------------------------------------------------------------
	case LoginCompletedMsg:
		// switchView resets the mode to normal; the insert-mode
		// assignments must come after it. The listener chain must be
		// re-armed or every later Send (agent start, chunks, probe
		// results) is dropped and the first chat dies silently.
		cmds = append(cmds, a.switchView(viewChat))
		a.mode = ModeInsert
		a.chatModel.SetModeLabel("typing")
		a.chatModel.Focus()
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	// -------------------------------------------------------------------------
	// Command palette open request
	// -------------------------------------------------------------------------
	case openCommandPaletteMsg:
		a.commandPalette.Open(a.width, a.height)
		return a, nil

	// -------------------------------------------------------------------------
	// Model picker open request
	// -------------------------------------------------------------------------
	case openModelPickerMsg:
		a.modelPicker.Open(a.width, a.height)
		return a, nil

	// -------------------------------------------------------------------------
	// Provider picker open request
	// -------------------------------------------------------------------------
	case openProviderPickerMsg:
		a.providerPicker.Open(a.width, a.height)
		return a, nil

	// -------------------------------------------------------------------------
	// Git context collected after boot - the dashboard and welcome fill
	// in when it lands instead of blocking the TUI start.
	// -------------------------------------------------------------------------
	case GitContextMsg:
		if a.onGitContext != nil {
			a.onGitContext(msg.Context, a)
		}
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	// -------------------------------------------------------------------------
	// Quit request
	// -------------------------------------------------------------------------
	case QuitMsg:
		return a, tea.Quit

	// -------------------------------------------------------------------------
	// Model changed - update chat model AND settings so all tabs reflect new model
	// -------------------------------------------------------------------------
	case SettingsUpdatedMsg:
		a.settingsModel.SetSettings(msg.Settings)
		return a, a.listenForMessages()

	case ModelChangedMsg:
		a.activateModel(msg.Model)
		a.settingsModel.UpdateSettingValue("model", msg.Model)
		a.syncComposerContext()
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	// -------------------------------------------------------------------------
	// Clear chat request - handle globally so it works from any view
	// -------------------------------------------------------------------------
	case ClearChatMsg:
		if chatModel, cmd := a.chatModel.Update(msg); chatModel != nil {
			if m, ok := chatModel.(ChatModel); ok {
				a.chatModel = m
			}
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		a.syncComposerContext()
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	// -------------------------------------------------------------------------
	// Approval request - show the approval dialog
	// -------------------------------------------------------------------------
	case ApprovalRequestMsg:
		a.approvalDialog.Show(msg.Request)
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	// -------------------------------------------------------------------------
	// Question request - show the question dialog
	// -------------------------------------------------------------------------
	case QuestionRequestMsg:
		a.questionDialog.Show(msg.Request)
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	// -------------------------------------------------------------------------
	// Tool executing notification - show in chat
	// -------------------------------------------------------------------------
	case ToolExecutingMsg:
		// Add or update tool message with running status
		a.chatModel.AddOrUpdateToolMessage(msg.ToolID, msg.ToolName, getToolDisplayName(msg.ToolName),
			msg.Command, ToolStatusRunning)
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	// -------------------------------------------------------------------------
	// Agent mode cycle - sync host machinery with the composer chip
	// -------------------------------------------------------------------------
	case AgentModeChangedMsg:
		if a.onAgentModeChanged != nil {
			a.onAgentModeChanged(msg.Mode)
		}

	// -------------------------------------------------------------------------
	// Tap-to-type: a press on the composer asked to type
	// -------------------------------------------------------------------------
	case ComposerFocusMsg:
		a.mode = ModeInsert
		a.chatModel.SetModeLabel("typing")
		a.focusActive()
		// On a phone pane in gesture mode, typing needs the soft
		// keyboard, and the keyboard needs capture off — the tap that
		// asked to type arrived as a click and raised nothing. Yield,
		// and say so: the next tap raises the keyboard.
		if a.chatModel.lastComposerTop > 0 && isMobilePane(a.width) && (inTmux() || isTermux) && a.mouseCapture {
			a.mouseCapture = false
			a.mouseCaptureTouched = true
			a.ShowStatus(touchModeNotice, "info")
			a.mode = ModeInsert
			a.focusActive()
			cmds = append(cmds, func() tea.Msg { return tea.DisableMouse() }, a.statusFlashCmd())
			return a, tea.Batch(cmds...)
		}

	// -------------------------------------------------------------------------
	// Agent cancellation - handle cancel signal
	// -------------------------------------------------------------------------
	case SessionAutoApprovedMsg:
		a.SetSessionAutoApproved(msg.Enabled)
		return a, a.listenForMessages()

	case ProjectsRefreshedMsg:
		a.projectsModel.SetProjects(msg.Entries)
		return a, a.listenForMessages()

	case AgentSteerRequestMsg:
		a.ShowStatus("Steering turn…", "info")
		if a.AgentRunning() {
			a.CancelAgent()
			return a, func() tea.Msg {
				return AgentCancelMsg{}
			}
		}
		return a, nil

	case AgentCancelMsg:
		a.questionDialog.CancelPending()
		if chatModel, cmd := a.chatModel.Update(msg); chatModel != nil {
			if m, ok := chatModel.(ChatModel); ok {
				a.chatModel = m
			}
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return a, tea.Batch(cmds...)

	case SessionActivatedMsg:
		a.chatModel.SetMessages(msg.Transcript)
		a.activateModel(msg.Model)
		a.chatModel.SetPersona(msg.Persona)
		a.syncComposerContext()
		a.settingsModel.UpdateSettingValue("model", msg.Model)
		a.homeModel.SetStatus(msg.Model, msg.PermissionMode, msg.Persona, msg.EstTokens)
		a.homeModel.SetSessions(msg.Sessions)
		a.sessionsModel.SetSessions(msg.Sessions)
		if msg.Notice != "" {
			// Session notices belong in the conversation pane (first
			// message, under the chat header) and in the Settings system
			// log, not in the footer.
			a.logSystemMessage(msg.Notice)
		}
		if msg.SwitchToChat {
			cmds = append(cmds, a.switchView(viewChat))
		}
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	case SessionsRefreshedMsg:
		a.homeModel.SetSessions(msg.Sessions)
		a.sessionsModel.SetSessions(msg.Sessions)
		if msg.Notice != "" {
			// Durable system message (chat + settings log) plus a
			// transient notice on the sessions page the user is on.
			a.sessionsModel.SetNotice(msg.Notice, msg.NoticeType)
			a.logSystemMessage(msg.Notice)
		}
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	case timerTickMsg:
		// P2-5: route timer tick to chat regardless of active view so
		// the elapsed timer doesn't freeze when Chat tab is not active.
		if chatModel, cmd := a.chatModel.Update(msg); chatModel != nil {
			if m, ok := chatModel.(ChatModel); ok {
				a.chatModel = m
			}
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		// tea.Tick bypasses msgChan. Extra listeners can reorder streaming tokens.
		return a, tea.Batch(cmds...)

	case LogEntryMsg:
		a.logsModel.AppendEntry(msg.Entry)
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	case ModelContextMsg:
		if a.onModelContext != nil {
			a.onModelContext(msg.Provider, msg.Model, msg.ContextLength)
		}
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)

	case ProviderReadinessMsg:
		// A probe from a previous provider (or an older key) may finish
		// after a switch started a new probe: only the newest generation
		// may update readiness, or stale verdicts clobber the live one.
		if msg.Gen != 0 && msg.Gen < a.providerReadinessGen {
			return a, a.listenForMessages()
		}
		a.providerReadiness = msg.Readiness
		a.providerReadinessMsg = msg.Message
		// Offer a path back to setup on warnings and failed connections.
		if config.IsLocalProvider(a.provider) {
			// A failed probe invalidates both the reply proof and the
			// context-limit verdict; a catalog success (Readiness 1)
			// preserves both because it does not prove inference.
			if msg.Readiness >= 2 && (a.localReply == "answered" || a.localReply == "context") {
				a.localReply = ""
			}
			a.syncLocalSetup()
		} else {
			a.homeModel.SetSetupRequired(msg.Readiness >= 2)
		}
		// Keep local catalog success in the footer and logs. The first
		// completed reply establishes whether inference works.
		notice := readinessNotice(a.provider, msg.Readiness, msg.Message)
		switch msg.Readiness {
		case 1: // ProviderReady
			if a.localCatalogOnly(msg.Readiness) {
				diag.Info("provider.listed", msg.Message)
			} else {
				diag.Info("provider.ready", msg.Message)
			}
		case 2: // ProviderWarning
			diag.Warnf("provider.warning", "%s", msg.Message)
		case 3: // ProviderUnavailable
			diag.Warnf("provider.unavailable", "%s", msg.Message)
		case 4: // ProviderMisconfigured
			diag.Errorf("provider.misconfigured", "%s", msg.Message)
		}
		if !a.localCatalogOnly(msg.Readiness) {
			a.logSystemMessage(notice)
		}
		cmds = append(cmds, a.listenForMessages())
		return a, tea.Batch(cmds...)
	}

	// -------------------------------------------------------------------------
	// Delegate to active view (non-streaming messages only)
	// -------------------------------------------------------------------------
	var cmd2 tea.Cmd
	switch a.activeView {
	case viewHome:
		model, c := a.homeModel.Update(msg)
		if m, ok := model.(*HomeModel); ok {
			a.homeModel = m
		}
		cmd2 = c
	case viewChat:
		if model, c := a.chatModel.Update(msg); model != nil {
			if m, ok := model.(ChatModel); ok {
				a.chatModel = m
			}
			cmd2 = c
		}
	case viewProjects:
		a.projectsModel, cmd2 = a.projectsModel.Update(msg)
	case viewSessions:
		if model, c := a.sessionsModel.Update(msg); model != nil {
			if m, ok := model.(SessionsModel); ok {
				a.sessionsModel = m
			}
			cmd2 = c
		}
	case viewLogs:
		a.logsModel, cmd2 = a.logsModel.Update(msg)
	case viewSettings:
		if model, c := a.settingsModel.Update(msg); model != nil {
			if m, ok := model.(SettingsModel); ok {
				a.settingsModel = m
			}
			cmd2 = c
		}
	}
	if cmd2 != nil {
		cmds = append(cmds, cmd2)
	}

	return a, tea.Batch(cmds...)
}

// View renders the TUI.

// clearStatusMsg expires a transient status flash.
type clearStatusMsg struct {
	generation int
}
