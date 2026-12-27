package tui

import (
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/format"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"time"
	"unicode/utf8"
)

// Chat block geometry. One home for the widths the transcript renders
// against, so the bubbles, the nested rows and the right-aligned tool
// duration all agree on where the transcript's right edge is.

const (
	// Columns a response bubble spends before its content starts: its
	// left border and its left padding.
	bubbleChromeCols = 2

	// A turn block indents every nested row one column inside the
	// bubble, so the block's own chrome is the bubble's plus that indent.
	turnBlockChromeCols = bubbleChromeCols + 1

	// The columns a tool row's own renderer prepends: the expand caret
	// and the space after it.
	toolRowCaretCols = 2
)

// bubbleWidth is the width handed to the user/assistant bubble styles.
// The transcript spans the frame's inner width: the bubble styles draw a
// left border only and keep their padding inside the budget, so the
// value here is the block's visible width minus that border. Sizing
// every bubble from one place is what keeps the transcript's right edge
// on the chrome's right edge (the composer rule's edge) — and it is the
// edge a right-aligned tool duration lands against.
func (m ChatModel) bubbleWidth() int {
	if m.width < 2 {
		return 1
	}
	return m.width - 1
}

// chromeInset is the horizontal breathing room around the composer and
// footer. Desktop gets the full inset; narrow panes step down so the
// status metrics and the mode hint still fit instead of being dropped.
func chromeInset(width int) int {
	switch {
	case width >= 80:
		return ComposerInset
	case width >= 50:
		return 1
	default:
		return 0
	}
}

// composerWidth is the content width inside the composer inset. The
// block, its rule and the mode line all render to this budget, then the
// inset pads them back out to the frame's inner width.
func (m ChatModel) composerWidth() int {
	w := m.width - 2*chromeInset(m.width)
	if w < 1 {
		return m.width
	}
	return w
}

// toolRowWidth is the budget for a tool row, given how many columns its
// container spends before the row itself begins (0 for a row drawn
// straight into the pane).
//
// The row pads itself out to exactly this budget, which is what puts its
// right-aligned duration on the transcript's right edge — and what makes
// an over-generous budget a wrap instead of a silently short row.
func (m ChatModel) toolRowWidth(containerCols int) int {
	w := m.width - containerCols - toolRowCaretCols
	if w < 1 {
		return 1
	}
	return w
}

// PasteCollapseThreshold is how many runes a bracketed paste must carry
// before the composer collapses it to a placeholder token: pasting is a
// transfer of material, not an editing session — nobody wants 8k
// characters of log file scrolling past in their input box. Runes, not
// bytes: a multibyte draft must collapse on the characters its author
// sees, the same unit the wrap math and the transcript counts below use.
const PasteCollapseThreshold = 300

// PastePreviewLines is how many leading lines of a collapsed paste the
// transcript shows verbatim: the head of the content identifies what
// was sent, and a marker states exactly how much was hidden.
const PastePreviewLines = 8

// pastePreview renders pasted input for the transcript. A blackout
// marker ("[Pasted text, N characters]") hides the very content an
// audit needs; a bounded preview keeps the transcript honest without
// flooding it.
func pastePreview(input string) string {
	lines := strings.Split(input, "\n")
	head := lines
	if len(lines) > PastePreviewLines {
		head = lines[:PastePreviewLines]
	}
	text := strings.Join(head, "\n")
	runes := utf8.RuneCountInString(input)
	if hidden := len(lines) - len(head); hidden > 0 {
		text += fmt.Sprintf("\n[… +%d more lines · %d characters total]", hidden, runes)
	} else if runes > PasteDisplayThreshold {
		text += fmt.Sprintf(" [… %d characters total]", runes)
	}
	return text
}

// stashPaste parks a large paste and returns its placeholder token.
// The full content rides in pendingPastes until submit expands it.
func (m *ChatModel) stashPaste(content string) (token string, full string) {
	if m.pendingPastes == nil {
		m.pendingPastes = make(map[string]string)
	}
	n := len(m.pendingPastes) + 1
	for {
		token = fmt.Sprintf("[paste #%d · %s]", n, format.HumanBytes(int64(len(content))))
		if _, taken := m.pendingPastes[token]; !taken {
			break
		}
		n++
	}
	m.pendingPastes[token] = content
	return token, content
}

// expandPasteTokens restores stashed paste content on submit. Unknown
// tokens (user-typed text that merely looks like one) pass through
// untouched.
func (m *ChatModel) expandPasteTokens(text string) string {
	for token, content := range m.pendingPastes {
		text = strings.ReplaceAll(text, token, content)
	}
	return text
}

// clearPendingPastes drops stashed pastes — the draft was abandoned.
func (m *ChatModel) clearPendingPastes() {
	m.pendingPastes = nil
}

// pasteFeedback surfaces the collapse without stealing focus: a
// transient status now, the token visible in the composer.
func (m *ChatModel) pasteFeedback(token, content string) tea.Cmd {
	return func() tea.Msg {
		return StatusMsg{
			Text: fmt.Sprintf("Pasted %s (collapsed as %s)", format.HumanBytes(int64(len(content))), token),
			Type: "info",
		}
	}
}

// View renders the chat.
func (m *ChatModel) SetThinking(thinking bool, text string) {
	m.thinking = thinking
	m.thinkingText = text
	if text == "" {
		m.thinkingText = "Thinking..."
	}

	// Start/stop timer based on thinking state
	if thinking {
		m.startTime = time.Now()
		m.timerRunning = true
		m.elapsed = 0
		m.chunkCount = 0
		m.syncTextareaHeight()
	} else {
		m.timerRunning = false
	}
}

// SetThinkingText updates the live reasoning preview without resetting
// the thinking timer. No repaint here: reasoning deltas can arrive
// dozens of times a second, and the streaming repaints batch onto the
// turn timer's tick (timerTickMsg) — one full-transcript render 4x a
// second instead of one per delta. Real deltas clear the status
// sentinel: what follows is model reasoning, not loop status.
func (m *ChatModel) SetThinkingText(text string) {
	m.thinkingText = text
	m.thinkingIsStatus = false
}

// startTimer ticks at 250ms to match the spinner wheel cadence (chat_working.go)
// instead of 10Hz, and slows to 500ms under reduced motion once visible.
func (m *ChatModel) startTimer() tea.Cmd {
	interval := 250 * time.Millisecond
	if m.reducedMotion && !m.placeholderPending {
		interval = 500 * time.Millisecond
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return timerTickMsg{time: t}
	})
}

// timerTickMsg is sent on each timer tick
type timerTickMsg struct {
	time time.Time
}

// recordHistory appends a submission to the input history and resets
// navigation state (the next ↑ starts from the newest entry). Duplicate
// consecutive entries collapse — pressing ↑ twice through identical
// re-prompts reads as noise otherwise.
func (m *ChatModel) recordHistory(entry string) {
	if entry == "" {
		return
	}
	m.historyNavigating = false
	m.historyCursor = 0
	m.historyDraft = ""
	if n := len(m.inputHistory); n > 0 && m.inputHistory[n-1] == entry {
		return
	}
	m.inputHistory = append(m.inputHistory, entry)
	// Bound the history: a marathon session must not grow without
	// limit (the harness has an OOM history). 500 entries of bounded
	// composer text is ample recall depth.
	const inputHistoryLimit = 500
	if len(m.inputHistory) > inputHistoryLimit {
		m.inputHistory = m.inputHistory[len(m.inputHistory)-inputHistoryLimit:]
	}
}

// doSubmit performs the actual message submission after the debounce window.
func (m ChatModel) doSubmit() (model ChatModel, cmd tea.Cmd) {
	// Defensive: recover from any panic during submission to prevent the
	// entire TUI from crashing.
	defer func() {
		if r := recover(); r != nil {
			diag.Panic("tui.chat_submit", r)
			model = m
			cmd = nil
			m.pasteDetected = false
			m.textarea.SetValue("")
		}
	}()

	input := m.textarea.Value()
	if input == "" {
		model = m
		return
	}

	// Collapsed pastes expand back to their full content here, after
	// display formatting: the transcript shows the collapsed form, the
	// model receives the material.
	input = m.expandPasteTokens(input)
	m.clearPendingPastes()

	// Handle slash commands
	trimmed := strings.TrimSpace(input)
	m.recordHistory(trimmed)
	if strings.HasPrefix(trimmed, "/") {
		m.AddMessage("user", trimmed)
		if m.delegate != nil {
			m.delegate.OnCommand(trimmed)
		}
		m.pasteDetected = false
		m.textarea.SetValue("")
		m.syncTextareaHeight()
		m.refreshViewportFollow()
		model = m
		cmd = func() tea.Msg {
			return UserCommandMsg{Command: trimmed}
		}
		return
	} else {
		// Regular message: pastes keep a bounded preview in the
		// transcript — the head identifies the content, the marker is
		// honest about the remainder.
		displayText := input
		if m.pasteDetected {
			displayText = pastePreview(input)
		}
		m.AddMessage("user", displayText)
		m.pasteDetected = false
		m.textarea.SetValue("")
		m.syncTextareaHeight()
		m.refreshViewportFollow()
		model = m

		// A turn is already running. Starting a second one interleaved
		// two streams and corrupted the session; queue this message
		// instead. AgentDoneMsg submits it next, and the bubble above is
		// already on screen, so it is queued as shown.
		if m.turnInFlight() {
			m.QueueUserSubmit(input)
			return m, func() tea.Msg {
				return StatusMsg{Text: "Agent is working — your message is queued and sends when this turn finishes (Esc stops the turn, /steer redirects it now).", Type: "info"}
			}
		}
		if m.delegate != nil {
			return m, m.delegate.OnSubmit(input)
		}
		return m, nil
	}
}

// startSubmitTimer returns a command that fires after SubmitDebounceDuration.
func (m *ChatModel) startSubmitTimer() tea.Cmd {
	m.pendingSubmitGen++
	gen := m.pendingSubmitGen
	return tea.Tick(SubmitDebounceDuration, func(t time.Time) tea.Msg {
		return submitTimerMsg{generation: gen}
	})
}

// renderStatusLine renders the thinking/streaming status with timer
