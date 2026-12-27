package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

// mobileSetting is the JSON-facing form of a settings row. The terminal
// model keeps exported Go fields; the web client reads lower-case keys.
type mobileSetting struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Value       string   `json:"value"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Type        string   `json:"type"`
	Options     []string `json:"options,omitempty"`
	BoolValue   bool     `json:"boolValue"`
}

// mobileSession is the JSON-facing form of a session row.
type mobileSession struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	MessageCount    int    `json:"messageCount"`
	Turns           int    `json:"turns"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
	Model           string `json:"model"`
	IsActive        bool   `json:"isActive"`
	UnreadableCount int    `json:"unreadableCount,omitempty"`
}

// mobileTranscriptItem is one entry in the resumed conversation.
type mobileTranscriptItem struct {
	Role   string `json:"role"` // user | assistant | system | tool
	Text   string `json:"text"`
	Tool   string `json:"tool,omitempty"`
	ToolID string `json:"toolId,omitempty"`
}

// mobileState is the snapshot the web client renders. It never carries
// API keys or credential material.
type mobileState struct {
	Version        string                 `json:"version"`
	Platform       string                 `json:"platform"`
	Provider       string                 `json:"provider"`
	ProviderLabel  string                 `json:"providerLabel"`
	Model          string                 `json:"model"`
	Endpoint       string                 `json:"endpoint"`
	Workspace      string                 `json:"workspace"`
	PermissionMode string                 `json:"permissionMode"`
	ExecutionMode  string                 `json:"executionMode"`
	AgentMode      string                 `json:"agentMode"`
	Persona        string                 `json:"persona"`
	ContextLength  int                    `json:"contextLength"`
	Ready          bool                   `json:"ready"`
	Notice         string                 `json:"notice,omitempty"`
	LocalProvider  bool                   `json:"localProvider"`
	ActiveSession  string                 `json:"activeSession"`
	Sessions       []mobileSession        `json:"sessions"`
	Transcript     []mobileTranscriptItem `json:"transcript"`
	Busy           bool                   `json:"busy"`
	Settings       []mobileSetting        `json:"settings"`
}

// serveEvent is one SSE frame sent to the mobile client.
type serveEvent struct {
	Type        string         `json:"type"`
	Text        string         `json:"text,omitempty"`
	ID          string         `json:"id,omitempty"`
	Name        string         `json:"name,omitempty"`
	Display     string         `json:"display,omitempty"`
	Activity    string         `json:"activity,omitempty"`
	Input       map[string]any `json:"input,omitempty"`
	Success     *bool          `json:"success,omitempty"`
	Output      string         `json:"output,omitempty"`
	Message     string         `json:"message,omitempty"`
	Command     string         `json:"command,omitempty"`
	Description string         `json:"description,omitempty"`
	Preview     string         `json:"preview,omitempty"`
	Destructive bool           `json:"destructive,omitempty"`
	Question    string         `json:"question,omitempty"`
	Options     []string       `json:"options,omitempty"`
	ToolCalls   int            `json:"toolCalls,omitempty"`
	Response    string         `json:"response,omitempty"`
	Cancelled   bool           `json:"cancelled,omitempty"`
	Error       string         `json:"error,omitempty"`
	State       *mobileState   `json:"state,omitempty"`
}

// serveTurn tracks one running agent turn: its event queue, completion
// signal, and the terminal details folded into the final end event.
type serveTurn struct {
	events        chan serveEvent
	done          chan struct{}
	cancelled     bool
	finalResponse string
	finalError    string
	toolCalls     int
}

// serveHub bridges the existing App/TUI host wiring to the mobile server.
// A headless tui.App receives the same messages a terminal would; the
// hub's pump translates those into SSE events and answers approvals.
type serveHub struct {
	app             *App
	tui             *tui.App
	platform        string
	androidFirstRun bool

	mu               sync.Mutex
	state            mobileState
	turn             *serveTurn
	pendingApprovals map[string]*approval.ApprovalRequest
	pendingQuestions map[string]*tui.QuestionRequest
}

func newServeHub(app *App, headless *tui.App, platform string, androidFirstRun bool) *serveHub {
	h := &serveHub{
		app:              app,
		tui:              headless,
		platform:         platform,
		androidFirstRun:  androidFirstRun,
		pendingApprovals: make(map[string]*approval.ApprovalRequest),
		pendingQuestions: make(map[string]*tui.QuestionRequest),
	}
	return h
}

const androidSetupNotice = "Connect a provider or point to a local server on your network to begin."

func isLoopbackEndpoint(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

// syncReadyLocked recomputes readiness and the setup notice from config. The
// caller holds h.mu.
func (h *serveHub) syncReadyLocked() {
	if h.app.config != nil {
		h.state.Ready = (h.state.LocalProvider || h.app.config.APIKey != "") && h.state.Model != ""
	}
	if h.androidFirstRun && h.state.LocalProvider && isLoopbackEndpoint(h.state.Endpoint) {
		h.state.Ready = false
		h.state.Notice = androidSetupNotice
		return
	}
	if h.state.Ready {
		h.state.Notice = ""
		return
	}
	notice := h.app.bootNotice
	if notice == "" {
		if !h.state.LocalProvider && h.app.config != nil && h.app.config.APIKey == "" {
			notice = "No API key configured for " + h.state.ProviderLabel + ". Connect a provider to begin."
		} else if h.state.Model == "" {
			notice = "No model selected. Choose a connection to begin."
		}
	}
	h.state.Notice = notice
}

// start seeds the state snapshot and begins draining the headless TUI
// event stream. Call once before serving requests.
func (h *serveHub) start() {
	h.mu.Lock()
	h.refreshLocked()
	h.mu.Unlock()
	go h.pump()
}

// refreshLocked rebuilds the full state snapshot. The caller holds h.mu
// and must only call it when no agent turn is mutating the session.
func (h *serveHub) refreshLocked() {
	app := h.app
	cfg := app.config
	model := ""
	persona := ""
	sessionID := ""
	var messages []types.Message
	if app.session != nil {
		model = app.session.Model
		persona = app.session.Persona
		sessionID = app.session.ID
		messages = app.session.Messages
	}
	state := mobileState{
		Version:        Version,
		Platform:       h.platform,
		Provider:       cfg.Provider,
		ProviderLabel:  tui.ConnectionLabel(cfg.Provider),
		Model:          model,
		Endpoint:       cfg.EndpointURL,
		Workspace:      app.cwd,
		PermissionMode: cfg.PermissionMode.String(),
		ExecutionMode:  app.executionMode.String(),
		AgentMode:      string(app.agentMode),
		Persona:        persona,
		ContextLength:  cfg.ContextLength,
		LocalProvider:  config.IsLocalProvider(cfg.Provider),
		ActiveSession:  sessionID,
		Sessions:       h.sessionsLocked(),
		Transcript:     transcriptFromMessages(messages),
		Busy:           h.turn != nil,
		Settings:       h.settingsLocked(),
	}
	h.state = state
	h.syncReadyLocked()
}

func (h *serveHub) sessionsLocked() []mobileSession {
	infos := h.app.getSessionInfos()
	out := make([]mobileSession, 0, len(infos))
	for _, s := range infos {
		out = append(out, mobileSession{
			ID:              s.ID,
			Title:           s.Title,
			MessageCount:    s.MessageCount,
			Turns:           s.Turns,
			CreatedAt:       formatServeTime(s.CreatedAt),
			UpdatedAt:       formatServeTime(s.UpdatedAt),
			Model:           s.Model,
			IsActive:        s.IsActive,
			UnreadableCount: s.UnreadableCount,
		})
	}
	return out
}

func (h *serveHub) settingsLocked() []mobileSetting {
	rows := h.app.getSettings()
	out := make([]mobileSetting, 0, len(rows))
	for _, s := range rows {
		out = append(out, mobileSetting{
			Key:         s.Key,
			Label:       s.Label,
			Value:       s.Value,
			Description: s.Description,
			Category:    s.Category,
			Type:        s.Type,
			Options:     append([]string(nil), s.Options...),
			BoolValue:   s.BoolValue,
		})
	}
	return out
}

func convertSessionInfos(infos []tui.SessionInfo) []mobileSession {
	out := make([]mobileSession, 0, len(infos))
	for _, s := range infos {
		out = append(out, mobileSession{
			ID:              s.ID,
			Title:           s.Title,
			MessageCount:    s.MessageCount,
			Turns:           s.Turns,
			CreatedAt:       formatServeTime(s.CreatedAt),
			UpdatedAt:       formatServeTime(s.UpdatedAt),
			Model:           s.Model,
			IsActive:        s.IsActive,
			UnreadableCount: s.UnreadableCount,
		})
	}
	return out
}

func convertSettings(rows []tui.Setting) []mobileSetting {
	out := make([]mobileSetting, 0, len(rows))
	for _, s := range rows {
		out = append(out, mobileSetting{
			Key:         s.Key,
			Label:       s.Label,
			Value:       s.Value,
			Description: s.Description,
			Category:    s.Category,
			Type:        s.Type,
			Options:     append([]string(nil), s.Options...),
			BoolValue:   s.BoolValue,
		})
	}
	return out
}

func formatServeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// transcriptFromMessages flattens the saved session messages into the
// items the mobile transcript shows. Tool results stay in the record;
// the live turn already showed them and the session keeps the evidence.
func transcriptFromMessages(messages []types.Message) []mobileTranscriptItem {
	items := make([]mobileTranscriptItem, 0, len(messages))
	for _, msg := range messages {
		switch msg.Role {
		case types.RoleUser:
			for _, block := range msg.Content {
				if tb, ok := block.(types.TextBlock); ok && strings.TrimSpace(tb.Text) != "" {
					items = append(items, mobileTranscriptItem{Role: "user", Text: tb.Text})
				}
			}
		case types.RoleAssistant:
			for _, block := range msg.Content {
				switch b := block.(type) {
				case types.TextBlock:
					if strings.TrimSpace(b.Text) != "" {
						items = append(items, mobileTranscriptItem{Role: "assistant", Text: b.Text})
					}
				case types.ToolUseBlock:
					items = append(items, mobileTranscriptItem{
						Role:   "tool",
						Tool:   b.Name,
						ToolID: b.ID,
						Text:   summarizeToolInput(b.Input),
					})
				}
			}
		case types.RoleSystem:
			var parts []string
			for _, block := range msg.Content {
				if tb, ok := block.(types.TextBlock); ok && strings.TrimSpace(tb.Text) != "" {
					parts = append(parts, tb.Text)
				}
			}
			if len(parts) > 0 {
				items = append(items, mobileTranscriptItem{Role: "system", Text: strings.Join(parts, "\n")})
			}
		}
	}
	return items
}

func summarizeToolInput(input map[string]any) string {
	if len(input) == 0 {
		return ""
	}
	if cmd, ok := input["command"].(string); ok && strings.TrimSpace(cmd) != "" {
		return clipRunes("$ "+cmd, 240)
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return ""
	}
	return clipRunes(string(raw), 240)
}

func clipRunes(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "…"
}

// copyStateLocked returns a value copy suitable to send while h.mu is
// released. Empty slices stay empty JSON arrays, never null.
func (h *serveHub) copyStateLocked() mobileState {
	st := h.state
	st.Sessions = make([]mobileSession, len(h.state.Sessions))
	copy(st.Sessions, h.state.Sessions)
	st.Settings = make([]mobileSetting, len(h.state.Settings))
	copy(st.Settings, h.state.Settings)
	st.Transcript = make([]mobileTranscriptItem, len(h.state.Transcript))
	copy(st.Transcript, h.state.Transcript)
	return st
}
