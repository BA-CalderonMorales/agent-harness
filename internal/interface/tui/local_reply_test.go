package tui

import (
	"errors"
	"strings"
	"testing"
)

func TestLocalReplyState(t *testing.T) {
	a := NewApp()
	a.width = 100
	a.SetRuntimeContext("lemonade", "", "")
	a.SetChatModel("selected")
	a.providerReadiness = 1
	check := func(want string) {
		t.Helper()
		if got := a.renderStatusBar(); !strings.Contains(got, want) {
			t.Fatalf("expected %s in %q", want, got)
		}
	}
	check("[listed]")
	a.observeReply(AgentErrorMsg{Error: errors.New("LLM API error 500: FastFlowLM failed to start")})
	check("[load failed]")
	a.observeReply(AgentDoneMsg{})
	check("[load failed]")
	a.observeReply(AgentDoneMsg{FullResponse: "OK"})
	check("[ready]")
	a.SetChatModel("another")
	check("[listed]")
}

func TestLocalReplyCost(t *testing.T) {
	a := NewApp()
	a.width = 120
	for _, provider := range []string{"lemonade", "openrouter"} {
		a.SetRuntimeContext(provider, "", "")
		a.SetTelemetry(42, 8192, 0.01)
		if status := a.renderStatusBar(); strings.Contains(status, "$0.01") != (provider == "openrouter") {
			t.Errorf("unexpected cost display for %s in %q", provider, status)
		}
	}
}

func TestIdleTickDoesNotStartAnotherStreamListener(t *testing.T) {
	a := NewApp()
	if _, cmd := a.Update(timerTickMsg{}); cmd != nil {
		t.Fatal("idle timer tick should not start a competing message listener")
	}
}

func TestStaleProbeContinuesListening(t *testing.T) {
	a := NewApp()
	a.providerReadinessGen = 2
	_, next := a.Update(ProviderReadinessMsg{Gen: 1, Readiness: 1})
	if next == nil {
		t.Fatal("stale probe consumed the only listener")
	}
	a.Send(ProviderReadinessMsg{Gen: 2, Readiness: 2})
	a.Update(next())
	if a.providerReadiness != 2 {
		t.Fatal("lost current result")
	}
}
