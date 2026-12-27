// LoginDialogModel is the modal login wizard: provider, masked API key,
// model. The API key is held in memory and rendered as asterisks —
// typed or pasted — so it never appears in the chat pane, session
// files, or exports. Completion hands the values to the app through
// LoginHandler, which persists them to the encrypted store.

package tui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// LoginStep is one stage of the modal wizard.
type LoginStep int

const (
	LoginStepProvider LoginStep = iota
	LoginStepAPIKey
	LoginStepModel
)

// LoginModelsProvider resolves the model list the wizard's model step
// shows for a candidate provider+key: a live list is the verified
// connection, the static catalog is the honest fallback.
type LoginModelsProvider func(provider, apiKey string) ([]ModelItem, error)

// LoginHandler receives the completed wizard values on the event loop.
type LoginHandler func(provider, apiKey, model string, a *App)

// LoginDialogModel manages the login overlay.
type LoginDialogModel struct {
	machine string
	width   int
	height  int
	showing bool
	step    LoginStep

	providerIdx int
	apiKeyBuf   string
	errorMsg    string
	linkNotice  string

	// modelsProvider is wired by the app (SetLoginModelsProvider); the
	// model step is the live-probed picker, not a free-text field.
	modelsProvider LoginModelsProvider
	picker         ModelPickerModel
	probeErr       string

	// stored is the per-provider key set snapshotted from the encrypted
	// store: keys the wizard may reuse without re-entry. In-memory only.
	stored        StoredCredentials
	storedKeyHint string
}

// NewLoginDialog creates the login dialog model.
func NewLoginDialog() LoginDialogModel {
	return LoginDialogModel{step: LoginStepProvider}
}

// SetModelsProvider wires the live model probe into the wizard's model
// StoredCredentials is the encrypted store's per-provider key set,
// snapshotted for the wizard. In-memory only — it never persists to the
// transcript. primaryKey is the most recently used provider's key, for
// the masked hint.
type StoredCredentials struct {
	keys       map[string]string
	primaryKey string
}

// NewStoredCredentials builds the wizard's stored-key snapshot from the
// encrypted store's per-provider keys and the active provider's key.
func NewStoredCredentials(keys map[string]string, primaryKey string) StoredCredentials {
	if keys == nil {
		keys = map[string]string{}
	}
	return StoredCredentials{keys: keys, primaryKey: primaryKey}
}

func (m *LoginDialogModel) SetModelsProvider(provider LoginModelsProvider) {
	m.modelsProvider = provider
}

// primaryKey returns the most recently used provider's key, for the
// masked hint.
func (s StoredCredentials) Primary() string { return s.primaryKey }

// Open resets and shows the dialog. stored carries the per-provider
// keys from the encrypted store: a stored key skips the key step only
// for its own provider, and the live model probe uses it instead of an
// empty key.
func (m *LoginDialogModel) Open(width, height int, stored StoredCredentials) {
	m.width = width
	m.height = height
	m.showing = true
	m.step = LoginStepProvider
	m.providerIdx = 0
	m.apiKeyBuf = ""
	m.errorMsg = ""
	m.linkNotice = ""
	m.probeErr = ""
	m.picker = NewModelPicker()
	m.stored = stored
	m.storedKeyHint = maskKey(stored.primaryKey)
}

// keyHint masks a key for display.
func maskKey(key string) string {
	if key == "" {
		return ""
	}
	const tailLen = 4
	if len(key) <= tailLen+1 {
		return "…" + key
	}
	prefix := key
	if len(prefix) > 6 {
		prefix = prefix[:6]
	}
	return prefix + "…" + key[len(key)-tailLen:]
}

// probeKey resolves the key the model-step probe should use: a typed
// key wins, then the stored key for THIS provider (per-provider key
// set — switching providers never loses the keys you already entered).
func (m *LoginDialogModel) probeKey() string {
	if key := normalizeLoginKey(m.apiKeyBuf); key != "" {
		return key
	}
	if key, ok := m.stored.keys[m.provider()]; ok {
		return normalizeLoginKey(key)
	}
	return ""
}

// normalizeLoginKey removes clipboard control characters, including a Windows
// NUL terminator, before a key is used in an HTTP header or saved by the wizard.
func normalizeLoginKey(key string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, key))
}

// finishKey resolves the key the login completes with.
func (m *LoginDialogModel) finishKey() string {
	return m.probeKey()
}

// loadModels fetches the live model list for the candidate provider+key
// and populates the picker. A failed probe surfaces the error next to
// the static catalog - never a silent default.
func (m *LoginDialogModel) loadModels() {
	m.probeErr = ""
	if m.modelsProvider == nil {
		return
	}
	models, err := m.modelsProvider(m.provider(), m.probeKey())
	if err != nil {
		m.probeErr = err.Error()
	}
	// Give the embedded picker the dialog's pane size, then the login
	// frame's real body budget once the default cursor decides the model
	// hint. Its own viewport sizing hugs the list instead of reserving a
	// fixed box, while the longer wizard footer and probe notice stay in
	// the budget so the selected model cannot be clipped away.
	m.picker.width = m.width
	m.picker.height = m.height
	m.picker.bodyBudget = 0
	m.picker.SetTitle("Models - " + connectionLabel(m.provider()))
	m.picker.SetModels(models)
	if len(models) > 0 {
		for i, model := range m.picker.filtered {
			if model.IsDefault {
				m.picker.cursor = i
				break
			}
		}
	}
	if m.width > 0 && m.height > 0 {
		m.picker.bodyBudget = m.modelViewportBudget()
	}
	m.picker.updateContent()
}

// Close hides the dialog.
func (m *LoginDialogModel) Close() {
	m.showing = false
}

// IsShowing reports whether the dialog is visible.
func (m LoginDialogModel) IsShowing() bool {
	return m.showing
}

// provider returns the currently selected provider id.
func (m LoginDialogModel) provider() string {
	return loginProviders[m.providerIdx]
}

// Update handles a key message. Returns (completed, cancelled,
// provider, apiKey, model). completed is true when the wizard finished;
// cancelled is true when the user aborted (Esc).
func (m *LoginDialogModel) Update(msg tea.KeyMsg) (completed, cancelled bool, provider, apiKey, model string) {
	switch m.step {
	case LoginStepProvider:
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
			p := m.provider()
			// The key step is skipped when the runtime needs no key or
			// the stored key belongs to THIS provider — a key minted for
			// another provider probed with 401s and dead-ended the
			// login.
			if !providerNeedsKey(p) || m.hasStoredKey(p) {
				m.step = LoginStepModel
				m.loadModels()
			} else {
				m.step = LoginStepAPIKey
			}
			m.errorMsg = ""
		case "esc":
			return false, true, "", "", ""
		}

	case LoginStepAPIKey:
		switch msg.String() {
		case "esc":
			return false, true, "", "", ""
		case "ctrl+b":
			// Go back to the provider step. Clear the typed key so one
			// provider's key is never carried over to another connection.
			m.step = LoginStepProvider
			m.apiKeyBuf = ""
			m.errorMsg = ""
			m.linkNotice = ""
			return false, false, "", "", ""
		case "enter":
			if normalizeLoginKey(m.apiKeyBuf) == "" {
				m.errorMsg = "API key cannot be empty."
				return false, false, "", "", ""
			}
			m.step = LoginStepModel
			m.loadModels()
			m.errorMsg = ""
		case "backspace":
			if len(m.apiKeyBuf) > 0 {
				m.apiKeyBuf = m.apiKeyBuf[:len(m.apiKeyBuf)-1]
			}
		default:
			if msg.Paste || msg.Type == tea.KeyRunes {
				m.apiKeyBuf += string(msg.Runes)
			}
		}

	case LoginStepModel:
		if msg.String() == "ctrl+r" {
			m.loadModels()
			return false, false, "", "", ""
		}
		if msg.String() == "ctrl+b" {
			m.step = LoginStepProvider
			return false, false, "", "", ""
		}
		// Lemonade requires a live selection; older providers retain their
		// catalog/default fallback when no model list is available.
		if msg.String() == "enter" && len(m.picker.filtered) == 0 {
			if m.provider() == "lemonade" {
				return false, false, "", "", ""
			}
			return true, false, m.provider(), m.finishKey(), ""
		}
		closed, _ := m.picker.Update(msg)
		if closed {
			if selected := m.picker.SelectedModel(); selected != nil {
				return true, false, m.provider(), m.finishKey(), selected.ID
			}
			if msg.String() == "esc" || msg.String() == "q" {
				return false, true, "", "", ""
			}
			return true, false, m.provider(), m.finishKey(), ""
		}
	}
	return false, false, "", "", ""
}

// View renders the dialog over the app through the shared modal frame,
// so the wizard, the provider switch, and the pickers share one width,
// one frame, and one scroll window.
func (m LoginDialogModel) View() string {
	if !m.showing {
		return ""
	}

	spec := modalSpec{preferredWidth: modalMaxWidth}
	switch m.step {
	case LoginStepProvider:
		spec.title = "Connect a model"
		spec.hint = "Local uses your hardware. Hosted sends prompts to a provider."
		if m.machine != "" && config.IsLocalProvider(m.provider()) {
			spec.hint = m.machine
		}
		spec.items = m.providerItems()
		spec.cursor = m.providerIdx
		spec.footer = "j/k: navigate  Enter: select  Esc: cancel"

	case LoginStepAPIKey:
		spec.title = "Connect · API key"
		spec.items = []modalItem{modalTextItem(m.apiKeyBody())}
		spec.cursor = -1
		spec.footer = "Enter: continue  Ctrl+B: back  Esc: cancel"

	case LoginStepModel:
		spec = m.modelStepSpec()
		spec.items = []modalItem{modalTextItem(m.modelBody())}
		spec.cursor = -1
	}

	return renderModal(m.width, m.height, spec)
}

// providerItems keeps each connection and its description together.
func (m LoginDialogModel) providerItems() []modalItem {
	return connectionItems(m.providerIdx, m.height >= 32)
}

// apiKeyBody is the key step: where a key comes from for this provider,
// the masked field, and any error. The acquisition steps are the answer
// to "how do I get one?" at the moment the wizard asks.
func (m LoginDialogModel) apiKeyBody() string {
	var b strings.Builder
	b.WriteString(HelpDimStyle.Render("Connection: "+connectionLabel(m.provider())) + "\n")
	if steps, ok := keyStepsFor(m.provider()); ok {
		b.WriteString("\n" + HelpDimStyle.Render("How to get a key:") + "\n")
		for i, s := range steps.Steps {
			b.WriteString(HelpDimStyle.Render(fmt.Sprintf("  %d. %s", i+1, s)) + "\n")
		}
		b.WriteString("  " + ansi.SetHyperlink(steps.URL) + InfoStyle.Underline(true).Render(steps.URL) + ansi.ResetHyperlink() + "\n")
		b.WriteString(HelpDimStyle.Render("  Click link / Ctrl+O: open  Ctrl+Y: copy URL") + "\n")
		if m.linkNotice != "" {
			b.WriteString(InfoStyle.Render(m.linkNotice) + "\n")
		}
	}
	b.WriteString("\n" + HelpDimStyle.Render("Paste it here (masked; safe to paste):") + "\n")
	b.WriteString("  " + PromptStyle.Render(strings.Repeat("*", len(m.apiKeyBuf))+"█") + "\n")
	if m.errorMsg != "" {
		b.WriteString("\n" + ErrorStyle.Render(m.errorMsg))
	}
	return b.String()
}

// modelStepSpec is the model step's frame description. View and the
// viewport budget both read it, so the list is sized for the frame the
// wizard actually draws.
func (m LoginDialogModel) modelStepSpec() modalSpec {
	spec := modalSpec{preferredWidth: modalMaxWidth}
	spec.title = "Connect · Choose model"
	spec.hint = "Connection: " + connectionLabel(m.provider())
	if m.probeErr == "" {
		spec.hint += " · listed models"
		if i := m.picker.cursor; i >= 0 && i < len(m.picker.filtered) {
			if hint := config.ModelHint(m.provider(), m.picker.filtered[i].ID); hint != "" {
				spec.hint = connectionLabel(m.provider()) + " · " + hint + " download"
			}
		}
	}
	spec.footer = "↑/↓ select  Enter new chat  Esc cancel  Ctrl+R refresh  Ctrl+B back  Type to filter"
	return spec
}

// modelProbeNotice renders the probe failure block shown above the list.
func (m LoginDialogModel) modelProbeNotice() string {
	var b strings.Builder
	if m.probeErr != "" {
		b.WriteString(ErrorStyle.Render("[!] Could not reach endpoint: "+m.probeErr) + "\n")
		if m.provider() == "lemonade" {
			b.WriteString(HelpDimStyle.Render("Check lemonade status, then Ctrl+R to retry. Ctrl+B changes connection.") + "\n\n")
		} else {
			b.WriteString(HelpDimStyle.Render("Showing the static catalog; these models are not verified.") + "\n\n")
		}
	}
	return b.String()
}

// modelBody is the model step: the live-probed picker, with a probe
// failure reported above it rather than silently swapped for a default.
func (m LoginDialogModel) modelBody() string {
	return m.modelProbeNotice() + m.picker.viewport.View()
}

// modelViewportBudget returns the rows left for the model list inside the
// login frame after its chrome and any probe notice. The embedded picker
// cannot use its standalone frame budget because the login footer wraps
// longer and probe errors sit above the list.
func (m LoginDialogModel) modelViewportBudget() int {
	spec := m.modelStepSpec()
	budget := modalBodyRows(m.width, m.height, spec)
	if notice := m.modelProbeNotice(); notice != "" {
		inner := modalInnerWidth(panelWidth(spec.preferredWidth, m.width))
		// Measure through the same wrapper renderModal applies; the
		// sentinel keeps the final blank line's width honest.
		rows := len(wrapLines(inner, notice+"x")) - 1
		budget -= rows
	}
	if budget < 1 {
		budget = 1
	}
	return budget
}

// hasStoredKey reports whether the store holds a key for this provider.
func (m *LoginDialogModel) hasStoredKey(provider string) bool {
	_, ok := m.stored.keys[provider]
	return ok && m.stored.keys[provider] != ""
}
