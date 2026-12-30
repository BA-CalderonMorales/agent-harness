// Chat view with rich message display and input handling

package tui

import (
	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Message types for async communication
// ---------------------------------------------------------------------------

// UserSubmitMsg is sent when user submits a message (non-blocking)
type UserSubmitMsg struct {
	Text string
}

// UserCommandMsg is sent when user enters a slash command
type UserCommandMsg struct {
	Command string
}

// submitTimerMsg is sent when the Enter-debounce timer fires.
type submitTimerMsg struct {
	generation int
}

// ---------------------------------------------------------------------------
// ChatDelegate handles chat actions
// ---------------------------------------------------------------------------
type ChatDelegate interface {
	OnSubmit(text string) tea.Cmd
	OnCommand(command string)
}

// ---------------------------------------------------------------------------
// ChatMessage represents a message in the chat
// ---------------------------------------------------------------------------
// TurnPart is one slice of an assistant response: a prose run or the
// tool calls that interrupted it.
type TurnPart struct {
	Text   string // non-empty for a prose part
	ToolID string // non-empty for a tool part; matches the tool ChatMessage ID
}

// turnToolMark records where a tool call interrupted the stream: the
// call's message ID and its offset into the turn's stream buffer. The
// prose parts derive from those offsets — the buffer stays whole, so
// saving and finalizing keep their semantics.
type turnToolMark struct {
	ToolID string
	At     int
}

type ChatMessage struct {
	ID              string // Unique identifier for message replacement
	Role            string
	Content         string
	Timestamp       time.Time
	IsTool          bool
	ToolName        string
	ToolDisplayName string        // User-friendly display name for the tool
	ToolStatus      ToolStatus    // pending, running, success, error
	ToolStartedAt   time.Time     // When the tool call began (drives the log timestamp)
	ToolElapsed     time.Duration // Run-to-settle duration, filled on the terminal status
	ToolDetail      string        // Target of the call (command, path, pattern) for the detail column
	ToolInputJSON   string        // Full tool input as JSON, for the expandable detail view
	ReasoningText   string        // Model reasoning for this message (in-memory only, never persisted)
	ResponseTime    time.Duration // Time taken to generate this response
	DecodeTPS       float64       // Decode speed in tokens/sec when reported or estimated
	StreamedChunks  int           // Token chunks streamed for this response
	Thinking        bool          // In-progress response (drives the live spinner header)
	Turn            int           // Agent turn that produced this message (tool-run grouping key)

	// Parts segments the response where tool calls interrupted it:
	// prose runs alternate with the tool calls that followed them.
	// Empty on legacy data — Content renders whole. Tool parts resolve
	// to the tool ChatMessage with the matching ID.
	Parts []TurnPart

	// Memoized content fingerprints for the group render cache
	// (chat_turns.go groupSignature). A content replacement (any of
	// the five wholesale-assignment sites) bumps rev; a fingerprint
	// recomputes when rev or length differs from the memoized values.
	// Length alone cannot catch a same-length replacement (the
	// fingerprint would go stale); rev makes the guarantee structural
	// rather than argued-from-the-call-graph. Steady-state frames pay
	// two integer compares per message instead of hashing whole
	// transcripts.
	sigFP     uint64 // fingerprint of Content
	sigRev    uint64 // bumped by bumpRev on content replacement
	sigFPLen  int    // len(Content) when fingerprinted
	sigFPRev  uint64 // rev when fingerprinted
	sigRFP    uint64 // fingerprint of ReasoningText
	sigRRev   uint64 // bumped by bumpRev on reasoning replacement
	sigRFPLen int    // len(ReasoningText) when fingerprinted
	sigRFPRev uint64 // rev when fingerprinted
}

// bumpRev invalidates memoized fingerprints after a content or
// reasoning replacement. Call it at every wholesale assignment site.
func (msg *ChatMessage) bumpRev() {
	msg.sigRev++
	msg.sigRRev++
}

// contentFP returns a stable fingerprint of Content, recomputing when
// the revision or length changed since the last call.
func (msg *ChatMessage) contentFP() uint64 {
	if msg.sigRev != msg.sigFPRev || len(msg.Content) != msg.sigFPLen {
		msg.sigFP = contentHash(msg.Content)
		msg.sigFPLen = len(msg.Content)
		msg.sigFPRev = msg.sigRev
	}
	return msg.sigFP
}

// reasoningFP is contentFP for the reasoning record.
func (msg *ChatMessage) reasoningFP() uint64 {
	if msg.sigRRev != msg.sigRFPRev || len(msg.ReasoningText) != msg.sigRFPLen {
		msg.sigRFP = contentHash(msg.ReasoningText)
		msg.sigRFPLen = len(msg.ReasoningText)
		msg.sigRFPRev = msg.sigRRev
	}
	return msg.sigRFP
}

// ToolStatus represents the execution state of a tool
type ToolStatus string

const (
	ToolStatusPending  ToolStatus = "pending"
	ToolStatusRunning  ToolStatus = "running"
	ToolStatusSuccess  ToolStatus = "success"
	ToolStatusError    ToolStatus = "error"
	ToolStatusComplete ToolStatus = "complete" // Generic completion (no success/error distinction)
)

// clickRange records which viewport rows of a rendered block resolve a
// mouse click back to the message that rendered there. Tool blocks map
// their whole block; assistant blocks map only their reasoning rows.
type clickRange struct {
	start, end int // inclusive viewport content rows
	msgID      string
}

// Paste detection thresholds, all in runes: multibyte text is judged by
// the characters its author sees, never by its byte length.
const (
	PasteDisplayThreshold   = 200 // min chars to collapse a pasted message
	PasteHeuristicThreshold = 20  // min length jump in one keystroke to detect paste
	MinInputRows            = 1
	// MaxInputRows caps the composer at eight visible lines before the
	// textarea scrolls internally (the caret line always stays in view).
	// Eight keeps a mid-length draft readable on desktop and tablet so a
	// driver can scan back over recent sentences without scrolling.
	MaxInputRows = 8
)

// Composer layout: the input block spans the full terminal width with a
// little breathing room above the text. The solid surface block hugs the
// text (the editor grows with the lines); the mode line (mode · model ·
// provider · reasoning effort) renders below the block on the terminal
// background.
const (
	ComposerTopPadding    = 1 // blank rows above the input text
	ComposerBottomPadding = 1 // blank rows below the input text, inside the block
	// ComposerInset is the horizontal breathing room between the frame
	// and the composer/footer text. The full-width rule above the input
	// runs edge to edge; only the text column is inset, so the footer
	// reads as desktop chrome rather than a floating box.
	ComposerInset = 2
)

// PlaceholderDelay is how long the agent section waits before appearing
// after a question is submitted. Chunks arriving during the delay are
// buffered quietly; the header then pops in with the spinning ◆ thinking
// indicator instead of an instant, jarring response row.
const PlaceholderDelay = 1 * time.Second

// SubmitDebounceDuration is the window after Enter during which another
// keystroke may still influence how the Enter is interpreted.
var SubmitDebounceDuration = 80 * time.Millisecond

// PasteBurstThreshold separates machine-speed paste bursts from a fast
// typist. Keys inside a terminal paste stream arrive microseconds apart;
// even a hammering typist needs tens of milliseconds per key. A keystroke
// landing within the threshold of the pending Enter continues a paste
// (newline insertion); anything later is a human — Enter's contract
// (submit) wins and the keystroke starts the next message.
const PasteBurstThreshold = 20 * time.Millisecond

// ---------------------------------------------------------------------------
// ChatModel is the chat view model
// ---------------------------------------------------------------------------
type ChatModel struct {
	width  int
	height int
	// reducedMotion holds the frame still: animated elements render one
	// static state instead of moving.
	reducedMotion bool
	// loopBeat is the beat of the turn in flight ("ask", "plan",
	// "review", "try"), set by the app before each frame. loopTrack
	// gates whether the beat band renders: the track is an opt-in
	// feature flag, off by default.
	loopBeat  string
	loopTrack bool
	messages  []ChatMessage
	viewport  fastViewport
	textarea  textarea.Model
	focused   bool

	// State
	thinking     bool
	thinkingText string
	// thinkingIsStatus marks thinkingText as loop status ("Thinking...",
	// "Connecting to …") rather than model reasoning: status must drive
	// the badge, never the reasoning record — the expanded reasoning
	// frame once rendered "Connecting to local..." as the model's
	// thoughts.
	thinkingIsStatus bool
	model            string

	// Composer mode line metadata (set by the app-level runtime context)
	provider  string
	effort    string
	modeLabel string // "typing" / "navigate" when persona is empty
	agentMode           string // composer agent mode chip; "" hides it
	sessionAutoApproved bool   // in-memory session-wide approval override
	// Streaming state
	streaming       bool
	streamBuffer    string
	currentTool     *ToolUseBlock
	turnInterrupted bool
	// writing marks the segment where assistant prose is arriving: the
	// status line says "Writing" only while deltas actually flow, not
	// while the turn waits between model and tool steps.
	writing bool

	// Index of the assistant message currently being streamed. Tracked so that
	// mid-stream system/user messages do not break the update target, while
	// ensuring a new user turn always gets a fresh assistant message. The
	// index DRIFTS when a mid-turn PrependSystemNote (provider probe,
	// auto-save notice) inserts at position 0 - message lookup goes by
	// currentStreamingAssistantID, and the index is maintained alongside
	// for readers.
	currentStreamingAssistantIdx int
	currentStreamingAssistantID  string

	// Timer state for response tracking
	startTime    time.Time
	elapsed      time.Duration
	timerRunning bool
	chunkCount   int

	// Tool animation state (for yolo mode - single animated line)
	toolAnimation *ToolAnimationState

	// Current tool message for in-place updates (replaces previous tool display)
	currentToolMsg *ChatMessage

	// lastComposerTop is the composer's top row in pane coordinates,
	// recorded by View for the tap-to-type click mapping.
	lastComposerTop int

	// completedToolMsgs tracks all finalized tool messages for the current turn.
	// Previously this was a single pointer for single-line replacement, but users
	// want to see every tool call that happens during a conversation turn. The
	// render path reads the transcript (m.messages) instead of these copies -
	// they exist for state inspection and are cleared per turn.
	completedToolMsgs []ChatMessage

	// turnTools marks where tool calls interrupted the streaming
	// response; the streaming assistant message carries the parts.
	turnTools []turnToolMark

	// turnCounter stamps tool messages with their agent turn so collapsed
	// tool runs never merge across turn boundaries.
	turnCounter int

	// toolsCollapsed renders consecutive same-tool runs as one count line
	// (t toggles); errors, approvals, and running tools never collapse.
	toolsCollapsed bool

	// first Chat entry of a session and again after /clear only.

	// clickIndex maps viewport rows to the messages a click resolves
	// to — tool blocks and reasoning preview/frame rows — rebuilt on
	// every refresh.
	clickIndex []clickRange

	// lastPainted / lastPaintedAtBottom dedupe refreshes: the tick-
	// driven streaming repaint skips SetContent when the built
	// transcript is unchanged.
	lastPainted         string
	lastPaintedAtBottom bool

	// refreshPending marks that transcript state changed since the
	// last frame. High-frequency mutators (AddMessage, per-chunk
	// stream updates, per-append refreshes during session load) only
	// set this flag; View flushes once per frame. Without the flag,
	// every append paid a full O(transcript) assembly — quadratic on
	// marathon sessions and the dominant cost of the 10k-event
	// benchmark (24s of pure assembly for 3,000 messages).
	refreshPending bool

	// expandedMessageID is the message whose full record is expanded
	// inline (click the line, or Enter on the latest; Esc closes). It
	// covers tool calls and the model's reasoning alike.
	expandedMessageID string

	// Delegate
	delegate ChatDelegate

	// Inline command suggestions (replaces modal palette)
	showSuggestions     bool
	suggestions         []string
	suggestionCursor    int
	suggestionOffset    int // scroll window start
	allCommands         []string
	commandDescriptions map[string]string

	// Persona for contextual UI behavior
	persona string

	// Paste detection state
	pasteDetected bool              // true if current input was detected as a paste
	pendingPastes map[string]string // collapsed paste tokens -> full content

	// Debounce state for distinguishing intentional Enter from pasted newlines
	pendingSubmit    bool
	pendingSubmitGen int
	pendingAt        time.Time // when the pending Enter landed; burst discriminator

	// placeholderPending defers the assistant message (and its thinking
	// header) until PlaceholderDelay has elapsed since the question.
	placeholderPending bool

	// steerQueue holds user messages to be auto-submitted after the
	// current agent turn completes (like Claude Code's /btw). A message
	// the user typed while the agent was already working is already on
	// screen, so its entry is marked Shown and the auto-submit runs it
	// without repeating the user bubble.
	steerQueue []queuedSubmit

	// Input history: shell-style ↑/↓ recall of submitted messages. Every
	// submission (slash command or prompt) appends here; ↑ walks
	// backwards from the newest entry, ↓ walks forward again. The
	// in-progress draft is preserved while navigating and restored when
	// history is exited. Mobile keyboards get a real affordance for
	// re-prompting (goal 0.3.29 Task 6, up-arrow history finding).
	inputHistory      []string
	historyCursor     int    // position in inputHistory; len() = at the draft
	historyNavigating bool   // ↑ was pressed; ↓ returns to the draft
	historyDraft      string // composer content when history navigation began

	// Structural prefix reuse (Task 5): the previous frame's rendered
	// blocks and their painted form. A new frame compares its block
	// list with lastBlocks (identity through the group cache) and
	// reuses lastPainted's unchanged head bytes instead of re-joining
	// the whole transcript.
	blockScratch []string
	lastBlocks   []string
}

// ToolAnimationState tracks the current animated tool display (yolo mode)
type ToolAnimationState struct {
	ToolName  string
	Command   string
	StartTime time.Time
	Frame     int
}

// ToolUseBlock represents an active tool invocation
type ToolUseBlock struct {
	ID   string
	Name string
}

// cursorStyle is the composer caret: terminal surface under a primary
// block. It re-derives from the live palette so a theme switch moves
// the cursor with it — the style was captured once at construction and
// used to keep the boot theme's colors forever.
func cursorStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(ColorSurface).Background(ColorPrimary)
}

// refreshCursorStyle re-applies the caret colors after a theme switch.
func (m *ChatModel) refreshCursorStyle() {
	m.textarea.Cursor.Style = cursorStyle()
}

// markdownRenderer is a lazy-initialized glamour renderer for markdown
func NewChatModel() ChatModel {
	ta := textarea.New()
	ta.SetHeight(MinInputRows)
	ta.SetWidth(80)
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	ta.Placeholder = "Type a message..."
	// A steady caret needs no timer or full-screen redraw while idle.
	ta.Cursor.SetMode(cursor.CursorStatic)
	ta.Focus()

	// Style the textarea to match our design system. The base carries the
	// Terminal-native composer: the textarea paints no background of
	// its own — the top rule above and the mode line below bound the
	// typing area, and every cell stays on the terminal's surface.
	// bubbles' defaults paint the cursor row black (a partial stripe
	// behind typed text); clear every row-level background.
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ta.BlurredStyle.CursorLine = lipgloss.NewStyle()
	ta.Cursor.Style = cursorStyle()
	ta.FocusedStyle.Base = lipgloss.NewStyle().Foreground(ColorText)
	ta.BlurredStyle.Base = lipgloss.NewStyle().Foreground(ColorTextDim)

	vp := fastViewport{Width: 80, Height: 20}

	return ChatModel{
		textarea: ta,
		viewport: vp,
		messages: make([]ChatMessage, 0),
		// The chat model is typing-ready by construction; the App blurs
		// the composer at boot so navigate mode owns the keyboard.
		focused: true,
		// Tool runs render collapsed by default: the wall of identical
		// tool lines is the long-horizon reading pain, not the collapse.
		toolsCollapsed: true,
	}
}

// SetDelegate sets the chat delegate.
func (m *ChatModel) SetDelegate(delegate ChatDelegate) {
	m.delegate = delegate
}

// SetCommandCompletions sets available slash commands for inline autocomplete.
func (m *ChatModel) SetCommandCompletions(commands []string) {
	m.allCommands = commands
}

// SetCommandDescriptions adds explanatory text to inline slash suggestions.
func (m *ChatModel) SetCommandDescriptions(descriptions map[string]string) {
	m.commandDescriptions = descriptions
}

// filterSuggestions returns commands matching the current input using fuzzy search.
// Results are ranked: exact prefix matches first, then substring matches, then
// fuzzy (edit distance) matches.
func (m *ChatModel) SetModel(model string) {
	m.model = model
}

// SetPersona sets the persona for contextual hints.
func (m *ChatModel) SetPersona(persona string) {
	m.persona = persona
}

// SetProvider sets the provider shown in the composer mode line.
func (m *ChatModel) SetProvider(provider string) {
	m.provider = provider
}

// SetEffort sets the reasoning effort shown in the composer mode line.
func (m *ChatModel) SetEffort(effort string) {
	m.effort = effort
}

// SetAgentMode sets the agent mode chip shown in the composer mode line.
// Empty hides the chip (boot before the mode is synced).
func (m *ChatModel) SetAgentMode(mode string) {
	m.agentMode = mode
}

// SetSessionAutoApproved records whether commands are auto-approved for this session.
func (m *ChatModel) SetSessionAutoApproved(enabled bool) {
	m.sessionAutoApproved = enabled
}

// SetModeLabel sets the vim-mode label used when no persona is set.
func (m *ChatModel) SetModeLabel(label string) {
	m.modeLabel = label
}

// GetModel returns the model name.
func (m ChatModel) GetModel() string {
	return m.model
}

// maxComposerRows is the largest number of editor rows the composer may
// occupy without pushing itself (and its mode line) off the bottom of the
// pane. The transcript viewport keeps a 5-row floor, so the composer can
// never crowd it out entirely; on a short terminal the editor shrinks and
// bubbles scrolls internally instead of overflowing. When the pane height
// is not yet known (0), the hard MaxInputRows cap applies alone.
func (m ChatModel) maxComposerRows() int {
	if m.height <= 0 {
		return MaxInputRows
	}
	// Fixed chrome on the pane: header (2) + separator (1) + viewport
	// floor (5). The composer block itself is border (1) + top padding +
	// editor rows + bottom padding + mode line (1). One more row is
	// reserved so the overflow marker (shown when the draft scrolls
	// internally) never pushes the mode line off the pane.
	fixed := 2 + 1 + 5
	rows := m.height - fixed - ComposerTopPadding - ComposerBottomPadding - 2 - 1
	if rows < MinInputRows {
		rows = MinInputRows
	}
	if rows > MaxInputRows {
		rows = MaxInputRows
	}
	return rows
}

func (m *ChatModel) syncTextareaHeight() {
	rows := m.inputRows()
	if rows < MinInputRows {
		rows = MinInputRows
	}
	if cap := m.maxComposerRows(); rows > cap {
		rows = cap
	}
	m.textarea.SetHeight(rows)
}

// syncTextareaGeometry keeps the textarea's wrap width and height
// consistent with the pane's current width and height. bubbles wraps to
// the width we hand SetWidth, so the editor panel and the textarea must
// agree on that width or a wrapped line's row count in inputRows() drifts
// from what View() actually renders.
func (m *ChatModel) syncTextareaGeometry() {
	columnWidth := m.composerWidth()
	textareaWidth := columnWidth - 8
	if textareaWidth < 20 {
		textareaWidth = 20
	}
	m.textarea.SetWidth(textareaWidth)
	m.syncTextareaHeight()
}

// inputRows reports how many visual rows the composer needs to show the
// current draft without scrolling. A logical line that soft-wraps across
// the editor width counts as multiple rows, so a long sentence on a narrow
// pane grows the composer instead of hiding its wrapped tail. The count is
// capped at MaxInputRows (and, once the pane height is known, fit to the
// pane so the block never overflows).
func (m ChatModel) inputRows() int {
	rows := m.draftRows()
	if rows < MinInputRows {
		rows = MinInputRows
	}
	if rows > MaxInputRows {
		rows = MaxInputRows
	}
	if cap := m.maxComposerRows(); rows > cap {
		rows = cap
	}
	return rows
}

// draftRows counts the draft's visual rows without any cap — the raw
// soft-wrap-aware height the text needs to be fully visible.
func (m ChatModel) draftRows() int {
	value := m.textarea.Value()
	if value == "" {
		return MinInputRows
	}
	width := m.textarea.Width()
	rows := 0
	for _, line := range strings.Split(value, "\n") {
		if width > 0 && ansi.StringWidth(line) > width {
			// Mirror the textarea's own wrap pipeline (wordwrap at
			// word boundaries, then a hard pass for unbroken runs —
			// bubbles textarea.go): a CJK draft or a long URL must
			// count the rows the editor actually renders, or the
			// wrapped tail hides under an undersized composer.
			wrapped := ansi.Hardwrap(ansi.Wordwrap(line, width, ""), width, true)
			rows += strings.Count(wrapped, "\n") + 1
		} else {
			rows++
		}
	}
	return rows
}

func (m ChatModel) inputAreaHeight() int {
	// The solid block: border + top padding + editor rows + bottom padding.
	// The mode line below the block adds one more row to the reserved area.
	// The working indicator (goal 0.3.29 Task 4) reserves its row here when
	// live, so its appearance shrinks the viewport instead of pushing the
	// composer + mode line off the pane on short terminals.
	height := 1 + ComposerTopPadding + m.inputRows() + ComposerBottomPadding + 1
	if m.hiddenRowsBelow() > 0 {
		// The tail marker rides inside the block below the text; its
		// row is part of the composer's reserved area.
		height++
	}
	// The live beat band (one track row) reserves its height here, so its
	// appearance shrinks the viewport instead of pushing the composer +
	// mode line off the pane.
	height += m.workingStatusHeight()
	height += m.suggestionRows()
	return height
}

// Focus focuses the chat input and returns it to the typing affordance.
func (m *ChatModel) Focus() {
	m.focused = true
	m.textarea.Focus()
	m.togglePlaceholder()
}

// hiddenRowsBelow reports how many visual rows of the draft sit below the
// textarea's scroll window — tail rows the driver typed but cannot see
// right now. The composer pins the first line (top-anchored), so overflow
// always collects at the bottom; the marker declares the tail so nothing
// the driver wrote is silently gone.
func (m ChatModel) hiddenRowsBelow() int {
	total := m.draftRows()
	visible := m.textarea.Height()
	if total <= visible {
		return 0
	}
	return total - visible
}

// Blur blurs the chat input and turns the composer into a vim-style
// navigate affordance: the placeholder teaches the 'i' key.
func (m *ChatModel) Blur() {
	m.focused = false
	m.textarea.Blur()
	m.pendingSubmit = false
	m.pendingSubmitGen++
	m.togglePlaceholder()
}

// togglePlaceholder keeps the composer honest about its mode: in navigate
// mode the placeholder says what to press; in typing mode it says what
// typing will do right now.
func (m *ChatModel) togglePlaceholder() {
	m.SyncPlaceholder()
}

// SyncPlaceholder says what typing does at this moment. During a turn,
// typing queues a message for the next turn and /steer redirects the
// running one — an affordance nobody can find is not an affordance, so
// the composer names it.
func (m *ChatModel) SyncPlaceholder() {
	switch {
	case !m.focused:
		// Navigate mode advertises the two keys that move you forward:
		// start typing, or ask what to do next. next-steps is otherwise
		// undiscoverable, and an affordance nobody finds is not one.
		m.textarea.Placeholder = `"i" to type a message · "s" next steps`
	case m.turnInFlight():
		// The working band already says what is running; the composer
		// only needs to say what typing does right now.
		m.textarea.Placeholder = "Type to queue · /steer to redirect"
	default:
		m.textarea.Placeholder = "Type a message..."
	}
}
func (m *ChatModel) SetInput(text string) {
	m.textarea.SetValue(text)
	m.syncTextareaHeight()
}

// GetInput returns the input text.
func (m ChatModel) GetInput() string {
	return m.textarea.Value()
}

// ClearInput clears the input, and folds any open slash suggestion list so
// a cleared composer never keeps a stale dropdown on screen.
func (m *ChatModel) ClearInput() {
	m.textarea.SetValue("")
	m.showSuggestions = false
	m.suggestions = nil
	m.suggestionCursor = 0
	m.suggestionOffset = 0
	m.syncTextareaHeight()
}

// RemoveLastUserMessage removes the most recent user message from display.
func (m *ChatModel) RemoveLastUserMessage() {
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].Role == "user" {
			m.messages = append(m.messages[:i], m.messages[i+1:]...)
			m.refreshViewportFollow()
			return
		}
	}
}

// queuedSubmit is a message waiting for the current agent turn to
// finish. Shown marks entries the transcript already rendered (a submit
// that arrived mid-turn) so the auto-submit does not duplicate them.
type queuedSubmit struct {
	Text  string
	Shown bool
}

// QueueSteer adds a message to the steer queue. It will be auto-submitted as a
// user message after the current agent turn completes.
func (m *ChatModel) QueueSteer(text string) {
	m.steerQueue = append(m.steerQueue, queuedSubmit{Text: text})
}

// QueueUserSubmit queues a message the user submitted while a turn was
// already running. The composer rendered the bubble when it was typed,
// so the auto-submit runs it without repeating the user message.
func (m *ChatModel) QueueUserSubmit(text string) {
	m.steerQueue = append(m.steerQueue, queuedSubmit{Text: text, Shown: true})
}

// turnInFlight reports whether an agent turn is streaming or about to.
// A submit that lands while this is true must queue, never start a
// second concurrent turn.
func (m ChatModel) turnInFlight() bool {
	return m.thinking || m.streaming
}

// GetSteerQueue returns the queued message texts (for testing).
func (m ChatModel) GetSteerQueue() []string {
	out := make([]string, 0, len(m.steerQueue))
	for _, q := range m.steerQueue {
		out = append(out, q.Text)
	}
	return out
}

// SetReducedMotion turns the chat's animation off: the working
// indicator holds still instead of shimmering.
func (m *ChatModel) SetReducedMotion(reduced bool) {
	m.reducedMotion = reduced
}

// SetLoopBeat records the beat of the turn in flight.
func (m *ChatModel) SetLoopBeat(beat string) {
	m.loopBeat = beat
}

// SetLoopTrack enables the Ask/Plan/Review/Try beat band. Disabled by
// default; the environment flag is the feature gate.
func (m *ChatModel) SetLoopTrack(enabled bool) {
	m.loopTrack = enabled
}
