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
		if !a.matchesReply(m.Target) || m.Error == nil {
			return
		}
		switch ClassifyProviderError(m.Error.Error()) {
		case ProviderErrLoad:
			a.localReply = "failed"
		case ProviderErrConnection:
			a.localReply = "unavailable"
		case ProviderErrTimeout:
			a.localReply = "timeout"
		case ProviderErrModelNotFound:
			a.localReply = "missing"
		case ProviderErrContext:
			a.localReply = "context"
		default:
			return
		}
		a.syncLocalSetup()

	case AgentDoneMsg:
		if a.matchesReply(m.Target) && strings.TrimSpace(ansi.Strip(m.FullResponse)) != "" {
			a.localReply = "answered"
			a.syncLocalSetup()
		}
	}
}

// ProviderState shares the same local inference evidence with /diagnose and the footer.
func (a *App) ProviderState() (string, string) {
	if config.IsLocalProvider(a.provider) {
		switch a.localReply {
		case "unavailable":
			return "unavailable", config.LocalStep(a.provider)
		case "timeout":
			return "timed out", "Check the local server before retrying."
		case "missing":
			return "model missing", "Use /login to choose a listed model."
		case "context":
			return "context limit", "Resend a shorter question. See Logs for details."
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

func (a *App) syncLocalSetup() {
	switch a.localReply {
	case "unavailable", "failed", "missing", "timeout":
		a.homeModel.SetSetupRequired(true)
	case "answered", "context":
		a.homeModel.SetSetupRequired(false)
	default:
		a.homeModel.SetSetupRequired(a.providerReadiness >= 2)
	}
}
