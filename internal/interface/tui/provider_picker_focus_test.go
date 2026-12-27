package tui

import "testing"

// TestProviderPickerStartsOnCurrentProvider: opening the switch picker
// highlights the active provider instead of resetting to the first row.
func TestProviderPickerStartsOnCurrentProvider(t *testing.T) {
	app := NewApp()
	app.width = 100
	app.height = 30
	app.provider = "openai"

	app.OpenProviderPicker()

	want := 0
	for i, provider := range loginProviders {
		if provider == "openai" {
			want = i
			break
		}
	}
	if app.providerPicker.providerIdx != want {
		t.Fatalf("providerIdx = %d, want %d (openai)", app.providerPicker.providerIdx, want)
	}
}

// TestProviderPickerUnknownProviderFallsBackToTop keeps the old default
// when the active provider is not in the selectable list.
func TestProviderPickerUnknownProviderFallsBackToTop(t *testing.T) {
	p := NewProviderPicker()
	p.OpenAt(100, 30, "not-a-provider")
	if p.providerIdx != 0 {
		t.Fatalf("providerIdx = %d, want 0", p.providerIdx)
	}
}
