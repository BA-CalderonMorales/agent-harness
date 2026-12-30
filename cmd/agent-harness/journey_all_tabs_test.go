package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

func TestJourneyAllSixTabsEndToEnd(t *testing.T) {
	prevDebounce := tui.SubmitDebounceDuration
	tui.SubmitDebounceDuration = 0
	t.Cleanup(func() { tui.SubmitDebounceDuration = prevDebounce })

	journeyHome(t)
	app := bootJourneyApp(t)
	app.client = &llm.MockClient{}
	// Seed a log entry so Logs tab exercises cursor, detail, filter, and delete.
	app.tuiApp = wireJourneyTUI(t, app)
	screen := newJourneyScreen(t, app.tuiApp, 120, 30)
	app.tuiApp.Send(mustLogEntry("info", "journey.seed", "seeded diagnostic entry"))
	screen.Pump()

	// 1. Home: tab order puts Projects immediately right of Chat.
	screen.AssertContains("Home", "Chat", "Projects", "Sessions", "Logs", "Settings")
	if !strings.Contains(screen.Text(), "Home     Chat     Projects     Sessions     Logs     Settings") {
		t.Fatalf("unexpected tab bar order:\n%s", screen.Text())
	}
	screen.Keys("p")
	screen.Pump()
	screen.AssertContains("Connect a model")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEsc})

	// Home 'n' must survive SessionAutoApprovedMsg and land on Chat.
	screen.Keys("n")
	screen.Pump()
	screen.AssertContains("Start a conversation")

	// 2. Chat: insert, Shift+Tab mode ring, /approve-all, /project new/add.
	screen.Keys("i")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyShiftTab})
	screen.AssertContains("auto: no prompts")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyShiftTab})
	screen.AssertContains("plan: read only")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyShiftTab})
	screen.AssertContains("chat: no tools")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyShiftTab})
	screen.AssertContains("manual: ask")

	// Type /approve-all and verify live auto: session without breaking msgChan.
	screen.Type("/approve-all")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.AssertContains("auto: session")
	screen.Type("/approve-all off")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.AssertContains("manual: ask")

	// Seed a real message in current session so it appears in Projects & Sessions.
	app.session.AddMessage(types.Message{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "seed question"}}, Timestamp: time.Now()})
	_, _ = app.sessionManager.SaveCurrent()
	app.refreshProjectsUI(app.tuiApp)
	screen.Pump()

	screen.Type("/project new Sprint")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.Type("/project add Sprint")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEsc})

	// 3. Projects (tab 3 — right of Chat): create, describe, rename, new chat, unfile, delete.
	screen.Keys("3")
	screen.Pump()
	screen.AssertContains("Projects", "Sprint")
	screen.Keys("n")
	screen.Type("Docs")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.AssertContains("Docs")

	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyDown}) // move to Docs
	screen.Keys("e")
	screen.Type("API guides")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.AssertContains("API guides")

	screen.Keys("r")
	for i := 0; i < 4; i++ {
		screen.SendAndPump(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	screen.Type("Guides")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.AssertContains("Guides")

	// New chat inside project switches cleanly to Chat.
	screen.Keys("c")
	screen.Pump()
	screen.AssertContains("Start a conversation")

	// Return to Projects, test delete cancel (n) and delete confirm (y).
	screen.Keys("3")
	screen.Pump()
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyDown})
	screen.Keys("d")
	screen.Keys("n")
	screen.AssertContains("Guides")
	screen.Keys("d")
	screen.Keys("y")
	screen.Pump()
	screen.AssertNotContains("Guides")

	// 4. Sessions (tab 4): shows [Sprint] project badge and opens session on Enter.
	screen.Keys("4")
	screen.Pump()
	screen.AssertContains("Sessions", "[Sprint]")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.Pump()
	screen.AssertContains("seed question")

	// 5. Logs (tab 5): jump to latest seeded entry, detail modal open/close, filter, delete.
	screen.Keys("5")
	screen.Pump()
	screen.Keys("G")
	screen.Pump()
	screen.AssertContains("Logs", "journey.seed")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEnter})
	screen.AssertContains("seeded diagnostic entry")
	screen.SendAndPump(tea.KeyMsg{Type: tea.KeyEsc})
	screen.Keys("f")
	screen.Pump()
	screen.Keys("f")
	screen.Pump()
	screen.Keys("f")
	screen.Pump()
	screen.Keys("x")
	screen.Pump()

	// 6. Settings (tab 6): opens cleanly, navigates, reloads with r.
	screen.Keys("6")
	screen.Pump()
	screen.AssertContains("Settings", "Provider")
	screen.Keys("j")
	screen.Keys("r")
	screen.Pump()
	screen.AssertFitsWidth(120)
}

func mustLogEntry(level, site, msg string) tea.Msg {
	return diagLogEntryMsg(level, site, msg)
}

func diagLogEntryMsg(level, site, msg string) tea.Msg {
	return tui.LogEntryMsg{Entry: diag.Entry{Level: level, Site: site, Message: msg, Timestamp: time.Now()}}
}
