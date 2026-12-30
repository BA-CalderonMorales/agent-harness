package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// ProjectEntry is a view projection pairing a project with its assigned sessions.
type ProjectEntry struct {
	ID          string
	Name        string
	Description string
	Sessions    []SessionInfo
}

// ProjectsDelegate handles user actions triggered from the Projects tab.
type ProjectsDelegate interface {
	OnProjectCreate(name, desc string)
	OnProjectRename(id, name string)
	OnProjectDescribe(id, desc string)
	OnProjectDelete(id string)
	OnProjectOpenSession(sessionID string)
	OnProjectNewChat(projectID string)
	OnProjectUnfileSession(sessionID string)
}

type projectInputMode int

const (
	projectInputNone projectInputMode = iota
	projectInputCreate
	projectInputRename
	projectInputDescribe
)

// ProjectsModel manages the 6th TUI tab (Projects).
type ProjectsModel struct {
	width            int
	height           int
	focused          bool
	projects         []ProjectEntry
	projCursor       int
	sessCursor       int
	paneFocus        int // 0 = projects list, 1 = sessions in selected project
	confirmingDelete bool
	inputMode        projectInputMode
	inputBuf         string
	notice           string
	delegate         ProjectsDelegate
}

// NewProjectsModel creates an empty Projects tab model.
func NewProjectsModel() ProjectsModel {
	return ProjectsModel{projects: []ProjectEntry{}}
}

func (m *ProjectsModel) SetDelegate(d ProjectsDelegate) { m.delegate = d }
func (m *ProjectsModel) Focus()                         { m.focused = true }
func (m *ProjectsModel) Blur()                          { m.focused = false }
func (m ProjectsModel) Init() tea.Cmd                   { return nil }
func (m ProjectsModel) ConsumesTab() bool               { return m.focused && len(m.projects) > 0 && m.inputMode == projectInputNone }
func (m ProjectsModel) ConsumesEsc() bool               { return m.inputMode != projectInputNone || m.confirmingDelete }
func (m ProjectsModel) CapturesAllKeys() bool           { return m.inputMode != projectInputNone || m.confirmingDelete }

// SetProjects replaces the project entries while keeping cursors in bounds.
func (m *ProjectsModel) SetProjects(entries []ProjectEntry) {
	if entries == nil {
		entries = []ProjectEntry{}
	}
	m.projects = entries
	if m.projCursor >= len(m.projects) {
		m.projCursor = max(0, len(m.projects)-1)
	}
	m.clampSessionCursor()
}

func (m *ProjectsModel) SetNotice(text string) { m.notice = text }

func (m *ProjectsModel) clampSessionCursor() {
	if len(m.projects) == 0 {
		m.sessCursor = 0
		return
	}
	ss := m.projects[m.projCursor].Sessions
	if m.sessCursor >= len(ss) {
		m.sessCursor = max(0, len(ss)-1)
	}
}

// Scroll moves the active pane cursor by lines.
func (m *ProjectsModel) Scroll(lines int) {
	if len(m.projects) == 0 {
		return
	}
	if m.paneFocus == 0 {
		m.projCursor = max(0, min(len(m.projects)-1, m.projCursor+lines))
		m.sessCursor = 0
		m.clampSessionCursor()
		return
	}
	ss := m.projects[m.projCursor].Sessions
	if len(ss) == 0 {
		m.sessCursor = 0
		return
	}
	m.sessCursor = max(0, min(len(ss)-1, m.sessCursor+lines))
}

// GotoTop jumps the active pane cursor to the first item.
func (m *ProjectsModel) GotoTop() {
	if m.paneFocus == 0 {
		m.projCursor = 0
		m.sessCursor = 0
		return
	}
	m.sessCursor = 0
}

// GotoBottom jumps the active pane cursor to the last item.
func (m *ProjectsModel) GotoBottom() {
	if len(m.projects) == 0 {
		return
	}
	if m.paneFocus == 0 {
		m.projCursor = len(m.projects) - 1
		m.sessCursor = 0
		return
	}
	m.sessCursor = max(0, len(m.projects[m.projCursor].Sessions)-1)
}

func (m ProjectsModel) Update(msg tea.Msg) (ProjectsModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.KeyMsg:
		if !m.focused {
			return m, nil
		}
		if m.inputMode != projectInputNone {
			return m.handleInputKey(msg)
		}
		if m.confirmingDelete {
			switch msg.String() {
			case "y":
				m.confirmingDelete = false
				if len(m.projects) > 0 && m.delegate != nil {
					del := m.delegate
					id := m.projects[m.projCursor].ID
					return m, func() tea.Msg { del.OnProjectDelete(id); return nil }
				}
			case "n", "esc":
				m.confirmingDelete = false
			}
			return m, nil
		}
		switch msg.String() {
		case "up", "k":
			m.Scroll(-1)
		case "down", "j":
			m.Scroll(1)
		case "tab", "l", "right":
			if len(m.projects) > 0 {
				m.paneFocus = 1 - m.paneFocus
			}
		case "h", "left":
			m.paneFocus = 0
		case "n":
			m.inputMode = projectInputCreate
			m.inputBuf = ""
		case "r":
			if len(m.projects) > 0 {
				m.inputMode = projectInputRename
				m.inputBuf = m.projects[m.projCursor].Name
			}
		case "e":
			if len(m.projects) > 0 {
				m.inputMode = projectInputDescribe
				m.inputBuf = m.projects[m.projCursor].Description
			}
		case "c":
			if len(m.projects) > 0 && m.delegate != nil {
				del := m.delegate
				id := m.projects[m.projCursor].ID
				return m, func() tea.Msg { del.OnProjectNewChat(id); return nil }
			}
		case "d":
			if len(m.projects) > 0 {
				m.confirmingDelete = true
			}
		case "u":
			if m.paneFocus == 1 && len(m.projects) > 0 && m.delegate != nil {
				ss := m.projects[m.projCursor].Sessions
				if m.sessCursor < len(ss) {
					del := m.delegate
					sid := ss[m.sessCursor].ID
					return m, func() tea.Msg { del.OnProjectUnfileSession(sid); return nil }
				}
			}
		case "enter":
			if len(m.projects) > 0 && m.delegate != nil {
				if m.paneFocus == 1 {
					ss := m.projects[m.projCursor].Sessions
					if m.sessCursor < len(ss) {
						del := m.delegate
						sid := ss[m.sessCursor].ID
						return m, func() tea.Msg { del.OnProjectOpenSession(sid); return nil }
					}
				} else {
					m.paneFocus = 1
					m.sessCursor = 0
				}
			}
		}
	}
	return m, nil
}

func (m ProjectsModel) handleInputKey(msg tea.KeyMsg) (ProjectsModel, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.inputMode = projectInputNone
		m.inputBuf = ""
	case tea.KeyEnter:
		val := strings.TrimSpace(m.inputBuf)
		mode := m.inputMode
		m.inputMode = projectInputNone
		m.inputBuf = ""
		if m.delegate != nil {
			del := m.delegate
			switch mode {
			case projectInputCreate:
				if val != "" {
					return m, func() tea.Msg { del.OnProjectCreate(val, ""); return nil }
				}
			case projectInputRename:
				if val != "" && len(m.projects) > 0 {
					id := m.projects[m.projCursor].ID
					return m, func() tea.Msg { del.OnProjectRename(id, val); return nil }
				}
			case projectInputDescribe:
				if len(m.projects) > 0 {
					id := m.projects[m.projCursor].ID
					return m, func() tea.Msg { del.OnProjectDescribe(id, val); return nil }
				}
			}
		}
	case tea.KeyBackspace:
		if len(m.inputBuf) > 0 {
			r := []rune(m.inputBuf)
			m.inputBuf = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		m.inputBuf += msg.String()
	}
	return m, nil
}
