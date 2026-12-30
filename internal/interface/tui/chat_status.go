package tui

import (
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/persona"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"
	"strings"
	"time"
)

// streamingAssistant returns the in-progress assistant message by its
// stable ID. The streaming index drifts when a mid-turn prepend inserts
// at position 0, so lookups must never go by index alone.
func (m *ChatModel) streamingAssistant() *ChatMessage {
	if m.currentStreamingAssistantID == "" {
		return nil
	}
	for i := range m.messages {
		if m.messages[i].Role == "assistant" && m.messages[i].ID == m.currentStreamingAssistantID {
			m.currentStreamingAssistantIdx = i
			return &m.messages[i]
		}
	}
	return nil
}

// dropPlaceholderIfEmpty removes the in-progress assistant message when it
// never received content (cancelled or failed before the first token), so a
// dead turn leaves no dangling thinking message behind.
func (m *ChatModel) dropPlaceholderIfEmpty() {
	if msg := m.streamingAssistant(); msg != nil && strings.TrimSpace(msg.Content) == "" {
		for i := range m.messages {
			if m.messages[i].ID == m.currentStreamingAssistantID {
				m.messages = append(m.messages[:i], m.messages[i+1:]...)
				break
			}
		}
	}
	m.currentStreamingAssistantIdx = -1
	m.currentStreamingAssistantID = ""
	m.turnTools = nil
}

// formatElapsed formats a duration as human-readable string
func formatElapsed(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	mins := int(d.Minutes())
	secs := int(d.Seconds()) % 60
	return fmt.Sprintf("%dm%02ds", mins, secs)
}

// reasoningPreviewTruncate is the visible tail length of the live
// reasoning stream. The head of a reasoning trace is stale by the time
// it renders; the tail is where the model is now.
const reasoningPreviewTruncate = 100

// reasoningPreview renders the tail of the live reasoning stream for the
// wait state. Empty when the model sent no reasoning (or the default
// "Thinking..." placeholder is still in place).
func reasoningPreview(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || text == "Thinking..." {
		return ""
	}
	// Single line: reasoning paragraphs collapse for the preview.
	// Slice by runes so multi-byte UTF-8 characters are never split mid-rune.
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > reasoningPreviewTruncate {
		text = "…" + string(runes[len(runes)-reasoningPreviewTruncate:])
	}
	return text
}

// ConsumesTab returns whether this view consumes Tab key.
// When inline suggestions are showing, Tab is used for auto-completion.
//
// No repaint here: chunk-sized updates land dozens of times a second,
// and each full-transcript render (markdown included) is the streaming
// flicker. The turn timer's tick repaints everything accumulated — 4
// frames a second is smooth; a render per token is a strobe.
// currentReasoningText is the reasoning safe to persist on a message:
// empty while the thinking text is loop status ("Thinking...",
// "Connecting to …") — status drives the badge, never the record.
func (m ChatModel) currentReasoningText() string {
	if m.thinkingIsStatus {
		return ""
	}
	return m.thinkingText
}

func (m *ChatModel) updateOrCreateStreamingMessage(content string) {
	content = SanitizeTerminalText(content)
	parts := m.deriveParts(content)
	if msg := m.streamingAssistant(); msg != nil {
		msg.Content = content
		msg.bumpRev()
		msg.Parts = parts
		msg.ReasoningText = m.currentReasoningText()
		msg.ResponseTime = m.elapsed
		msg.StreamedChunks = m.chunkCount
		msg.Thinking = true
		msg.Turn = m.turnCounter
	} else {
		id := "assistant-" + uuid.NewString()
		m.messages = append(m.messages, ChatMessage{
			ID:             id,
			Role:           "assistant",
			Content:        content,
			Parts:          parts,
			Timestamp:      time.Now(),
			ReasoningText:  m.currentReasoningText(),
			ResponseTime:   m.elapsed,
			StreamedChunks: m.chunkCount,
			Thinking:       true,
			// Stamp the turn so follow-up derivation sees a text-only
			// reply as a completed turn, not as "nothing has run yet".
			Turn: m.turnCounter,
		})
		m.currentStreamingAssistantID = id
		m.currentStreamingAssistantIdx = len(m.messages) - 1
	}
}

// deriveParts splits the turn's stream buffer at the tool marks:
// prose runs alternate with the calls that interrupted them.
func (m *ChatModel) deriveParts(buffer string) []TurnPart {
	if len(m.turnTools) == 0 {
		return nil
	}
	parts := make([]TurnPart, 0, len(m.turnTools)+1)
	prev := 0
	for _, mark := range m.turnTools {
		at := mark.At
		if at > len(buffer) {
			at = len(buffer)
		}
		if at > prev {
			parts = append(parts, TurnPart{Text: buffer[prev:at]})
		}
		parts = append(parts, TurnPart{ToolID: mark.ToolID})
		prev = at
	}
	if prev < len(buffer) {
		parts = append(parts, TurnPart{Text: buffer[prev:]})
	}
	return parts
}

// finalizeStreamingMessage finalizes the streaming message for the current turn.
// The lookup goes by stable ID: a mid-turn prepend (provider probe,
// auto-save notice) shifts every index, and an index-based finalize used to
// write the reply into the wrong message - the user's bubble stayed empty
// while a system note absorbed the content.
func (m *ChatModel) finalizeStreamingMessage(content string) {
	m.finalizeStreamingMessageWithTPS(content, 0)
}

func (m *ChatModel) finalizeStreamingMessageWithTPS(content string, decodeTPS float64) {
	content = SanitizeTerminalText(content)
	parts := m.deriveParts(content)
	if msg := m.streamingAssistant(); msg != nil {
		msg.Content = content
		msg.bumpRev()
		msg.Parts = parts
		msg.ReasoningText = m.currentReasoningText()
		msg.Timestamp = time.Now()
		msg.ResponseTime = m.elapsed
		msg.DecodeTPS = decodeTPS
		msg.StreamedChunks = m.chunkCount
		msg.Thinking = false
		msg.Turn = m.turnCounter
	} else {
		m.messages = append(m.messages, ChatMessage{
			Role:           "assistant",
			Content:        content,
			Parts:          parts,
			Timestamp:      time.Now(),
			ReasoningText:  m.currentReasoningText(),
			ResponseTime:   m.elapsed,
			DecodeTPS:      decodeTPS,
			StreamedChunks: m.chunkCount,
			Thinking:       false,
			Turn:           m.turnCounter,
		})
	}
	m.currentStreamingAssistantIdx = -1
	m.currentStreamingAssistantID = ""
	m.turnTools = nil
	m.refreshDeferred()
}

// refreshViewport refreshes the viewport content.

// effortChip names the setting as well as its value.
func effortChip(effort string) string {
	label := "[effort: " + effort + "]"
	switch effort {
	case "low":
		return HelpDimStyle.Render(label)
	case "high":
		return InfoStyle.Render(label)
	default:
		return label
	}
}

// renderModeLine reserves the next-action hint before fitting metadata.
// Whole fields yield as the pane narrows; a setting never becomes a
// clipped fragment and the stop key stays visible during a turn.
func (m ChatModel) renderModeLine() string {
	mode := m.modeLabel
	if mode == "" {
		mode = "navigate"
	}
	effort := m.effort
	if effort == "" {
		effort = "medium"
	}

	fields := []string{ModePromptStyle.Render(mode)}
	fields = append(fields, []string{
		ShortenModelName(m.model), connectionSummary(m.provider),
		approvalModeLabelFor(m.agentMode, m.sessionAutoApproved), m.persona, effortChip(effort),
	}...)
	width := m.composerWidth()
	if width <= 0 {
		width = 80
	}
	hint := m.composerActionHint()
	// Extended typing help is optional; preserve the model and effort first.
	core := lipgloss.Width(mode) + lipgloss.Width(fields[1]) + lipgloss.Width(fields[5]) + 6
	if lipgloss.Width(hint)+2+core > width && m.focused && !m.turnInFlight() {
		hint = `"Esc" to navigate`
	}
	if lipgloss.Width(hint)+2+lipgloss.Width(mode)+3+lipgloss.Width(fields[5]) > width && !m.turnInFlight() {
		hint = ""
	}
	// If even the mode and hint cannot share a row, the mode wins.
	available := width
	if hint != "" {
		available -= lipgloss.Width(hint) + 2
	}
	if available < lipgloss.Width(mode) {
		hint, available = "", width
	}
	join := func() string {
		var visible []string
		for _, field := range fields {
			if field != "" {
				visible = append(visible, field)
			}
		}
		return strings.Join(visible, " · ")
	}
	line := join()
	// Persona and connection yield first. Model identity, effort and
	// approval state remain useful longer. During a turn the stop hint
	// takes priority over optional settings.
	for _, i := range []int{4, 2, 3, 1, 5} {
		if lipgloss.Width(line) <= available {
			break
		}
		fields[i] = ""
		line = join()
	}
	line = InputMetaStyle.Render(ansi.Truncate(line, available, ""))
	if hint != "" {
		gap := max(2, width-lipgloss.Width(line)-lipgloss.Width(hint))
		line += strings.Repeat(" ", gap) + HelpDimStyle.Render(hint)
	}
	return line
}

// connectionSummary uses the same connection names as /login.
func connectionSummary(provider string) string {
	if provider == "" {
		return ""
	}
	kind := "hosted"
	if config.IsLocalProvider(provider) {
		kind = "local"
	}
	return kind + ": " + connectionLabel(provider)
}

// Approval labels explain the mode without changing its permission gates.
func approvalModeLabel(mode string) string {
	return approvalModeLabelFor(mode, false)
}

func approvalModeLabelFor(mode string, sessionAuto bool) string {
	if sessionAuto && (mode == "manual" || mode == "auto" || mode == "") {
		return SuccessStyle.Render("auto: session")
	}
	switch mode {
	case "manual":
		return ModePromptStyle.Render("manual: ask")
	case "auto":
		return WarningStyle.Render("auto: no prompts")
	case "plan":
		return ModePromptStyle.Render("plan: read only")
	case "chat":
		return ModePromptStyle.Render("chat: no tools")
	default:
		return mode
	}
}

func (m ChatModel) composerActionHint() string {
	if m.turnInFlight() {
		if m.width >= 44 {
			return "Enter steer · Esc stop"
		}
		return "Esc stop"
	}
	if m.focused {
		if m.width >= 140 {
			return `Enter send · Alt+Enter newline · "Esc" to navigate`
		}
		if m.width >= 78 {
			return `Enter send · "Esc" to navigate`
		}
		return `"Esc" to navigate`
	}
	if isMobilePane(m.width) {
		if m.width < 48 {
			return "tap to type"
		}
		return "i or tap to type"
	}
	return `"i" to type`
}

// The chat empty state: a fresh pane (new session or after /clear)
// should answer three questions before the first keystroke — what can
// I ask, what will the agent do, and which keys move me. One panel,
// one home: the old once-per-session guidance message duplicated it
// and scrolled it away.

// chatEmptyState renders the panel shown while the transcript has no
// messages — centered in the pane, Sessions-style: a title, the
// persona's seed ask, and the keys that move you.
func chatEmptyState(personaName string, width, height int, typing bool) string {
	p, err := persona.Parse(personaName)
	if err != nil {
		p = persona.Default()
	}
	// A pane too short for the panel still gets a panel: the caller
	// passes the rows left after the notices, which can be zero or
	// negative on a very short pane.
	if height < 1 {
		height = 1
	}
	if width < 1 {
		width = 1
	}

	keys := `"i" to type · "/" commands · "?" shortcuts`
	if typing {
		keys = "Enter to send · Esc to navigate"
	}
	// Wrap the lines to a comfortable measure (never the full pane width)
	// so each one can be centered on its own. Centering the block as a
	// whole broke on narrow panes: a wrapped hint nearly as wide as the
	// pane pushed the title flush left.
	measure := width - 4
	if measure < 12 {
		measure = max(1, width)
	}
	if measure > 58 {
		measure = 58
	}
	// HelpTitleStyle pads one cell on each side, so wrap the title two
	// cells narrower than its measure; otherwise a 12- or 13-column
	// pane paints a title row wider than the pane.
	titleMeasure := max(1, measure-2)
	lines := []string{HelpTitleStyle.Render(fitBlock(titleMeasure, "Start a conversation")), ""}
	for _, line := range strings.Split(fitBlock(measure, p.EmptyStateHint()+"."), "\n") {
		lines = append(lines, HelpDimStyle.Render(line))
	}
	lines = append(lines, "")
	for _, line := range strings.Split(fitBlock(measure, keys), "\n") {
		lines = append(lines, HelpDimStyle.Render(line))
	}
	centered := make([]string, len(lines))
	for i, line := range lines {
		centered[i] = lipgloss.PlaceHorizontal(width, lipgloss.Center, line)
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, strings.Join(centered, "\n"))
}
