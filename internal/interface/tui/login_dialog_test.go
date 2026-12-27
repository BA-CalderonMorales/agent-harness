package tui

import (
	"errors"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// newTestLoginDialog wires a fake models provider and opens the dialog.
func newTestLoginDialog(t *testing.T, models LoginModelsProvider) *LoginDialogModel {
	t.Helper()
	d := NewLoginDialog()
	d.SetModelsProvider(models)
	d.Open(120, 40, StoredCredentials{})
	d.providerIdx = loginProviderIndex("local")
	return &d
}

// advanceToModelStep drives provider (local = no key step) -> model step.
func advanceToModelStep(d *LoginDialogModel) {
	d.Update(tea.KeyMsg{Type: tea.KeyEnter})
}

func TestLoginDialogModelStepShowsLiveModels(t *testing.T) {
	live := []ModelItem{
		{ID: "demo-1.0", Name: "demo-1.0", Provider: "local", IsDefault: true},
		{ID: "other-model", Name: "other-model", Provider: "local"},
	}
	d := newTestLoginDialog(t, func(provider, apiKey string) ([]ModelItem, error) {
		if provider != "local" {
			t.Fatalf("provider = %q, want local", provider)
		}
		return live, nil
	})
	advanceToModelStep(d)

	if d.step != LoginStepModel {
		t.Fatalf("step = %v, want LoginStepModel", d.step)
	}
	content := d.picker.viewport.View()
	if !strings.Contains(content, "demo-1.0") {
		t.Fatalf("model step does not show the live model list:\n%s", content)
	}
	if !strings.Contains(content, "[default]") {
		t.Fatalf("model step does not pin the provider default:\n%s", content)
	}
	if d.probeErr != "" {
		t.Fatalf("probeErr = %q, want empty for a live list", d.probeErr)
	}
}

func TestLoginDialogModelStepFailingProbeShowsErrorNotSilentDefault(t *testing.T) {
	probeErr := errors.New("connection refused")
	catalog := []ModelItem{{ID: "catalog-model", Name: "catalog-model", Provider: "openai"}}
	var sawKey string
	d := newTestLoginDialog(t, func(provider, apiKey string) ([]ModelItem, error) {
		sawKey = apiKey
		return catalog, probeErr
	})

	// openai goes through the API key step first.
	d.providerIdx = loginProviderIndex("openai")
	d.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, ch := range "sk-test-123" {
		d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(string(ch))})
	}
	d.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if sawKey != "sk-test-123" {
		t.Fatalf("models provider got key %q, want the typed key", sawKey)
	}
	if d.probeErr == "" {
		t.Fatal("failing probe must surface an error, not a silent default")
	}
	if !strings.Contains(d.probeErr, "connection refused") {
		t.Fatalf("probeErr = %q, want the probe error text", d.probeErr)
	}
	view := d.View()
	if !strings.Contains(view, "catalog-model") {
		t.Fatalf("static catalog fallback not shown:\n%s", view)
	}
	if !strings.Contains(view, "Could not reach endpoint") {
		t.Fatalf("view does not surface the probe error:\n%s", view)
	}
}

func TestLoginDialogModelStepEnterCompletesWithSelection(t *testing.T) {
	live := []ModelItem{{ID: "pick-me", Name: "pick-me", Provider: "local"}}
	d := newTestLoginDialog(t, func(provider, apiKey string) ([]ModelItem, error) {
		return live, nil
	})
	advanceToModelStep(d)

	closed, cancelled, provider, apiKey, model := d.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !closed || cancelled {
		t.Fatalf("closed=%v cancelled=%v, want closed with no cancel", closed, cancelled)
	}
	if provider != "local" || model != "pick-me" || apiKey != "" {
		t.Fatalf("completion = (%q, %q, %q), want (local, pick-me, empty)", provider, apiKey, model)
	}
}

func TestLoginDialogModelStepEnterWithoutSelectionFallsBackToDefault(t *testing.T) {
	// No models at all: Enter must still finish with the empty model so
	// completeLogin's empty->default fallback applies.
	d := newTestLoginDialog(t, func(provider, apiKey string) ([]ModelItem, error) {
		return nil, nil
	})
	advanceToModelStep(d)

	closed, cancelled, _, _, model := d.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !closed || cancelled || model != "" {
		t.Fatalf("closed=%v cancelled=%v model=%q, want closed with empty model", closed, cancelled, model)
	}
}

func TestLoginDialogProviderStepShowsBlurbs(t *testing.T) {
	d := newTestLoginDialog(t, nil)
	d.height = 100
	view := strings.Join(strings.Fields(ansi.Strip(d.View())), " ")
	for provider, blurb := range providerBlurbs {
		if !strings.Contains(view, blurb) {
			t.Fatalf("provider step missing blurb for %q: %s", provider, view)
		}
	}
}

func TestLoginDialogModelStepEscCancelsAndFilters(t *testing.T) {
	live := []ModelItem{
		{ID: "alpha-model", Name: "alpha-model", Provider: "local"},
		{ID: "beta-model", Name: "beta-model", Provider: "local"},
	}
	d := newTestLoginDialog(t, func(provider, apiKey string) ([]ModelItem, error) {
		return live, nil
	})
	advanceToModelStep(d)

	// Typing filters the picker (one rune per key, like real input).
	for _, ch := range "beta" {
		d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(string(ch))})
	}
	if !strings.Contains(d.picker.viewport.View(), "beta-model") {
		t.Fatal("filter did not narrow the model list")
	}
	if strings.Contains(d.picker.viewport.View(), "alpha-model") {
		t.Fatal("filter did not exclude non-matching models")
	}

	closed, cancelled, _, _, _ := d.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if closed || !cancelled {
		t.Fatalf("Esc: closed=%v cancelled=%v, want cancelled wizard", closed, cancelled)
	}
}

// TestLoginModelStepHugsTheListAndDropsProviderTags: a single-provider
// model list must not repeat "[FW] " on every row, and the embedded
// picker must hug the rows it has instead of reserving a tall box of
// blank rows under a handful of models.
func TestLoginModelStepHugsTheListAndDropsProviderTags(t *testing.T) {
	d := NewLoginDialog()
	d.SetModelsProvider(func(string, string) ([]ModelItem, error) {
		return []ModelItem{
			{ID: "accounts/fireworks/models/a", Name: "accounts/fireworks/models/a", Provider: "fireworks", IsDefault: true},
			{ID: "accounts/fireworks/models/b", Name: "accounts/fireworks/models/b", Provider: "fireworks"},
		}, nil
	})
	d.Open(120, 36, NewStoredCredentials(map[string]string{"fireworks": "fw-key"}, ""))
	d.providerIdx = loginProviderIndex("fireworks")
	d.Update(tea.KeyMsg{Type: tea.KeyEnter}) // stored key skips the key step
	if d.step != LoginStepModel {
		t.Fatalf("step = %v, want LoginStepModel", d.step)
	}
	if d.picker.viewport.Height != 2 {
		t.Fatalf("picker viewport height = %d, want 2 (hug the model list)", d.picker.viewport.Height)
	}
	view := ansi.Strip(d.View())
	if strings.Contains(view, "[FW]") {
		t.Fatalf("single-provider model list repeats the provider tag:\n%s", view)
	}
	top, bottom := -1, -1
	for i, line := range strings.Split(view, "\n") {
		if top < 0 && strings.Contains(line, "╭") {
			top = i
		}
		if strings.Contains(line, "╰") {
			bottom = i
		}
	}
	if top < 0 || bottom < 0 {
		t.Fatalf("model step panel border missing:\n%s", view)
	}
	if panelRows := bottom - top + 1; panelRows > 14 {
		t.Fatalf("model step panel stretched to %d rows for two models:\n%s", panelRows, view)
	}
	for _, want := range []string{"models/a", "models/b"} {
		if !strings.Contains(view, want) {
			t.Fatalf("model step dropped %q:\n%s", want, view)
		}
	}
}

// TestLoginModelListKeepsSelectionVisibleInLoginFrame: the embedded
// picker must use the login dialog's body budget (longer footer, probe
// notice) rather than its standalone frame, so the selected model stays
// on screen while navigating a long list.
func TestLoginModelListKeepsSelectionVisibleInLoginFrame(t *testing.T) {
	models := make([]ModelItem, 40)
	for i := range models {
		id := fmt.Sprintf("model-%02d", i)
		models[i] = ModelItem{ID: id, Name: id, Provider: "local"}
	}
	for _, tc := range []struct {
		name  string
		probe error
	}{
		{"listed models", nil},
		{"probe error notice", errors.New("connection refused")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := NewLoginDialog()
			d.SetModelsProvider(func(string, string) ([]ModelItem, error) {
				return models, tc.probe
			})
			d.Open(80, 24, StoredCredentials{})
			d.providerIdx = loginProviderIndex("local")
			d.Update(tea.KeyMsg{Type: tea.KeyEnter})
			for i := 0; i < 14; i++ {
				d.Update(tea.KeyMsg{Type: tea.KeyDown})
			}
			if d.picker.cursor != 14 {
				t.Fatalf("cursor = %d, want 14", d.picker.cursor)
			}
			view := ansi.Strip(d.View())
			if !strings.Contains(view, "model-14") {
				t.Fatalf("selected model-14 is not visible in the login frame:\n%s", view)
			}
		})
	}
}

func TestLemonadeTaskHintsFitThePicker(t *testing.T) {
	for _, size := range [][2]int{{112, 29}, {65, 20}} {
		d := NewLoginDialog()
		d.SetModelsProvider(func(string, string) ([]ModelItem, error) {
			return []ModelItem{
				{ID: "qwen3.5-dflash2-4b-FLM", Provider: "lemonade", IsDefault: true},
				{ID: "ornith1.5-9b-FLM", Provider: "lemonade"},
				{ID: "custom", Provider: "lemonade"},
			}, nil
		})
		d.Open(size[0], size[1], StoredCredentials{})
		advanceToModelStep(&d)
		view := ansi.Strip(d.View())
		if !strings.Contains(view, "Quick chat") || !strings.Contains(view, "qwen3.5-dflash2-4b-FLM") {
			t.Fatal(view)
		}
		if size[0] > 100 && !strings.Contains(view, "Coding with tools") {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > size[0] {
				t.Fatal("model picker overflow", line)
			}
		}
		d.Update(tea.KeyMsg{Type: tea.KeyDown})
		if !strings.Contains(ansi.Strip(d.View()), "Coding with tools") {
			t.Fatal("selected hint unavailable")
		}
	}
}
