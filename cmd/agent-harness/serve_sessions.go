package main

import (
	"net/http"
	"strings"
)

func (h *serveHub) handleSessionNew(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	if h.turn != nil {
		h.mu.Unlock()
		writeError(w, http.StatusConflict, "Wait for the current turn to finish or stop it first.")
		return
	}
	(&tuiSessionsDelegate{app: h.app, tuiApp: h.tui}).OnSessionNew()
	h.refreshLocked()
	st := h.copyStateLocked()
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"state": st})
}

type serveSessionRequest struct {
	ID string `json:"id"`
}

func (h *serveHub) handleSessionSelect(w http.ResponseWriter, r *http.Request) {
	var req serveSessionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		writeError(w, http.StatusBadRequest, "session id is required")
		return
	}
	h.mu.Lock()
	if h.turn != nil {
		h.mu.Unlock()
		writeError(w, http.StatusConflict, "Wait for the current turn to finish or stop it first.")
		return
	}
	if _, err := h.app.sessionManager.ReadSession(id); err != nil {
		h.mu.Unlock()
		writeError(w, http.StatusNotFound, "Session not found.")
		return
	}
	h.app.loadSession(id, h.tui)
	if h.app.session == nil || h.app.session.ID != id {
		h.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "Could not load that session.")
		return
	}
	h.refreshLocked()
	st := h.copyStateLocked()
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"state": st})
}

func (h *serveHub) handleSessionDelete(w http.ResponseWriter, r *http.Request) {
	var req serveSessionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		writeError(w, http.StatusBadRequest, "session id is required")
		return
	}
	h.mu.Lock()
	if h.turn != nil {
		h.mu.Unlock()
		writeError(w, http.StatusConflict, "Wait for the current turn to finish or stop it first.")
		return
	}
	if _, err := h.app.sessionManager.ReadSession(id); err != nil {
		h.mu.Unlock()
		writeError(w, http.StatusNotFound, "Session not found.")
		return
	}
	h.app.deleteSession(id, h.tui)
	if _, err := h.app.sessionManager.ReadSession(id); err == nil {
		h.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "Could not delete that session.")
		return
	}
	h.refreshLocked()
	st := h.copyStateLocked()
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"state": st})
}
