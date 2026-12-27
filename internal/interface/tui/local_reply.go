package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

// Discovery only establishes that a local model is listed. A late catalog
// response must not undo a failed model load or a successful first reply.
func (a *App) localCatalogOnly(state int) bool {
	return state == 1 && config.IsLocalProvider(a.provider)
}

// ReplyTarget travels with the request so late results cannot verify a different selection.
type ReplyTarget struct{ Provider, Model, Endpoint string }

func (a *App) matchesReply(t ReplyTarget) bool {
	return t.Provider == a.provider && t.Model == a.chatModel.model && strings.TrimRight(t.Endpoint, "/") == a.probeEndpoint
}

func (a *App) observeReply(msg tea.Msg) {
	if !config.IsLocalProvider(a.provider) || a.chatModel.turnInterrupted {
		return
	}
	switch m := msg.(type) {
	case AgentErrorMsg:
		if a.matchesReply(m.Target) && m.Error != nil && ClassifyProviderError(m.Error.Error()) == ProviderErrLoad {
			a.localReply = "failed"
		}
	case AgentDoneMsg:
		if a.matchesReply(m.Target) && strings.TrimSpace(ansi.Strip(m.FullResponse)) != "" {
			a.localReply = "answered"
		}
	}
}

// ProviderState shares the same local inference evidence with /diagnose and the footer.
func (a *App) ProviderState() (string, string) {
	if config.IsLocalProvider(a.provider) {
		switch a.localReply {
		case "failed":
			return "load failed", "Use /login to change provider or model."
		case "answered":
			return "ready", "Text reply received."
		}
		if a.providerReadiness == 1 {
			return "listed", "Send a message to test inference."
		}
	}
	return llm.ProviderReadiness(a.providerReadiness).String(), a.providerReadinessMsg
}

// Model and session changes arrive on the UI thread. Reuse only the
// local endpoint, never a stored credential or a previous provider.
func (a *App) activateModel(model string) {
	a.SetChatModel(model)
	if !config.IsLocalProvider(a.provider) || a.probeProvider != a.provider || a.probeModel == model {
		return
	}
	p := llm.NewHTTPProber(a.provider, "", a.probeEndpoint)
	p.Model = model
	a.StartProviderProbe(p)
}
