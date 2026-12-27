package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestLoginAPIKeyCanGoBack: Ctrl+B on the API key step returns to the
// provider list, clears the typed key, and does not cancel the wizard.
func TestLoginAPIKeyCanGoBack(t *testing.T) {
	d := NewLoginDialog()
	d.Open(100, 30, NewStoredCredentials(nil, ""))
	d.providerIdx = 4 // openai, which needs a key
	if d.provider() != "openai" {
		t.Fatalf("test setup picked %q, want openai", d.provider())
	}

	done, cancelled, _, _, _ := d.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if done || cancelled || d.step != LoginStepAPIKey {
		t.Fatalf("Enter on provider gave step=%v done=%v cancelled=%v", d.step, done, cancelled)
	}
	for _, r := range "sk-test" {
		d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if d.apiKeyBuf != "sk-test" {
		t.Fatalf("apiKeyBuf = %q, want sk-test", d.apiKeyBuf)
	}

	done, cancelled, _, _, _ = d.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	if done || cancelled {
		t.Fatalf("Ctrl+B ended the wizard: done=%v cancelled=%v", done, cancelled)
	}
	if d.step != LoginStepProvider {
		t.Fatalf("step after Ctrl+B = %v, want provider", d.step)
	}
	if d.apiKeyBuf != "" {
		t.Fatalf("typed key survived back navigation: %q", d.apiKeyBuf)
	}

	d.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if d.step != LoginStepAPIKey {
		t.Fatalf("re-entering key step gave %v", d.step)
	}
	if view := SanitizeANSI(d.View()); !strings.Contains(view, "Ctrl+B") {
		t.Fatalf("key step footer lost the back hint:\n%s", view)
	}
}
