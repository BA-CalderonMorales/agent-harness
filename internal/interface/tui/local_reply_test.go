package tui

import (
	"errors"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
	target := ReplyTarget{Provider: "lemonade", Model: "selected"}
	a.observeReply(AgentErrorMsg{Target: target, Error: errors.New("LLM API error 500: FastFlowLM failed to start")})
	check("[load failed]")
	a.observeReply(AgentDoneMsg{})
	check("[load failed]")
	a.observeReply(AgentDoneMsg{Target: target, FullResponse: "OK"})
	check("[ready]")
	a.SetChatModel("another")
	a.observeReply(AgentDoneMsg{Target: target, FullResponse: "late"})
	check("[listed]")
	a.observeReply(AgentErrorMsg{Target: target, Error: errors.New("FastFlowLM failed to start")})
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

func TestReprobeKeepsReplyForSameTarget(t *testing.T) {
	a := NewApp()
	a.SetRuntimeContext("lemonade", "low", "")
	a.SetChatModel("a")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"data":[{"id":"a"}]}`)) }))
	defer server.Close()
	p := llm.NewHTTPProber("lemonade", "", server.URL)
	p.Model = "a"
	probe := func(p *llm.HTTPProber) { a.StartProviderProbe(p); waitForCatalog(t, a) }
	probe(p)
	a.localReply = "failed"
	a.SetRuntimeContext("lemonade", "high", "")
	probe(p)
	if state, _ := a.ProviderState(); state != "load failed" {
		t.Fatal(state)
	}
	other := *p
	other.BaseURL += "/different"
	probe(&other)
	if state, _ := a.ProviderState(); state != "listed" {
		t.Fatal(state)
	}
}

func TestSwitchProbesNewLocalModel(t *testing.T) {
	a := NewApp()
	a.SetRuntimeContext("lemonade", "", "")
	a.SetChatModel("a")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"data":[{"id":"a"}]}`)) }))
	defer server.Close()
	p := llm.NewHTTPProber("lemonade", "", server.URL)
	p.Model = "a"
	gen := a.StartProviderProbe(p)
	waitForCatalog(t, a)
	a.Update(ModelChangedMsg{Model: "b"})
	if a.providerReadinessGen == gen || a.providerReadiness != 0 {
		t.Fatal("kept old catalog result")
	}
	waitForCatalog(t, a)
	if state, _ := a.ProviderState(); state != "warning" {
		t.Fatal(state)
	}
}

func waitForCatalog(t *testing.T, a *App) {
	t.Helper()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case msg := <-a.msgChan:
			if p, ok := msg.(ProviderReadinessMsg); ok && p.Gen == a.providerReadinessGen {
				a.Update(p)
				return
			}
		case <-timeout:
			t.Fatal("no catalog response")
		}
	}
}
