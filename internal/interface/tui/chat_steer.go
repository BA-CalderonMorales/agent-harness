package tui

import tea "github.com/charmbracelet/bubbletea"

// AgentSteerRequestMsg asks the host App to immediately cancel the in-flight
// turn so a queued steering message can execute right away across all modes.
type AgentSteerRequestMsg struct {
	Text string
}

// submitLiveSteer records a mid-turn user message as already shown and asks
// the host to interrupt the running turn so steering runs immediately.
func (m *ChatModel) submitLiveSteer(text string) tea.Cmd {
	m.QueueUserSubmit(text)
	return func() tea.Msg {
		return AgentSteerRequestMsg{Text: text}
	}
}

// clearPendingSteer drops queued steering messages on explicit Esc stop so
// manual cancellation halts cleanly without launching another turn.
func (m *ChatModel) clearPendingSteer() {
	m.steerQueue = nil
}

// popNextSteer removes and returns the next queued steer message, if any.
func (m *ChatModel) popNextSteer() (queuedSubmit, bool) {
	if len(m.steerQueue) == 0 {
		return queuedSubmit{}, false
	}
	next := m.steerQueue[0]
	m.steerQueue = m.steerQueue[1:]
	return next, true
}
