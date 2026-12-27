package tui

import (
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
)

// cycleChoice moves a choice setting to the next (dir=1) or previous
// (dir=-1) option. The cycle walks distinct values: duplicate options
// collapse to their first occurrence, so a repeated entry can never
// trap the rotation between its indices. A stored value missing from
// the options list snaps deterministically: forward lands on the first
// option, backward on the last. One helper, one fallback — the old
// three-way split (Enter defaulted to -1, arrows to 0) made Enter and
// the arrows disagree about where an unknown value lands.
func cycleChoice(s *Setting, dir int) {
	options := distinctOptions(s.Options)
	n := len(options)
	if n == 0 {
		return
	}

	idx := -1
	for i, o := range options {
		if o == s.Value {
			idx = i
			break
		}
	}
	if idx < 0 {
		if dir >= 0 {
			s.Value = options[0]
		} else {
			s.Value = options[n-1]
		}
		return
	}
	idx = (idx + dir + n) % n
	s.Value = options[idx]
}

// Update handles messages.
func (m SettingsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// The pane's height is the app's content area (tab bar and
		// status bar already subtracted upstream): the pane's own
		// header (2 lines), the focused-row detail panel
		// (settingsDetailLines), and the footer (blank spacer + hints
		// = 2) come out of it. The budget is height − (4 + detail).
		//
		// The floor is one row, not five: a floor larger than a short
		// pane can spare pushes the whole view past its budget, and the
		// frame's clip then eats the detail panel and the footer. A short
		// pane should shrink the list, never the chrome.
		vpHeight := msg.Height - (4 + settingsDetailLines)
		if vpHeight < 1 {
			vpHeight = 1
		}
		m.viewport.Width = msg.Width
		m.viewport.Height = vpHeight
		m.syncViewport()

	case tea.KeyMsg:
		if !m.focused {
			return m, nil
		}

		if m.editing {
			return m.handleEditMode(msg)
		}

		switch msg.String() {
		case "up", "k":
			m.Scroll(-1)

		case "down", "j":
			m.Scroll(1)

		case "enter", " ":
			if m.cursor < len(m.settings) {
				s := &m.settings[m.cursor]
				if s.Type == "connection" {
					return m, func() tea.Msg { return UserCommandMsg{Command: "/login"} }
				}
				if s.Type == "bool" {
					s.BoolValue = !s.BoolValue
					if m.delegate != nil {
						value := "false"
						if s.BoolValue {
							value = "true"
						}
						m.delegate.OnSettingChange(s.Key, value)
					}
				} else if s.Type == "choice" && len(s.Options) > 0 {
					cycleChoice(s, 1)
					if m.delegate != nil {
						m.delegate.OnSettingChange(s.Key, s.Value)
					}
				} else {
					m.startEditing()
				}
				m.syncViewport()
			}

		case "left", "h":
			if m.cursor < len(m.settings) {
				s := &m.settings[m.cursor]
				if s.Type == "choice" && len(s.Options) > 0 {
					cycleChoice(s, -1)
					if m.delegate != nil {
						m.delegate.OnSettingChange(s.Key, s.Value)
					}
					m.syncViewport()
				}
			}

		case "right", "l":
			if m.cursor < len(m.settings) {
				s := &m.settings[m.cursor]
				if s.Type == "choice" && len(s.Options) > 0 {
					cycleChoice(s, 1)
					if m.delegate != nil {
						m.delegate.OnSettingChange(s.Key, s.Value)
					}
					m.syncViewport()
				}
			}

		case "r":
			if m.delegate != nil {
				m.delegate.OnSettingReload()
			}
		}
	}

	return m, nil
}

// editDisplay renders the edit buffer with the caret at editCursor so
// left/right editing reads where the next character will land.
func (m SettingsModel) editDisplay() string {
	runes := []rune(m.editBuf)
	pos := m.editCursor
	if pos < 0 {
		pos = 0
	}
	if pos > len(runes) {
		pos = len(runes)
	}
	return string(runes[:pos]) + "█" + string(runes[pos:])
}

func (m *SettingsModel) handleEditMode(msg tea.KeyMsg) (SettingsModel, tea.Cmd) {
	m.editErr = ""
	runes := []rune(m.editBuf)
	pos := m.editCursor
	if pos < 0 {
		pos = 0
	}
	if pos > len(runes) {
		pos = len(runes)
	}

	switch msg.Type {
	case tea.KeyEnter:
		if m.cursor < len(m.settings) && m.delegate != nil {
			s := &m.settings[m.cursor]
			if errMsg := m.validateSetting(s, m.editBuf); errMsg != "" {
				m.editErr = errMsg
				m.editCursor = pos
				m.syncViewport()
				return *m, nil
			}
			m.delegate.OnSettingChange(s.Key, m.editBuf)
			s.Value = m.editBuf
		}
		m.editing = false
		m.editBuf = ""
		pos = 0

	case tea.KeyEsc:
		m.editing = false
		m.editBuf = ""
		m.editErr = ""
		pos = 0

	case tea.KeyBackspace:
		if pos > 0 {
			runes = append(runes[:pos-1], runes[pos:]...)
			pos--
			m.editBuf = string(runes)
		}

	case tea.KeyDelete:
		if pos < len(runes) {
			runes = append(runes[:pos], runes[pos+1:]...)
			m.editBuf = string(runes)
		}

	case tea.KeyLeft:
		if pos > 0 {
			pos--
		}

	case tea.KeyRight:
		if pos < len(runes) {
			pos++
		}

	case tea.KeyHome, tea.KeyCtrlA:
		pos = 0

	case tea.KeyEnd, tea.KeyCtrlE:
		pos = len(runes)

	case tea.KeyCtrlU:
		m.editBuf = string(runes[pos:])
		pos = 0

	case tea.KeyCtrlK:
		m.editBuf = string(runes[:pos])

	case tea.KeyCtrlW:
		i := pos
		for i > 0 && runes[i-1] == ' ' {
			i--
		}
		for i > 0 && runes[i-1] != ' ' {
			i--
		}
		m.editBuf = string(runes[:i]) + string(runes[pos:])
		pos = i

	case tea.KeySpace:
		next := make([]rune, 0, len(runes)+1)
		next = append(next, runes[:pos]...)
		next = append(next, ' ')
		next = append(next, runes[pos:]...)
		runes = next
		pos++
		m.editBuf = string(runes)

	case tea.KeyRunes:
		ins := []rune(msg.Runes)
		if len(ins) > 0 {
			next := make([]rune, 0, len(runes)+len(ins))
			next = append(next, runes[:pos]...)
			next = append(next, ins...)
			next = append(next, runes[pos:]...)
			runes = next
			pos += len(ins)
			m.editBuf = string(runes)
		}
	}

	m.editCursor = pos
	m.syncViewport()
	return *m, nil
}

func (m *SettingsModel) validateSetting(s *Setting, value string) string {
	switch s.Key {
	case "context_length", "max_tokens":
		if value == "" {
			return "value required"
		}
		n := 0
		for _, c := range value {
			if c < '0' || c > '9' {
				return "must be a positive integer"
			}
			n = n*10 + int(c-'0')
		}
		if n <= 0 {
			return "must be a positive integer"
		}
	case "temperature":
		if value == "" {
			return "value required"
		}
		f, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return "must be a number (0.0-2.0)"
		}
		if f < 0 || f > 2 {
			return "must be between 0.0 and 2.0"
		}
	case "persona":
		valid := []string{"developer", "designer", "pm", "scientist", "explorer"}
		found := false
		for _, v := range valid {
			if v == value {
				found = true
				break
			}
		}
		if !found {
			return "must be one of: developer, designer, pm, scientist, explorer"
		}
	case "permissions":
		valid := []string{"read-only", "workspace-write", "danger-full-access"}
		found := false
		for _, v := range valid {
			if v == value {
				found = true
				break
			}
		}
		if !found {
			return "must be one of: read-only, workspace-write, danger-full-access"
		}
	}
	return ""
}

func (m *SettingsModel) startEditing() {
	if m.cursor < len(m.settings) {
		m.editing = true
		m.editBuf = m.settings[m.cursor].Value
		m.editCursor = len([]rune(m.editBuf))
		m.editErr = ""
	}
}

// View renders the settings.
