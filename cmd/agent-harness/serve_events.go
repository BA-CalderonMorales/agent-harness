package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

// pump drains the headless TUI event channel for the life of the server.
// The channel must always have a reader or Send drops messages once its
// buffer fills.
func (h *serveHub) pump() {
	for msg := range h.tui.Events() {
		h.handleEvent(msg)
	}
}

func (h *serveHub) handleEvent(msg any) {
	switch e := msg.(type) {
	case serveDrainBarrier:
		close(e.done)
		return
	case tui.AgentStartMsg:
		h.emit(serveEvent{Type: "start"})
	case tui.AgentConnectingMsg:
		if e.Endpoint != "" {
			h.emit(serveEvent{Type: "status", Text: "Connecting to " + e.Endpoint + "…"})
		}
	case tui.AgentChunkMsg:
		if e.Text != "" {
			h.emit(serveEvent{Type: "delta", Text: e.Text})
		}
	case tui.AgentThinkingMsg:
		if e.Text != "" {
			h.emit(serveEvent{Type: "thinking", Text: e.Text})
		}
	case tui.AgentToolStartMsg:
		h.emit(serveEvent{
			Type:     "tool_start",
			ID:       e.ToolID,
			Name:     e.ToolName,
			Display:  e.DisplayName,
			Activity: e.ActivityDesc,
			Input:    e.Input,
		})
	case tui.AgentToolDoneMsg:
		ok := e.Success
		h.emit(serveEvent{
			Type:    "tool_done",
			ID:      e.ToolID,
			Success: &ok,
			Output:  clipRunes(e.Output, 8000),
		})
	case tui.AgentSystemNoteMsg:
		if strings.TrimSpace(e.Text) != "" {
			h.emit(serveEvent{Type: "note", Text: e.Text})
		}
	case tui.StatusMsg:
		if strings.TrimSpace(e.Text) != "" {
			h.emit(serveEvent{Type: "note", Text: e.Text})
		}
	case tui.AgentDoneMsg:
		h.mu.Lock()
		if h.turn != nil {
			h.turn.finalResponse = e.FullResponse
			h.turn.toolCalls = e.ToolCalls
		}
		h.mu.Unlock()
	case tui.AgentErrorMsg:
		if e.Error != nil {
			h.mu.Lock()
			if h.turn != nil {
				h.turn.finalError = e.Error.Error()
			}
			h.mu.Unlock()
		}
	case tui.ApprovalRequestMsg:
		h.addApproval(e.Request)
	case tui.QuestionRequestMsg:
		h.addQuestion(e.Request)
	case tui.ClearChatMsg:
		h.mu.Lock()
		h.state.Transcript = make([]mobileTranscriptItem, 0)
		h.mu.Unlock()
	case tui.SessionActivatedMsg:
		h.applySessionActivated(e)
	case tui.SessionsRefreshedMsg:
		h.mu.Lock()
		h.state.Sessions = convertSessionInfos(e.Sessions)
		h.mu.Unlock()
	case tui.SettingsUpdatedMsg:
		h.applySettingsUpdated(e.Settings)
	case tui.ModelChangedMsg:
		h.mu.Lock()
		if e.Model != "" {
			h.state.Model = e.Model
		}
		h.syncReadyLocked()
		h.mu.Unlock()
	}
}

func (h *serveHub) applySessionActivated(e tui.SessionActivatedMsg) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.state.ActiveSession = e.SessionID
	if e.Model != "" {
		h.state.Model = e.Model
	}
	h.state.Persona = e.Persona
	h.state.Transcript = transcriptFromMessages(e.Transcript)
	h.state.Sessions = convertSessionInfos(e.Sessions)
	if e.PermissionMode != "" {
		h.state.PermissionMode = e.PermissionMode
	}
	if e.EstTokens > 0 {
		// Context estimate is exposed through telemetry, not state fields.
		_ = e.EstTokens
	}
	h.syncReadyLocked()
}

func (h *serveHub) applySettingsUpdated(rows []tui.Setting) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.state.Settings = convertSettings(rows)
	for _, s := range rows {
		switch s.Key {
		case "provider":
			h.state.Provider = s.Value
			h.state.ProviderLabel = tui.ConnectionLabel(s.Value)
			h.state.LocalProvider = isLocalProvider(s.Value)
		case "endpoint_url":
			h.state.Endpoint = s.Value
		case "model":
			if s.Value != "" {
				h.state.Model = s.Value
			}
		case "persona":
			h.state.Persona = s.Value
		case "permissions":
			h.state.PermissionMode = s.Value
		case "execution_mode":
			h.state.ExecutionMode = s.Value
		case "context_length":
			if n, err := strconv.Atoi(s.Value); err == nil {
				h.state.ContextLength = n
			}
		}
	}
	h.syncReadyLocked()
}

func isLocalProvider(provider string) bool {
	switch provider {
	case "local", "ollama", "flm", "lemonade":
		return true
	default:
		return false
	}
}

func (h *serveHub) emit(ev serveEvent) {
	h.mu.Lock()
	t := h.turn
	h.mu.Unlock()
	if t == nil {
		return
	}
	select {
	case t.events <- ev:
	default:
	}
}

func (h *serveHub) addApproval(req *approval.ApprovalRequest) {
	if req == nil {
		return
	}
	h.mu.Lock()
	t := h.turn
	if t == nil {
		h.mu.Unlock()
		req.Respond(approval.DecisionReject)
		return
	}
	id := req.Command.ID
	if id == "" {
		id = generateUUID()
		req.Command.ID = id
	}
	h.pendingApprovals[id] = req
	h.mu.Unlock()
	h.emit(serveEvent{
		Type:        "approval",
		ID:          id,
		Name:        req.Command.ToolName,
		Display:     req.Command.DisplayName,
		Command:     req.Command.Command,
		Description: req.Command.Description,
		Preview:     req.Command.Preview,
		Destructive: req.Command.IsDestructive,
	})
}

func (h *serveHub) addQuestion(req *tui.QuestionRequest) {
	if req == nil {
		return
	}
	h.mu.Lock()
	t := h.turn
	if t == nil {
		h.mu.Unlock()
		req.Cancel()
		return
	}
	id := generateUUID()
	h.pendingQuestions[id] = req
	h.mu.Unlock()
	h.emit(serveEvent{
		Type:     "question",
		ID:       id,
		Question: req.Question,
		Options:  append([]string(nil), req.Options...),
	})
}

// finishTurn runs after the agent turn goroutine returns. It detaches the
// turn, refreshes the state snapshot from the finished session, emits the
// final end event with that snapshot, and closes done so the SSE handler
// can finish. Events sent after this point are ignored because h.turn is nil.
func (h *serveHub) finishTurn(t *serveTurn) {
	// The TUI message channel is asynchronous: wait until the pump has
	// handled every message the turn sent before we snapshot the session
	// and emit the final end event. Otherwise the last error or done
	// message can arrive after the turn is detached.
	h.drainEvents()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.turn != t {
		return
	}
	h.turn = nil
	h.pendingApprovals = make(map[string]*approval.ApprovalRequest)
	h.pendingQuestions = make(map[string]*tui.QuestionRequest)
	h.refreshLocked()
	st := h.copyStateLocked()
	end := serveEvent{
		Type:      "end",
		Response:  t.finalResponse,
		ToolCalls: t.toolCalls,
		Cancelled: t.cancelled,
		Error:     t.finalError,
		State:     &st,
	}
	select {
	case t.events <- end:
	default:
	}
	close(t.done)
}

// serveDrainBarrier is queued on the headless TUI channel so finishTurn can
// wait until every earlier TUI message has been translated into events.
type serveDrainBarrier struct {
	done chan struct{}
}

// drainEvents waits for the event pump to catch up with the TUI channel.
func (h *serveHub) drainEvents() {
	if h.tui == nil {
		return
	}
	done := make(chan struct{})
	h.tui.Send(serveDrainBarrier{done: done})
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

// cancelActiveTurn marks the running turn as user-cancelled and asks the
// host to cancel its context. Pending approval and question requests are
// bound to that context, so they resolve as rejected/cancelled too.
func (h *serveHub) cancelActiveTurn() {
	h.mu.Lock()
	if h.turn != nil {
		h.turn.cancelled = true
	}
	h.mu.Unlock()
	if h.tui != nil {
		h.tui.CancelAgent()
	}
}
