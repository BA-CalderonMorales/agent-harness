package main

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/persona"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
)

func (h *serveHub) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	h.mu.Lock()
	st := h.copyStateLocked()
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, st)
}

type serveChatRequest struct {
	Message string `json:"message"`
}

func (h *serveHub) handleChat(w http.ResponseWriter, r *http.Request) {
	var req serveChatRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}
	if len(msg) > 200000 {
		writeError(w, http.StatusBadRequest, "message is too long")
		return
	}
	if strings.HasPrefix(msg, "/") {
		h.handleChatCommand(w, msg)
		return
	}

	h.mu.Lock()
	if h.turn != nil {
		h.mu.Unlock()
		writeError(w, http.StatusConflict, "A turn is already running. Stop it first.")
		return
	}
	turn := &serveTurn{
		events: make(chan serveEvent, 4096),
		done:   make(chan struct{}),
	}
	h.turn = turn
	h.state.Busy = true
	h.mu.Unlock()

	flusher := writeSSEHeaders(w)
	go func() {
		defer h.finishTurn(turn)
		h.app.handleUserSubmit(msg, h.tui)
	}()

	for {
		select {
		case ev := <-turn.events:
			if err := writeServeEvent(w, flusher, ev); err != nil {
				h.cancelActiveTurn()
				return
			}
			if ev.Type == "end" {
				return
			}
		case <-turn.done:
			for {
				select {
				case ev := <-turn.events:
					if err := writeServeEvent(w, flusher, ev); err != nil {
						return
					}
					if ev.Type == "end" {
						return
					}
				default:
					return
				}
			}
		case <-r.Context().Done():
			h.cancelActiveTurn()
			return
		}
	}
}

func (h *serveHub) handleChatCommand(w http.ResponseWriter, text string) {
	h.mu.Lock()
	if h.turn != nil {
		h.mu.Unlock()
		writeError(w, http.StatusConflict, "A turn is already running. Stop it first.")
		return
	}
	result, err := h.runCommandLocked(text)
	st := h.copyStateLocked()
	h.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	flusher := writeSSEHeaders(w)
	if strings.TrimSpace(result) != "" {
		_ = writeServeEvent(w, flusher, serveEvent{Type: "command_result", Text: result})
	}
	_ = writeServeEvent(w, flusher, serveEvent{Type: "end", State: &st})
}

// runCommandLocked runs a slash command through the live registry. The
// caller holds h.mu. Commands that only make sense in the terminal modal
// UI are answered with a pointer to the matching mobile screen.
func (h *serveHub) runCommandLocked(text string) (string, error) {
	fields := strings.Fields(text)
	name := strings.ToLower(fields[0])
	switch name {
	case "/new":
		(&tuiSessionsDelegate{app: h.app, tuiApp: h.tui}).OnSessionNew()
		h.refreshLocked()
		return "Started a new chat.", nil
	case "/settings":
		return "Settings are in the Settings tab.", nil
	case "/sessions":
		return "Sessions are in the Sessions tab.", nil
	case "/login", "/provider":
		return "Use Change under Settings → Connection to switch providers.", nil
	case "/models":
		return "Set the model in Settings, or use /model <name>.", nil
	case "/reset":
		return "Resetting credentials and sessions is not available from chat; use /clear to clear this chat.", nil
	case "/quit", "/exit":
		return "Close the app to stop the server.", nil
	}
	result, handled, err := h.app.cmdRegistry.Handle(text)
	if err != nil {
		return "", err
	}
	if !handled {
		return "Unknown command: " + text, nil
	}
	if commands.IsQuit(result) {
		return "Close the app to stop the server.", nil
	}
	if commands.IsSettings(result) {
		return "Settings are in the Settings tab.", nil
	}
	h.refreshLocked()
	return result, nil
}

func (h *serveHub) handleCancel(w http.ResponseWriter, r *http.Request) {
	h.cancelActiveTurn()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type serveApprovalRequest struct {
	ID       string `json:"id"`
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

func (h *serveHub) handleApproval(w http.ResponseWriter, r *http.Request) {
	var req serveApprovalRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	note := strings.TrimSpace(req.Note)
	switch decision {
	case "approve", "approve_all", "approve-all", "reject":
	default:
		writeError(w, http.StatusBadRequest, "unknown approval decision")
		return
	}
	h.mu.Lock()
	pending, ok := h.pendingApprovals[req.ID]
	if ok {
		delete(h.pendingApprovals, req.ID)
	}
	h.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "Approval request not found or already resolved.")
		return
	}
	switch decision {
	case "approve":
		pending.Respond(approval.DecisionApprove)
	case "approve_all", "approve-all":
		pending.Respond(approval.DecisionApproveAll)
	case "reject":
		if note != "" {
			pending.RespondSuggest(approval.DecisionReject, note)
		} else {
			pending.Respond(approval.DecisionReject)
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type serveQuestionRequest struct {
	ID        string `json:"id"`
	Answer    string `json:"answer"`
	Cancelled bool   `json:"cancelled"`
}

func (h *serveHub) handleQuestion(w http.ResponseWriter, r *http.Request) {
	var req serveQuestionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	answer := strings.TrimSpace(req.Answer)
	if !req.Cancelled && answer == "" {
		writeError(w, http.StatusBadRequest, "answer is required")
		return
	}
	h.mu.Lock()
	pending, ok := h.pendingQuestions[req.ID]
	if ok {
		delete(h.pendingQuestions, req.ID)
	}
	h.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "Question not found or already answered.")
		return
	}
	if req.Cancelled {
		pending.Cancel()
	} else {
		pending.Respond(answer)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type serveSettingRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func (h *serveHub) handleSetting(w http.ResponseWriter, r *http.Request) {
	var req serveSettingRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	key := strings.TrimSpace(strings.ToLower(req.Key))
	if key == "" {
		writeError(w, http.StatusBadRequest, "setting key is required")
		return
	}
	h.mu.Lock()
	if h.turn != nil {
		h.mu.Unlock()
		writeError(w, http.StatusConflict, "Wait for the current turn to finish or stop it first.")
		return
	}
	if key == "provider" {
		h.mu.Unlock()
		writeError(w, http.StatusBadRequest, "Use the connection screen to switch providers.")
		return
	}
	known := false
	for _, s := range h.app.getSettings() {
		if s.Key == key {
			known = true
			break
		}
	}
	if !known {
		h.mu.Unlock()
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown setting %q", key))
		return
	}
	if err := validateMobileSetting(key, req.Value); err != nil {
		h.mu.Unlock()
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	(&tuiSettingsDelegate{app: h.app, tuiApp: h.tui}).OnSettingChange(key, req.Value)
	h.androidFirstRun = false
	h.refreshLocked()
	st := h.copyStateLocked()
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"state": st})
}

func validateMobileSetting(key, value string) error {
	switch key {
	case "permissions":
		if _, err := config.ParsePermissionMode(value); err != nil {
			return err
		}
	case "execution_mode":
		if _, err := approval.ParseExecutionMode(value); err != nil {
			return err
		}
	case "persona":
		if _, err := persona.Parse(value); err != nil {
			return err
		}
	case "reasoning_effort":
		if !slices.Contains(config.EffortLevels, value) {
			return fmt.Errorf("reasoning effort must be low, medium, or high")
		}
	case "temperature":
		f, err := strconv.ParseFloat(value, 64)
		if err != nil || f < 0 || f > 2 {
			return fmt.Errorf("temperature must be a number between 0.0 and 2.0")
		}
	case "max_tokens", "context_length":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 {
			return fmt.Errorf("%s must be a positive integer", key)
		}
	case "perm_read", "perm_write", "perm_delete", "perm_execute":
		if value != "true" && value != "false" {
			return fmt.Errorf("%s must be true or false", key)
		}
	case "endpoint_url":
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("endpoint URL is required")
		}
	case "model":
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("model is required")
		}
	}
	return nil
}

func (h *serveHub) handleLogs(w http.ResponseWriter, r *http.Request) {
	entries := diag.Recent()
	if len(entries) > 250 {
		entries = entries[len(entries)-250:]
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}
