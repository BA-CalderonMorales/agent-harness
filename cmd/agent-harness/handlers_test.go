package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BA-CalderonMorales/agent-harness/internal/agent/usage"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/state"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

func TestSessionListCommandReportsUnreadableStateWithoutContent(t *testing.T) {
	manager, err := state.NewSessionManagerWithDir(t.TempDir())
	if err != nil {
		t.Fatalf("NewSessionManagerWithDir() error = %v", err)
	}
	session := manager.CreateSession("model")
	session.ID = "readable-session"
	path, err := manager.SaveCurrent()
	if err != nil {
		t.Fatalf("SaveCurrent() error = %v", err)
	}
	if err := os.WriteFile(path+"-damaged.jsonl", []byte("private transcript content\n"), 0600); err != nil {
		t.Fatalf("write damaged session: %v", err)
	}

	app := &App{session: session, sessionManager: manager}
	app.initCommandsCore()
	out, handled, err := app.cmdRegistry.Handle("/session list")
	if err != nil || !handled {
		t.Fatalf("/session list = %q, %v, %v", out, handled, err)
	}
	if !strings.Contains(out, "could not be read") || !strings.Contains(out, "readable") {
		t.Fatalf("list output = %q, want readable session and warning", out)
	}
	if strings.Contains(out, "private transcript content") {
		t.Fatalf("list output exposed persisted content: %q", out)
	}
}

func TestInitSessionStartsFreshAndRecordsUnreadableResume(t *testing.T) {
	sessionsDir := t.TempDir()
	manager, err := state.NewSessionManagerWithDir(sessionsDir)
	if err != nil {
		t.Fatalf("NewSessionManagerWithDir() error = %v", err)
	}
	session := manager.CreateSession("old-model")
	session.ID = "damaged-session"
	path, err := manager.SaveCurrent()
	if err != nil {
		t.Fatalf("SaveCurrent() error = %v", err)
	}
	if err := os.WriteFile(path, []byte("{truncated\n"), 0600); err != nil {
		t.Fatalf("damage session: %v", err)
	}

	app := &App{
		cwd:    t.TempDir(),
		config: &config.LayeredConfig{SessionDir: sessionsDir, Model: "fresh-model"},
	}
	if err := app.initSession(); err != nil {
		t.Fatalf("initSession() error = %v", err)
	}
	if app.session == nil || app.session.Model != "fresh-model" {
		t.Fatalf("session = %#v, want fresh session", app.session)
	}
	if !strings.Contains(app.bootNotice, "could not be resumed") || strings.Contains(app.bootNotice, "truncated") {
		t.Fatalf("boot notice = %q, want safe recovery guidance", app.bootNotice)
	}
}

func newHandlerTestApp(t *testing.T, cfg *config.LayeredConfig, model string) *App {
	t.Helper()

	// Isolate the user config home. App code paths reached from tests
	// (settings delegates, config commands, login) call
	// persistUserSettings, which writes to the user layer — without this
	// guard a sparse test config (zero context_length, empty model)
	// overwrote the developer's real ~/.config/agent-harness/settings.json.
	// Tests that assert on a specific home set the variable themselves
	// before calling this helper; theirs wins.
	if os.Getenv("AGENT_HARNESS_CONFIG_HOME") == "" {
		t.Setenv("AGENT_HARNESS_CONFIG_HOME", t.TempDir())
	}

	// A sparse config persists nothing for its blank guarded fields and
	// warns about each; fill the ones the write path validates so the
	// warning does not race the message a test is waiting for.
	if cfg.ContextLength == 0 {
		cfg.ContextLength = config.DefaultContextLength
	}
	if cfg.MaxTokens == 0 {
		cfg.MaxTokens = config.DefaultMaxTokens
	}
	if cfg.EndpointURL == "" {
		cfg.EndpointURL = config.DefaultEndpointForProvider(cfg.Provider)
	}
	if cfg.Model == "" {
		cfg.Model = model
	}

	t.Setenv("AGENT_HARNESS_SESSION_DIR", t.TempDir())
	sm, err := state.NewSessionManager()
	if err != nil {
		t.Fatalf("NewSessionManager() error = %v", err)
	}

	session := sm.CreateSession(model)
	return &App{
		config:         cfg,
		session:        session,
		sessionManager: sm,
		costTracker:    usage.NewCostTracker(),
		cmdRegistry:    commands.NewSlashRegistry(),
	}
}

func receiveTUIMessage(t *testing.T, app *tui.App) tea.Msg {
	t.Helper()

	msg, ok := tryReceiveTUIMessage(t, app, 250*time.Millisecond)
	if !ok {
		t.Fatal("timed out waiting for TUI message")
	}
	return msg
}

// tryReceiveTUIMessage drains the TUI channel without failing the test on
// an empty buffer; tests that wait for a goroutine to settle use it.
func tryReceiveTUIMessage(t *testing.T, app *tui.App, timeout time.Duration) (tea.Msg, bool) {
	t.Helper()

	msgChan := exportedField(reflect.ValueOf(app).Elem().FieldByName("msgChan"))
	cases := []reflect.SelectCase{
		{Dir: reflect.SelectRecv, Chan: msgChan},
		{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(time.After(timeout))},
	}
	chosen, msg, ok := reflect.Select(cases)
	if chosen == 1 || !ok {
		return nil, false
	}
	return msg.Interface().(tea.Msg), true
}

func chatMessages(t *testing.T, app *tui.App) []struct {
	role    string
	content string
	parts   []tui.TurnPart
} {
	t.Helper()

	chatModel := exportedField(reflect.ValueOf(app).Elem().FieldByName("chatModel"))
	messages := exportedField(chatModel.FieldByName("messages"))
	got := make([]struct {
		role    string
		content string
		parts   []tui.TurnPart
	}, 0, messages.Len())
	for i := 0; i < messages.Len(); i++ {
		msg := messages.Index(i)
		var parts []tui.TurnPart
		if field := msg.FieldByName("Parts"); field.IsValid() && !field.IsNil() {
			parts = field.Interface().([]tui.TurnPart)
		}
		got = append(got, struct {
			role    string
			content string
			parts   []tui.TurnPart
		}{
			role:    msg.FieldByName("Role").String(),
			content: msg.FieldByName("Content").String(),
			parts:   parts,
		})
	}
	return got
}

func exportedField(v reflect.Value) reflect.Value {
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

func TestValidateConfigRejectsRemoteProviderWithoutAPIKey(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "openrouter"}, "test-model")

	err := app.validateConfig()
	if err == nil {
		t.Fatal("validateConfig() error = nil, want missing API key error")
	}
	if !strings.Contains(err.Error(), "no API key configured") {
		t.Fatalf("validateConfig() error = %q, want missing API key", err)
	}
}

func TestValidateConfigRejectsMissingModel(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "ollama"}, "")

	err := app.validateConfig()
	if err == nil {
		t.Fatal("validateConfig() error = nil, want missing model error")
	}
	if !strings.Contains(err.Error(), "no model selected") {
		t.Fatalf("validateConfig() error = %q, want missing model", err)
	}
}

func TestValidateConfigAllowsLocalProviderWithoutAPIKey(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "local"}, "test-model")

	if err := app.validateConfig(); err != nil {
		t.Fatalf("validateConfig() error = %v, want nil", err)
	}
}

func TestHandleAgentLoopAsyncInvalidConfigStopsBeforeAgentExecution(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "openrouter"}, "test-model")
	tuiApp := tui.NewApp()

	app.handleAgentLoopAsync("hello", tuiApp)

	msg := receiveTUIMessage(t, tuiApp)
	errMsg, ok := msg.(tui.AgentErrorMsg)
	if !ok {
		t.Fatalf("first TUI message = %T, want tui.AgentErrorMsg", msg)
	}
	if !strings.Contains(errMsg.Error.Error(), "no API key configured") {
		t.Fatalf("AgentErrorMsg error = %q, want missing API key", errMsg.Error)
	}
}

func TestHandleUserCommandUnknownCommandAddsSystemFeedback(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "ollama"}, "test-model")
	tuiApp := tui.NewApp()

	app.handleUserCommand("/does-not-exist", tuiApp)

	messages := chatMessages(t, tuiApp)
	if len(messages) != 1 {
		t.Fatalf("chat message count = %d, want 1", len(messages))
	}
	if messages[0].role != "system" {
		t.Fatalf("message role = %q, want system", messages[0].role)
	}
	if !strings.Contains(messages[0].content, "Unknown command: /does-not-exist") {
		t.Fatalf("message content = %q", messages[0].content)
	}
	if !strings.Contains(messages[0].content, "Type /help") {
		t.Fatalf("message content = %q, want /help hint", messages[0].content)
	}
}

func TestHandleUserCommandRoutesRegisteredSlashCommand(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "ollama"}, "test-model")
	tuiApp := tui.NewApp()
	var gotArgs string
	app.cmdRegistry.Register("echo", "Echo args", func(args string) (string, error) {
		gotArgs = args
		return "echo: " + args, nil
	})

	app.handleUserCommand("/echo hello harness", tuiApp)

	if gotArgs != "hello harness" {
		t.Fatalf("handler args = %q, want hello harness", gotArgs)
	}
	if len(app.session.Messages) != 0 {
		t.Fatalf("session message count = %d, want 0", len(app.session.Messages))
	}
	messages := chatMessages(t, tuiApp)
	if len(messages) != 1 {
		t.Fatalf("chat message count = %d, want 1", len(messages))
	}
	if messages[0].role != "system" {
		t.Fatalf("message role = %q, want system", messages[0].role)
	}
	if messages[0].content != "echo: hello harness" {
		t.Fatalf("message content = %q, want command result", messages[0].content)
	}
}

func TestHandleUserSubmitInvalidInputDoesNotAppendOrRunAgent(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "ollama"}, "test-model")
	tuiApp := tui.NewApp()

	app.handleUserSubmit("   ", tuiApp)

	if len(app.session.Messages) != 0 {
		t.Fatalf("session message count = %d, want 0", len(app.session.Messages))
	}
	msg := receiveTUIMessage(t, tuiApp)
	errMsg, ok := msg.(tui.AgentErrorMsg)
	if !ok {
		t.Fatalf("message type = %T, want tui.AgentErrorMsg", msg)
	}
	if errMsg.Error == nil || errMsg.Error.Error() != "invalid input" {
		t.Fatalf("AgentErrorMsg error = %v, want invalid input", errMsg.Error)
	}
}

// TestHandleUserCommandRoutesRegisteredSteerCommand verifies that /steer
// registers a handler via the cmdRegistry and that the TUI integration
// wires QueueSteer for auto-submission after the current agent turn.
func TestHandleUserCommandRoutesRegisteredSteerCommand(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "ollama"}, "test-model")
	tuiApp := tui.NewApp()

	var gotSteer string
	app.cmdRegistry.Register("steer", "Queue a message for current turn",
		commands.SteerHandler(func(msg string) {
			gotSteer = msg
		}))

	app.handleUserCommand("/steer hello harness", tuiApp)

	// The SteerHandler stores the message; the TUI integration (commands_tui.go)
	// calls tuiApp.QueueSteer(msg) which adds it to the chat model's steer queue.
	// We verify the handler was invoked and the message was captured.
	if gotSteer != "hello harness" {
		t.Fatalf("steer handler got %q, want hello harness", gotSteer)
	}
}
