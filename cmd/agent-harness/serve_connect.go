package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config/secure"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

type serveProvider struct {
	ID              string `json:"id"`
	Label           string `json:"label"`
	Blurb           string `json:"blurb"`
	Local           bool   `json:"local"`
	NeedsKey        bool   `json:"needsKey"`
	DefaultEndpoint string `json:"defaultEndpoint"`
	DefaultModel    string `json:"defaultModel"`
	HasStoredKey    bool   `json:"hasStoredKey"`
	Current         bool   `json:"current"`
}

type serveModel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Provider   string `json:"provider"`
	ContextLen int    `json:"contextLen,omitempty"`
	IsDefault  bool   `json:"isDefault"`
}

func isLoginProvider(provider string) bool {
	for _, id := range tui.LoginProviders() {
		if id == provider {
			return true
		}
	}
	return false
}

func (h *serveHub) handleProviders(w http.ResponseWriter, r *http.Request) {
	cm := secure.NewCredentialManager()
	h.mu.Lock()
	current := h.app.config.Provider
	h.mu.Unlock()
	out := make([]serveProvider, 0, len(tui.LoginProviders()))
	for _, id := range tui.LoginProviders() {
		_, hasStored := h.app.storedKeyForProvider(id, cm)
		local := config.IsLocalProvider(id)
		out = append(out, serveProvider{
			ID:              id,
			Label:           tui.ConnectionLabel(id),
			Blurb:           tui.ProviderBlurb(id),
			Local:           local,
			NeedsKey:        !local,
			DefaultEndpoint: config.DefaultEndpointForProvider(id),
			DefaultModel:    config.DefaultModelForProvider(id),
			HasStoredKey:    hasStored,
			Current:         id == current,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": out, "current": current})
}

type serveLoginModelsRequest struct {
	Provider string `json:"provider"`
	APIKey   string `json:"api_key"`
	Endpoint string `json:"endpoint"`
}

func validEndpointURL(endpoint string) bool {
	return strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://")
}

func (h *serveHub) handleLoginModels(w http.ResponseWriter, r *http.Request) {
	var req serveLoginModelsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if !isLoginProvider(provider) {
		writeError(w, http.StatusBadRequest, "unknown provider")
		return
	}
	local := config.IsLocalProvider(provider)
	apiKey := strings.TrimSpace(req.APIKey)
	if !local && apiKey == "" {
		if stored, ok := h.app.storedKeyForProvider(provider, secure.NewCredentialManager()); ok {
			apiKey = stored
		}
	}
	if local {
		apiKey = provider
	}
	endpoint := strings.TrimSpace(req.Endpoint)
	if endpoint == "" {
		endpoint = config.DefaultEndpointForProvider(provider)
	}
	if !validEndpointURL(endpoint) {
		writeError(w, http.StatusBadRequest, "endpoint must start with http:// or https://")
		return
	}

	h.mu.Lock()
	currentProvider := h.app.config.Provider
	currentModel := h.app.config.Model
	h.mu.Unlock()
	defaultID := config.DefaultModelForProvider(provider)
	if provider == currentProvider && currentModel != "" {
		defaultID = currentModel
	}
	catalog := getModelsForProvider(provider, defaultID)
	contextByID := make(map[string]int, len(catalog))
	for _, item := range catalog {
		contextByID[item.ID] = item.ContextLen
	}

	client := llm.NewHTTPClientWithBaseURL(provider, apiKey, endpoint)
	client.HTTPClient.Timeout = 4 * time.Second
	ids, err := client.ListModels()
	warning := ""
	models := make([]serveModel, 0)
	if err == nil && len(ids) > 0 {
		for _, id := range ids {
			models = append(models, serveModel{
				ID:         id,
				Name:       id,
				Provider:   provider,
				ContextLen: contextByID[id],
				IsDefault:  id == defaultID,
			})
		}
	} else {
		if err != nil {
			warning = "Live model list unavailable: " + err.Error() + ". Showing catalog defaults; you can still type a model id."
		} else {
			warning = "Endpoint returned no models. Showing catalog defaults; you can still type a model id."
		}
		for _, item := range catalog {
			models = append(models, serveModel{
				ID:         item.ID,
				Name:       item.Name,
				Provider:   item.Provider,
				ContextLen: item.ContextLen,
				IsDefault:  item.IsDefault,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models, "warning": warning})
}

type serveConnectRequest struct {
	Provider string `json:"provider"`
	APIKey   string `json:"api_key"`
	Model    string `json:"model"`
	Endpoint string `json:"endpoint"`
}

func (h *serveHub) handleConnect(w http.ResponseWriter, r *http.Request) {
	var req serveConnectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if !isLoginProvider(provider) {
		writeError(w, http.StatusBadRequest, "unknown provider")
		return
	}
	local := config.IsLocalProvider(provider)
	apiKey := strings.TrimSpace(req.APIKey)
	model := strings.TrimSpace(req.Model)
	endpoint := strings.TrimSpace(req.Endpoint)
	if endpoint != "" && !validEndpointURL(endpoint) {
		writeError(w, http.StatusBadRequest, "endpoint must start with http:// or https://")
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.turn != nil {
		writeError(w, http.StatusConflict, "Wait for the current turn to finish or stop it first.")
		return
	}
	if !local && apiKey == "" {
		if _, ok := h.app.storedKeyForProvider(provider, secure.NewCredentialManager()); !ok {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("API key required for %s.", tui.ConnectionLabel(provider)))
			return
		}
	}
	h.app.completeLogin(provider, apiKey, model, h.tui)
	if h.app.config.Provider != provider {
		writeError(w, http.StatusInternalServerError, "Could not save the current session before switching.")
		return
	}
	if endpoint != "" && endpoint != h.app.config.EndpointURL {
		(&tuiSettingsDelegate{app: h.app, tuiApp: h.tui}).OnSettingChange("endpoint_url", endpoint)
	}
	h.app.bootNotice = ""
	h.androidFirstRun = false
	h.refreshLocked()
	st := h.copyStateLocked()
	writeJSON(w, http.StatusOK, map[string]any{"state": st})
}
