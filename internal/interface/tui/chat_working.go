package tui

import (
	"container/list"
	"fmt"
	"github.com/charmbracelet/lipgloss"
	"hash/fnv"
	"strings"
	"sync"
)

// The agent working indicator: a status line that states what the agent
// is doing while a turn runs — Codex-parity for the "is it doing
// anything?" confusion (0.3.28 dogfood finding). The live phase rides
// on the Agent header, at the bubble the user is waiting for; the chrome
// band above the composer carries only the turn's beat track.
//
// States:
//   thinking  — turn in flight, no prose yet (animated spinner + elapsed)
//   writing   — assistant prose is arriving (the bubble grows above)
//   running   — a tool call is in flight (the row shows the detail)
//   review    — an approval is open and the turn waits for the human
//   idle      — nothing; the line is hidden entirely

// workingFrames is the live turn's spinner. It exists to prove the
// frame is moving while the elapsed clock proves the turn is
// progressing. Eight frames at the 250ms tick is a calm two-second
// wheel, the same glyph family the rest of the TUI uses.
var workingFrames = []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}

// workingSpinner renders the wheel. Reduced motion keeps the state but
// parks the wheel on one frame.
func workingSpinner(tick int, reducedMotion bool) string {
	if reducedMotion {
		return InfoStyle.Render("•")
	}
	return InfoStyle.Render(workingFrames[tick%len(workingFrames)])
}

// workingPhaseLabel names what the turn is doing right now. The
// transcript carries the detail (the command, the file, the answer
// arriving); this line only has to say which phase the agent is in.
//
// Derived from existing state only: the running tool row, whether text
// deltas are flowing, the reasoning preview, and the approval beat the
// app already computes. No second model of the turn.
func (m ChatModel) workingPhaseLabel() string {
	switch {
	case m.loopBeat == beatReview:
		return "Waiting for approval"
	case m.currentToolMsg != nil && m.currentToolMsg.ToolStatus == ToolStatusRunning:
		if name := strings.TrimSpace(m.currentToolMsg.ToolDisplayName); name != "" {
			return "Running " + name
		}
		return "Running tool"
	case m.writing && !m.placeholderPending:
		// Buffered deltas are not visible prose yet: the header still
		// says Thinking until the bubble actually shows the text.
		return "Writing"
	case strings.HasPrefix(m.thinkingText, "Connecting"):
		return "Connecting"
	default:
		return "Thinking"
	}
}

// liveHeaderStatus renders the live turn's phase for the Agent header:
// the spinner, what the turn is doing, and how long it has run. Waiting
// for the human is not work — the review beat says so without a wheel.
func (m ChatModel) liveHeaderStatus(tick int) string {
	label := HelpDimStyle.Render(m.workingPhaseLabel())
	if m.loopBeat == beatReview {
		return label
	}
	phase := workingSpinner(tick, m.reducedMotion) + " " + label
	// A delegation is a flight between places: the sub-agent left, and
	// the user should see that rather than guess from a spinner.
	if m.delegationInFlight() {
		phase += HelpDimStyle.Render(" · ") + ModePromptStyle.Render("✈ delegating")
	}
	return phase + HelpDimStyle.Render(" · ") + ToolTimeStyle.Render(formatElapsed(m.elapsed))
}

// workingStatusLine renders the chrome band above the composer. It
// carries only the turn's beat track: the live spinner and the clock
// moved to the Agent header, where the response is being cooked.
// Empty string means idle — the band is hidden and takes no vertical
// space (the caller collapses it, so composer geometry is unchanged
// when nothing runs).
func (m ChatModel) workingStatusLine(_ int) string {
	if !m.loopTrack || (!m.thinking && !m.streaming) {
		return ""
	}
	return loopTrackLine(m.loopBeat, m.width)
}

// workingStatusHeight reports how many rows the beat band occupies in
// the current state (0 when idle) so View can budget vertical space
// without a hidden-but-reserved row. Live, it is a single track row.
func (m ChatModel) workingStatusHeight() int {
	if m.workingStatusLine(0) == "" {
		return 0
	}
	return 1
}

// renderWorkingStatus renders the status line pinned to the pane width
// (left-aligned, dim) for placement above the composer rule. The caller
// wraps it in blank rows so the line reads as its own band between the
// transcript and the composer instead of being pressed against both.
// Empty when idle.
func (m ChatModel) renderWorkingStatus(tick int, width int) string {
	line := m.workingStatusLine(tick)
	if line == "" {
		return ""
	}
	return lipgloss.NewStyle().Width(width).MaxWidth(width).Render(line)
}

// Render cache for markdown output. Every frame used to re-run glamour
// for every message in the transcript — cost grew with transcript
// length × frame rate and produced severe lag on long conversations.
// renderMarkdown is a pure function of (content, width), so its output
// memoizes exactly; streaming messages miss naturally (content changes
// per chunk) and width changes miss via the key.
//
// The cache covers both render paths: glamour on desktop and
// renderTermuxMarkdown on mobile, because both live inside
// renderMarkdown.
//
// Bounded LRU: marathon sessions must not grow memory without limit —
// the harness has an OOM history (the fitBlockCode wrapping incident,
// see styles_code.go). A hard cap on per-entry output size keeps a
// pathological giant record from dominating the budget.

const (
	// renderCacheCapacity must exceed the group count of a realistic
	// marathon transcript. At 4096 a 10k-event session (~7,500 groups)
	// thrashed the LRU: every frame evicted entries it was about to
	// need, and the "100% hit rate on static transcripts" contract
	// silently degraded into a full glamour re-render per frame (62%
	// of streaming-frame CPU in the 0.3.28 profile). 32768 covers a
	// 10k-event session 4x over; memory stays bounded by the per-entry
	// output cap below.
	renderCacheCapacity  = 32768   // entries
	renderCacheMaxOutput = 1 << 20 // 1 MiB per entry — beyond that, don't cache
)

type renderCacheEntry struct {
	hash   uint64
	width  int
	output string
}

type renderCache struct {
	mu    sync.Mutex
	ents  map[uint64]*list.Element // hash -> element holding key+entry
	order *list.List               // LRU front = most recent
}

const renderCacheInitialCap = 256

func newRenderCache() *renderCache {
	return &renderCache{
		ents:  make(map[uint64]*list.Element, renderCacheInitialCap),
		order: list.New(),
	}
}

// clear drops every cached render. Called when the active theme changes so
// previously styled ANSI output is regenerated under the new palette.
func (c *renderCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.ents = make(map[uint64]*list.Element, renderCacheInitialCap)
	c.order.Init()
	c.mu.Unlock()
}

// contentHash is FNV-1a 64. A collision would serve a wrong render, but
// at 64-bit the accidental risk over the few thousand distinct strings
// in a session is negligible.
func contentHash(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

func (c *renderCache) get(content string, width int) (string, bool) {
	if c == nil || len(content) == 0 {
		return "", false
	}
	key := contentHash(content)
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.ents[key]; ok {
		e := el.Value.(*renderCacheEntry)
		if e.width == width {
			c.order.MoveToFront(el)
			return e.output, true
		}
		// Width mismatch: report a miss; put() replaces the entry.
		// Reads stay side-effect free.
	}
	return "", false
}

func (c *renderCache) put(content string, width int, output string) {
	if c == nil || len(content) == 0 || len(output) > renderCacheMaxOutput {
		return
	}
	key := contentHash(content)
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.ents[key]; ok {
		el.Value.(*renderCacheEntry).width = width
		el.Value.(*renderCacheEntry).output = output
		c.order.MoveToFront(el)
		return
	}
	c.ents[key] = c.order.PushFront(&renderCacheEntry{hash: key, width: width, output: output})
	for c.order.Len() > renderCacheCapacity {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		c.order.Remove(oldest)
		delete(c.ents, oldest.Value.(*renderCacheEntry).hash)
	}
}

func (m *ChatModel) filterSuggestions(input string) []string {
	if input == "" || input == "/" {
		return m.allCommands
	}
	query := strings.ToLower(input)

	var prefixMatches []string
	var containsMatches []string
	var fuzzyMatches []string

	for _, cmd := range m.allCommands {
		lower := strings.ToLower(cmd)
		if strings.HasPrefix(lower, query) {
			prefixMatches = append(prefixMatches, cmd)
		} else if strings.Contains(lower, query) {
			containsMatches = append(containsMatches, cmd)
		} else if fuzzyMatch(query, lower) {
			fuzzyMatches = append(fuzzyMatches, cmd)
		}
	}

	var result []string
	result = append(result, prefixMatches...)
	result = append(result, containsMatches...)
	result = append(result, fuzzyMatches...)
	return result
}

// fuzzyMatch returns true if query approximately matches target using
// subsequence matching with tolerance for small edit distances.
func fuzzyMatch(query, target string) bool {
	if len(query) > len(target) {
		return false
	}
	qi := 0
	for ti := 0; ti < len(target) && qi < len(query); ti++ {
		if query[qi] == target[ti] {
			qi++
		}
	}
	return qi == len(query)
}

// suggestionMaxVisible is how many suggestion rows show at once: a
// phone pane cannot spare six rows of dropdown over the transcript.
func (m ChatModel) suggestionMaxVisible() int {
	if isMobilePane(m.width) {
		return 3
	}
	return 6
}

// suggestionRows is how many rows the suggestion dropdown occupies right
// now: the visible suggestions plus one overflow row when the list is
// longer than the pane's visible window. The composer budget and the
// dropdown renderer both read this, so they never disagree on narrow panes.
func (m ChatModel) suggestionRows() int {
	if !m.showSuggestions || len(m.suggestions) == 0 {
		return 0
	}
	maxVisible := m.suggestionMaxVisible()
	if len(m.suggestions) > maxVisible {
		return maxVisible + 1
	}
	return len(m.suggestions)
}

// SetModel sets the model name.
func (m *ChatModel) syncSuggestionOffset() {
	maxVisible := m.suggestionMaxVisible()
	if m.suggestionCursor < m.suggestionOffset {
		m.suggestionOffset = m.suggestionCursor
	}
	if m.suggestionCursor >= m.suggestionOffset+maxVisible {
		m.suggestionOffset = m.suggestionCursor - maxVisible + 1
	}
}

// truncateSuggestionDescription clips a command description so the
// suggestion line (prefix + two separator columns + description) stays
// inside the terminal width; an overflowing description is noise.
func (m ChatModel) truncateSuggestionDescription(prefix, description string) string {
	max := m.composerWidth() - lipgloss.Width(prefix) - 2
	if max < 10 {
		max = 10
	}
	if lipgloss.Width(description) <= max {
		return description
	}
	return description[:max-1] + "…"
}

// renderSuggestions renders the inline suggestion dropdown.
func (m ChatModel) renderSuggestions() string {
	var b strings.Builder
	maxVisible := m.suggestionMaxVisible()
	if len(m.suggestions) < maxVisible {
		maxVisible = len(m.suggestions)
	}

	start := m.suggestionOffset
	if start < 0 {
		start = 0
	}
	if maxStart := len(m.suggestions) - maxVisible; start > maxStart {
		start = maxStart
	}
	end := start + maxVisible
	if end > len(m.suggestions) {
		end = len(m.suggestions)
	}

	for i := start; i < end; i++ {
		sug := m.suggestions[i]
		indicator := "  "
		style := HelpDimStyle
		if i == m.suggestionCursor {
			indicator = IndicatorSelected + " "
			style = InfoStyle
		}
		line := style.Render(indicator + sug)
		if description := m.commandDescriptions[sug]; description != "" {
			line += HelpDimStyle.Render("  " + m.truncateSuggestionDescription(indicator+sug, description))
		}
		b.WriteString(line)
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	if len(m.suggestions) > maxVisible {
		b.WriteString("\n")
		if start > 0 {
			b.WriteString(HelpDimStyle.Render(fmt.Sprintf("  ...%d above", start)))
			if end < len(m.suggestions) {
				b.WriteString(HelpDimStyle.Render(fmt.Sprintf(" | %d below", len(m.suggestions)-end)))
			}
		} else {
			b.WriteString(HelpDimStyle.Render(fmt.Sprintf("  ...and %d more", len(m.suggestions)-end)))
		}
	}
	return b.String()
}

// Focus focuses the chat input.
