package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// ProviderPickHandler receives the chosen provider on the event loop.
type ProviderPickHandler func(provider string, a *App)

// ProviderPickerModel manages the provider-switch overlay.
type ProviderPickerModel struct {
	width       int
	height      int
	showing     bool
	providerIdx int
}

// NewProviderPicker creates the provider picker model.
func NewProviderPicker() ProviderPickerModel {
	return ProviderPickerModel{}
}

// Open resets and shows the picker.
func (m *ProviderPickerModel) Open(width, height int) {
	m.OpenAt(width, height, "")
}

// OpenAt shows the picker with the current provider highlighted, so a
// switch starts where the user already is instead of at the top of the list.
func (m *ProviderPickerModel) OpenAt(width, height int, current string) {
	m.width = width
	m.height = height
	m.showing = true
	m.providerIdx = 0
	for i, provider := range loginProviders {
		if provider == current {
			m.providerIdx = i
			break
		}
	}
}

// Close hides the picker.
func (m *ProviderPickerModel) Close() {
	m.showing = false
}

// IsShowing reports whether the picker is visible.
func (m ProviderPickerModel) IsShowing() bool {
	return m.showing
}

// provider returns the currently selected provider id.
func (m ProviderPickerModel) provider() string {
	return loginProviders[m.providerIdx]
}

// Update handles a key message. Returns (completed, cancelled, provider).
func (m *ProviderPickerModel) Update(msg tea.KeyMsg) (completed, cancelled bool, provider string) {
	switch msg.String() {
	case "up", "k":
		if m.providerIdx > 0 {
			m.providerIdx--
		}
	case "down", "j":
		if m.providerIdx < len(loginProviders)-1 {
			m.providerIdx++
		}
	case "enter", " ":
		return true, false, m.provider()
	case "esc":
		return false, true, ""
	}
	return false, false, ""
}

// View renders the picker centered over the app. It goes through the
// shared modal frame like every other overlay: one width, one frame,
// and a scroll window so the list stays reachable on a short pane.
func (m ProviderPickerModel) View() string {
	if !m.showing {
		return ""
	}

	items := connectionItems(m.providerIdx, false)

	return renderModal(m.width, m.height, modalSpec{
		title:          "Switch provider",
		hint:           "On this computer or hosted inference. Saved credentials are retained.",
		items:          items,
		footer:         "j/k: navigate  Enter: pick + models  Esc: cancel",
		preferredWidth: modalMaxWidth,
		cursor:         m.providerIdx,
	})
}

// PreviewProvider opens the selected provider's key or model step. Esc
// discards the candidate without touching the current connection.
func (a *App) PreviewProvider(provider string, stored StoredCredentials) {
	for i, id := range loginProviders {
		if id == provider {
			a.loginDialog.Open(a.width, a.height, stored)
			a.loginDialog.providerIdx = i
			a.loginDialog.Update(tea.KeyMsg{Type: tea.KeyEnter})
			return
		}
	}
}
