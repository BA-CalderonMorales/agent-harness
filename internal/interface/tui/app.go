// Main TUI application with tab-based navigation
// Inspired by lumina-bot's exceptional TUI experience

package tui

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/git"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	tea "github.com/charmbracelet/bubbletea"
)

// ---------------------------------------------------------------------------
// View identifiers
// ---------------------------------------------------------------------------
type viewID int

const (
	viewHome viewID = iota
	viewChat
	viewProjects
	viewSessions
	viewLogs
	viewSettings
	viewCount
)

var viewLabels = [viewCount]string{
	"Home", "Chat", "Projects", "Sessions", "Logs", "Settings",
}

// ---------------------------------------------------------------------------
// Mode represents the input mode (vim-like)
// ---------------------------------------------------------------------------
type Mode int

const (
	ModeInsert Mode = iota
	ModeNormal
)

// ---------------------------------------------------------------------------
// App is the top-level Bubble Tea model
// ---------------------------------------------------------------------------
type App struct {
	// Dimensions
	width  int
	height int

	// Navigation
	activeView viewID
	mode       Mode

	// reducedMotion holds the frame still: animated elements render one
	// static state instead of moving.
	reducedMotion bool

	// Sub-models
	homeModel      *HomeModel
	chatModel      ChatModel
	projectsModel  ProjectsModel
	sessionsModel  SessionsModel
	logsModel      LogsModel
	settingsModel  SettingsModel
	approvalDialog ApprovalDialogModel
	questionDialog QuestionDialogModel

	// UI state
	showHelp       bool
	helpModel      Help
	commandPalette CommandPaletteModel
	modelPicker    ModelPickerModel
	providerPicker ProviderPickerModel
	exportPicker   ExportPickerModel
	nextSteps      NextStepsModel
	loginDialog    LoginDialogModel
	tabActivity    [viewCount]bool

	// Status
	statusMessage string
	statusType    string // "info", "success", "error", "warning"
	statusGen     int    // bump per status; expires hints after 3s
	provider      string
	effortProfile string
	workspacePath string
	workspaceName string

	// Telemetry for the bottom bar: context usage and session cost
	estTokens  int
	contextLen int
	costTotal  float64

	// Provider readiness
	localReply           string
	probeEndpoint        string
	probeProvider        string
	probeModel           string
	providerReadiness    int // 0=checking, 1=ready, 2=warning, 3=unavailable, 4=misconfigured
	providerReadinessMsg string
	providerReadinessGen int // generation counter to discard stale results

	// External message channel for async updates
	msgChan chan tea.Msg

	// Handlers for user actions (set by main.go)
	onUserSubmit   func(string, *App)
	onUserCommand  func(string, *App)
	onGitContext   func(*git.Context, *App)
	onModelContext func(provider, model string, contextLength int)
	onLogin        LoginHandler
	onProviderPick ProviderPickHandler

	// Agent cancellation context. The slot is a pointer so copying the
	// App value (View and other read-only receivers) never copies the
	// mutex, and Set/Cancel may race safely: the turn goroutine sets the
	// function while Esc clears it from the event loop.
	agentCancel *cancelSlot

	// onAgentModeChanged is the host hook fired after the composer
	// cycles the agent mode chip; hosts apply the machinery the mode
	// implies (approval prompting, plan gating, tool availability).
	onAgentModeChanged func(mode string)

	// onExportPick is the host hook for the Home export modal: it
	// receives the picked session ID and runs the export journey.
	onExportPick func(id string)

	// mouseCapture mirrors the terminal's mouse mode: on by default (the
	// program option enables cell motion), toggled with 'm' so the
	// terminal's own select-and-copy can take over. On phone panes the
	// default yields to the soft keyboard — see resize.
	mouseCapture bool

	// mouseCaptureTouched flips true the moment the user toggles 'm':
	// a chosen mode outranks the pane-size default.
	mouseCaptureTouched bool

	// touchModeNoticed guards the one-time touch-mode notice.
	touchModeNoticed bool
}

// AgentModeChangedMsg is emitted after the composer cycles the agent
// mode chip. Mode is one of: manual, auto, plan, chat.
type AgentModeChangedMsg struct {
	Mode string
}

// ComposerFocusMsg asks the App to enter insert mode with the composer
// focused — tap-to-type: a press on the composer is the request, and
// the mode line must show it (mode state is the App's, never the chat
// model's).
type ComposerFocusMsg struct{}

// SetAgentModeChangedHandler registers the host hook for agent mode
// cycles. The handler runs on the message loop, so its mutations persist.
func (a *App) SetAgentModeChangedHandler(fn func(mode string)) {
	a.onAgentModeChanged = fn
}

// SetExportPickHandler registers the host hook for the Home export
// modal: the picked session ID lands here on Enter.
func (a *App) SetExportPickHandler(fn func(id string)) {
	a.onExportPick = fn
}

// NewApp creates a new TUI application.
func NewApp() *App {
	home := NewHomeModel()
	app := &App{
		activeView:     viewHome,
		mode:           ModeNormal,
		homeModel:      &home,
		chatModel:      NewChatModel(),
		sessionsModel:  NewSessionsModel(),
		projectsModel:  NewProjectsModel(),
		logsModel:      NewLogsModel(),
		settingsModel:  NewSettingsModel(),
		approvalDialog: NewApprovalDialog(),
		questionDialog: NewQuestionDialog(),
		helpModel:      NewHelp(),
		commandPalette: NewCommandPalette(),
		modelPicker:    NewModelPicker(),
		providerPicker: NewProviderPicker(),
		exportPicker:   NewExportPicker(),
		nextSteps:      NewNextSteps(),
		loginDialog:    NewLoginDialog(),
		agentCancel:    &cancelSlot{},
		msgChan:        make(chan tea.Msg, 64),
		mouseCapture:   true,
	}
	app.chatModel.SetModeLabel("navigate")
	app.chatModel.Blur()
	app.focusActive()
	app.homeModel.Init()

	// The Logs tab tails the diagnostics stream: seed with everything
	// logged before construction, then forward new entries onto the
	// event loop through the drop-safe channel.
	for _, e := range diag.Recent() {
		app.logsModel.AppendEntry(e)
	}
	diag.SetSink(func(e diag.Entry) {
		app.Send(LogEntryMsg{Entry: e})
	})
	return app
}

type cancelSlot struct {
	mu sync.Mutex
	fn context.CancelFunc
}

// SetAgentCancelFunc sets the cancellation function for the current agent execution
func (a *App) SetAgentCancelFunc(cancel context.CancelFunc) {
	if a.agentCancel == nil {
		a.agentCancel = &cancelSlot{}
	}
	a.agentCancel.mu.Lock()
	a.agentCancel.fn = cancel
	a.agentCancel.mu.Unlock()
}

// AgentRunning reports whether a cancellation function is armed for a
// live turn. Esc checks this before claiming the key.
func (a *App) AgentRunning() bool {
	if a.agentCancel == nil {
		return false
	}
	a.agentCancel.mu.Lock()
	defer a.agentCancel.mu.Unlock()
	return a.agentCancel.fn != nil
}

// CancelAgent cancels the current agent execution
func (a *App) CancelAgent() {
	if a.agentCancel == nil {
		return
	}
	a.agentCancel.mu.Lock()
	cancel := a.agentCancel.fn
	a.agentCancel.fn = nil
	a.agentCancel.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// SetUserSubmitHandler sets the handler for user message submissions.
func (a *App) SetUserSubmitHandler(handler func(string, *App)) {
	a.onUserSubmit = handler
}

// SetUserCommandHandler sets the handler for slash commands.
func (a *App) SetUserCommandHandler(handler func(string, *App)) {
	a.onUserCommand = handler
}

// SetGitContextHandler sets the handler for late-arriving git context;
// it runs on the event loop, so the receiver may mutate app state safely.
func (a *App) SetGitContextHandler(handler func(*git.Context, *App)) {
	a.onGitContext = handler
}

// SetModelContextHandler receives the provider-advertised context window
// for the active model after a background discovery pass. It runs on the
// event loop so the host can update budget state without racing a turn.
func (a *App) SetModelContextHandler(handler func(provider, model string, contextLength int)) {
	a.onModelContext = handler
}

// TurnInFlight reports whether a turn is currently streaming. Hosts use
// it to defer budget changes that must not land mid-request.
func (a *App) TurnInFlight() bool {
	return a.chatModel.turnInFlight()
}

// SetLoginHandler sets the handler that receives completed login wizard
// values (provider, api key, model) on the event loop.
func (a *App) SetLoginHandler(handler LoginHandler) {
	a.onLogin = handler
}

// SetLoginModelsProvider wires the login wizard's model step to the app's
// live model probe: the wizard shows the actual models the candidate
// endpoint can serve (verified connection) with the static catalog as the
// honest fallback.
func (a *App) SetLoginModelsProvider(provider LoginModelsProvider) {
	a.loginDialog.SetModelsProvider(provider)
}

// OpenLoginDialog opens the modal login wizard with the encrypted
// store's per-provider key set; the dialog finishes without re-entry
// when the store already holds a key for the chosen provider.
func (a *App) OpenLoginDialog(stored StoredCredentials) {
	a.loginDialog.Open(a.width, a.height, stored)
	for i, provider := range loginProviders {
		if provider == a.provider {
			a.loginDialog.providerIdx = i
			break
		}
	}
}

// SetProviderPickHandler sets the handler that receives the provider
// chosen in the provider-switch modal, on the event loop.
func (a *App) SetProviderPickHandler(handler ProviderPickHandler) {
	a.onProviderPick = handler
}

// OpenProviderPicker opens the provider-switch modal with the active
// provider highlighted.
func (a *App) OpenProviderPicker() {
	a.providerPicker.OpenAt(a.width, a.height, a.provider)
}

// ShowModelPicker populates and opens the model picker for the given
// provider, listing the full model set so the user never has to go
// digging for a model.
func (a *App) ShowModelPicker(models []ModelItem, provider string) {
	a.modelPicker.SetTitle("Models - " + provider)
	a.modelPicker.SetModels(models)
	a.modelPicker.Open(a.width, a.height)
}

// SetSessionsDelegate sets the sessions handler delegate.
func (a *App) SetSessionsDelegate(delegate SessionsDelegate) {
	a.sessionsModel.SetDelegate(delegate)
}

// SetSettingsDelegate sets the settings handler delegate.
func (a *App) SetSettingsDelegate(delegate SettingsDelegate) {
	a.settingsModel.SetDelegate(delegate)
}

// SetHomeDelegate sets the home handler delegate.
func (a *App) SetHomeDelegate(delegate HomeDelegate) {
	a.homeModel.SetDelegate(delegate)
}

// SetChatDelegate sets the chat handler delegate.
func (a *App) SetChatDelegate(delegate ChatDelegate) {
	a.chatModel.SetDelegate(delegate)
}

// Send sends a message to the TUI from external goroutines.
// This is the key method that enables async agent loop integration.
func (a *App) Send(msg tea.Msg) {
	select {
	case a.msgChan <- msg:
	default:
		// Channel full, drop message. Dropped streaming events surface
		// as frozen output with no cause — record the drop so a frozen
		// chat traces back here in seconds.
		diag.Warnf("tui.send.drop", "message channel full, dropped %T", msg)
	}
}

// Events returns the app's inbound message stream. Terminal hosts drain
// it through Bubble Tea; a non-terminal host (the mobile web server) can
// read the same events to relay agent progress, approvals, and questions.
// Only one consumer should read it, and the host must keep draining it
// while turns run or the buffered channel drops messages.
func (a *App) Events() <-chan tea.Msg {
	return a.msgChan
}

// StartProviderProbe starts an async provider readiness probe.
// It returns a generation counter that can be used to discard stale results.
func (a *App) StartProviderProbe(prober llm.ProviderProber) int {
	if p, ok := prober.(*llm.HTTPProber); ok {
		if a.probeEndpoint != p.BaseURL || a.probeProvider != p.Provider || a.probeModel != p.Model {
			a.localReply = ""
		}
		a.probeEndpoint, a.probeProvider, a.probeModel = p.BaseURL, p.Provider, p.Model
	}
	a.providerReadinessGen++
	gen := a.providerReadinessGen
	a.providerReadiness = 0 // ProviderChecking
	a.providerReadinessMsg = "checking provider..."

	go func() {
		ctx := context.Background()
		readiness, msg := prober.Probe(ctx)
		a.Send(ProviderReadinessMsg{
			Readiness: int(readiness),
			Message:   msg,
			Endpoint:  "", // Will be set by caller if needed
			Gen:       gen,
		})
	}()

	return gen
}

// Init initializes the TUI.
func (a App) Init() tea.Cmd {
	return tea.Batch(
		a.homeModel.Init(),
		a.chatModel.Init(),
		a.sessionsModel.Init(),
		a.settingsModel.Init(),
		// Start listening for external messages
		a.listenForMessages(),
	)
}

// listenForMessages creates a command that listens for external messages.
func (a App) listenForMessages() tea.Cmd {
	return func() tea.Msg {
		return <-a.msgChan
	}
}

// ShortenModelName keeps the model identity readable in the composer.
func ShortenModelName(model string) string {
	if model == "" {
		return "(use /model)"
	}

	// FIX: Handle numeric-only model names (user entered wrong value)
	// Return the full model name with a warning indicator
	if _, err := strconv.Atoi(model); err == nil {
		return "(invalid: " + model + ")"
	}

	tag := ""
	if idx := strings.LastIndex(model, ":"); idx != -1 {
		tag = model[idx+1:]
		model = model[:idx]
	}

	parts := strings.SplitN(model, "/", 2)
	if len(parts) == 2 {
		// Registry paths (accounts/fireworks/models/glm-5p3-flash) bury
		// the identity in boilerplate: show the last path segment and
		// front-truncate with an ellipsis when it still overflows.
		tail := parts[1]
		if idx := strings.LastIndex(tail, "/"); idx != -1 {
			tail = tail[idx+1:]
		}
		result := tail
		if len(tail) > 24 {
			result = "…" + tail[len(tail)-23:]
		}
		if tag != "" {
			result += "(" + tag + ")"
		}
		return result
	}

	if short, ok := strings.CutSuffix(model, "-FLM"); ok && len(short) <= 20 {
		return short
	}
	if len(model) > 20 {
		return model[:17] + "..."
	}
	return model
}

// ---------------------------------------------------------------------------
// StatusMsg for status updates
// ---------------------------------------------------------------------------

type StatusMsg struct {
	Text string
	Type string
}

// ---------------------------------------------------------------------------
// Run starts the TUI application.
// ---------------------------------------------------------------------------

// Run starts the TUI application and returns when it exits.
func Run(app *App) error {
	path, pipe := os.Getenv("AGENT_HARNESS_EVENT_LOG"), os.Getenv("AGENT_HARNESS_EVENT_PIPE")
	if path != "" && pipe != "" {
		return fmt.Errorf("choose an event log or pipe, not both")
	}
	var log *eventLog
	var err error
	if pipe != "" {
		log, err = openEventPipe(pipe)
	} else {
		log, err = openEventLog(path)
	}
	if err != nil {
		return err
	}
	options := []tea.ProgramOption{tea.WithAltScreen(), tea.WithMouseCellMotion(),
		tea.WithInput(newOSCStrippingReader(os.Stdin))}
	if log != nil {
		defer log.file.Close()
		options = append(options, tea.WithFilter(log.filter))
	}
	// Use AltScreen for proper TUI experience (like lumina-bot)
	p := tea.NewProgram(app, options...)
	_, err = p.Run()
	if log != nil && log.err != nil {
		return log.err
	}
	return err
}
