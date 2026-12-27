package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

// Discovery only establishes that a local model is listed. A late catalog
// response must not undo a failed model load or a successful first reply.
func (a *App) localCatalogOnly(state int) bool {
	return state == 1 && config.IsLocalProvider(a.provider)
}

func (a *App) observeReply(msg tea.Msg) {
	if !config.IsLocalProvider(a.provider) || a.chatModel.turnInterrupted {
		return
	}
	switch m := msg.(type) {
	case AgentErrorMsg:
		if m.Error != nil && ClassifyProviderError(m.Error.Error()) == ProviderErrLoad {
			a.localReply = "failed"
		}
	case AgentDoneMsg:
		if strings.TrimSpace(m.FullResponse) != "" {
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
