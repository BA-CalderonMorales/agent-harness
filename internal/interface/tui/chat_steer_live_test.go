package tui

import (
	"testing"
	"time"
)

func TestLiveMidTurnSteeringAllModes(t *testing.T) {
	for _, mode := range []string{"manual", "auto", "plan", "chat"} {
		t.Run(mode, func(t *testing.T) {
			h := newSubmitDebounceHarness()
			h.model.SetAgentMode(mode)

			// Start turn and stream partial text.
			u, _ := h.model.Update(AgentStartMsg{Timestamp: time.Now()})
			h.model = u.(ChatModel)
			u, _ = h.model.Update(AgentChunkMsg{Text: "Partial draft...", Timestamp: time.Now()})
			h.model = u.(ChatModel)

			// Submit steer mid-turn.
			h.model.textarea.SetValue("switch to summary")
			chat, cmd := h.model.doSubmit()
			h.model = chat
			if cmd == nil {
				t.Fatalf("mode %s: expected steer request cmd", mode)
			}
			req, ok := cmd().(AgentSteerRequestMsg)
			if !ok || req.Text != "switch to summary" {
				t.Fatalf("mode %s: got %#v, want AgentSteerRequestMsg", mode, req)
			}

			// Cancel lands: partial text stays, steer submits immediately, user bubble not duplicated.
			u, _ = h.model.Update(AgentCancelMsg{})
			h.model = u.(ChatModel)
			if len(h.subs) != 1 || h.subs[0] != "switch to summary" {
				t.Fatalf("mode %s: subs = %v, want [switch to summary]", mode, h.subs)
			}
			var foundPartial, userCount, escNotice int
			for _, m := range h.model.messages {
				if m.Role == "assistant" && m.Content == "Partial draft..." && !m.Thinking {
					foundPartial++
				}
				if m.Role == "user" && m.Content == "switch to summary" {
					userCount++
				}
				if m.Role == "system" && m.Content == "Agent execution cancelled by user (ESC)" {
					escNotice++
				}
			}
			if foundPartial != 1 {
				t.Fatalf("mode %s: partial assistant draft lost: %+v", mode, h.model.messages)
			}
			if userCount != 1 {
				t.Fatalf("mode %s: user steer bubble count = %d, want 1", mode, userCount)
			}
			if escNotice != 0 {
				t.Fatalf("mode %s: steering should not emit ESC cancellation notice", mode)
			}
		})
	}
}

func TestAppSteerCancelsActiveTurnAndEscClearsQueue(t *testing.T) {
	app := NewApp()
	cancelled := false
	app.SetAgentCancelFunc(func() { cancelled = true })
	app.chatModel.QueueUserSubmit("redirect")

	updated, cmd := app.Update(AgentSteerRequestMsg{Text: "redirect"})
	app = updated.(*App)
	if !cancelled {
		t.Fatal("AgentSteerRequestMsg did not cancel the active turn")
	}
	if cmd == nil {
		t.Fatal("AgentSteerRequestMsg did not emit AgentCancelMsg")
	}
	if _, ok := cmd().(AgentCancelMsg); !ok {
		t.Fatalf("got %T, want AgentCancelMsg", cmd())
	}

	// Explicit Esc clears queued steers so it stops cleanly.
	app.chatModel.QueueUserSubmit("should not fire")
	app.chatModel.clearPendingSteer()
	if len(app.chatModel.GetSteerQueue()) != 0 {
		t.Fatal("clearPendingSteer did not drain steerQueue")
	}
}
