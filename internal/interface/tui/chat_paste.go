package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/format"
)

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
