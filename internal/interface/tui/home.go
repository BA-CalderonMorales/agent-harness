// Home dashboard view — project overview, quick actions, and contextual guidance

package tui

import (
	"sort"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

// ---------------------------------------------------------------------------
// HomeDelegate handles actions from the home view
// ---------------------------------------------------------------------------
type HomeDelegate interface {
	OnNewChat()
	OnExportSession()
	OnLoadSession(id string)
	OnDeleteSession(id string)
}

// ---------------------------------------------------------------------------
// ProjectInfo holds contextual project metadata
// ---------------------------------------------------------------------------
type ProjectInfo struct {
	Name             string
	Type             string // "Go", "Node", "Python", etc.
	GitBranch        string
	GitCommit        string
	HasChanges       bool
	UncommittedCount int
	LastCommitMsg    string
}

// ---------------------------------------------------------------------------
// HomeModel is the dashboard view model
// ---------------------------------------------------------------------------
type HomeModel struct {
	width           int
	height          int
	focused         bool
	project         ProjectInfo
	tagline         string
	sessions        []SessionInfo
	model           string
	provider        string
	permissionMode  string
	persona         string
	estimatedTokens     int
	lastDecodeTPS       float64
	sessionAutoApproved bool
	setupRequired       bool
	machine             string
	modelFitBadge       string
	unreadableCount     int

	// deleting indexes the pending session deletion; -1 when idle. The
	// y/n confirm mirrors the Sessions tab — same verb, same safety.
	deleting int

	// Quick action cursor (spans both actions and sessions)
	actionCursor int
	actions      []homeAction

	// viewport is the scroll window for the dashboard body. The header
	// and footer are pinned outside it; the banners, the Project card,
	// Quick Actions, and Recent Sessions scroll through it. Without a
	// window the pane's height simply hid the tail of the dashboard.
	viewport viewport.Model

	// Delegate
	delegate HomeDelegate
}

func (m *HomeModel) totalItems() int {
	return len(m.actions) + len(m.sessions)
}

func (m *HomeModel) cursorInActions() bool {
	return m.actionCursor < len(m.actions)
}

func (m *HomeModel) cursorSessionIndex() int {
	return m.actionCursor - len(m.actions)
}

func (m *HomeModel) clampCursor() {
	max := m.totalItems() - 1
	if max < 0 {
		max = 0
	}
	if m.actionCursor > max {
		m.actionCursor = max
	}
	if m.actionCursor < 0 {
		m.actionCursor = 0
	}
}

type homeAction struct {
	Label       string
	Key         string
	Description string
	Handler     func()
}

// NewHomeModel creates a new home dashboard model.
func NewHomeModel() HomeModel {
	return HomeModel{
		actionCursor: 0,
		actions:      make([]homeAction, 0),
		deleting:     -1,
		viewport:     newViewport(80, 20),
	}
}

// SetDelegate sets the home delegate.
func (m *HomeModel) SetDelegate(delegate HomeDelegate) {
	m.delegate = delegate
}

// SetProjectInfo updates the project context.
func (m *HomeModel) SetProjectInfo(info ProjectInfo) {
	m.project = info
}

// SetSessions updates the recent sessions list.
func (m *HomeModel) SetSessions(sessions []SessionInfo) {
	m.unreadableCount = 0
	readable := make([]SessionInfo, 0, len(sessions))
	for _, session := range sessions {
		if session.UnreadableCount > m.unreadableCount {
			m.unreadableCount = session.UnreadableCount
		}
		if session.ID != "" {
			readable = append(readable, session)
		}
	}
	sort.SliceStable(readable, func(i, j int) bool { return readable[i].UpdatedAt.After(readable[j].UpdatedAt) })
	m.sessions = readable
	m.clampCursor()
}

// SetStatus updates the runtime status display.
// SetProvider records the active provider for the home base strip.
func (m *HomeModel) SetProvider(provider string) {
	m.provider = provider
}

func (m *HomeModel) SetStatus(model, permissionMode, persona string, estimatedTokens int) {
	m.model = model
	m.permissionMode = permissionMode
	m.persona = persona
	m.estimatedTokens = estimatedTokens
}

// SetLastDecodeTPS records the latest turn's decode throughput for display on Home.
func (m *HomeModel) SetLastDecodeTPS(tps float64) {
	if tps > 0 {
		m.lastDecodeTPS = tps
	}
}

// SetSessionAutoApproved records whether commands are auto-approved for this session.
func (m *HomeModel) SetSessionAutoApproved(enabled bool) {
	m.sessionAutoApproved = enabled
}

// SetHardwareInfo updates the machine summary and current model fit badge on Home.
func (m *HomeModel) SetHardwareInfo(summary, fitBadge string) {
	m.machine = summary
	m.modelFitBadge = fitBadge
}

// SetSetupRequired shows the setup banner when the provider probe reports
// a misconfigured state (no key/model), giving the dead end a handle.
func (m *HomeModel) SetSetupRequired(required bool) {
	m.setupRequired = required
}

// Init initializes the home model.
func (m *HomeModel) Init() tea.Cmd {
	m.rebuildActions()
	return nil
}

// Update handles messages.
// homeStripRows returns the height the pinned home base strip takes, or
// zero when the pane is too short to afford it. A short pane keeps its
// rows for the things the user can act on.
func homeStripRows(height int) int {
	if height >= 12 {
		return 3
	}
	return 0
}

func (m *HomeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.rebuildActions()
		// Budget the scroll window from the pane less the pinned chrome.
		// The floor is one row, not five: a floor larger than what a short
		// pane can spare pushes the view past its budget and the frame's
		// clip then eats the footer — the trap the chat composer had. A
		// short pane should shrink the list, never the chrome.
		vpHeight := msg.Height - homeChromeRows - homeStripRows(msg.Height)
		if vpHeight < 1 {
			vpHeight = 1
		}
		m.viewport.Width = msg.Width
		m.viewport.Height = vpHeight

	case tea.KeyMsg:
		if !m.focused {
			return m, nil
		}

		// While a deletion is pending, y commits and n/Esc cancels;
		// any other key keeps the pending state and navigates.
		if m.deleting >= 0 {
			switch msg.String() {
			case "y":
				if m.deleting < len(m.sessions) && m.delegate != nil {
					m.delegate.OnDeleteSession(m.sessions[m.deleting].ID)
				}
				m.deleting = -1
				return m, nil
			case "n", "esc":
				m.deleting = -1
				return m, nil
			}
		}

		switch msg.String() {
		case "up", "k":
			if m.actionCursor > 0 {
				m.actionCursor--
			}
		case "down", "j":
			if m.actionCursor < m.totalItems()-1 {
				m.actionCursor++
			}
		case "enter", " ":
			if m.cursorInActions() {
				if m.actionCursor < len(m.actions) && m.actions[m.actionCursor].Handler != nil {
					m.actions[m.actionCursor].Handler()
				}
			} else if m.delegate != nil {
				idx := m.cursorSessionIndex()
				if idx >= 0 && idx < len(m.sessions) {
					m.delegate.OnLoadSession(m.sessions[idx].ID)
				}
			}
		case "d":
			// Delete the session under the cursor (sessions region only;
			// action shortcuts keep precedence elsewhere). Asks first:
			// y commits, n/Esc backs out.
			if !m.cursorInActions() {
				idx := m.cursorSessionIndex()
				if idx >= 0 && idx < len(m.sessions) {
					m.deleting = idx
				}
			}

		default:
			// Handle individual action shortcuts
			for _, action := range m.actions {
				if action.Key != "" && msg.String() == action.Key {
					if action.Handler != nil {
						action.Handler()
					}
					return m, nil
				}
			}
		}
	}

	return m, nil
}
func (m *HomeModel) Focus() {
	m.focused = true
}

// Blur blurs the home view.
func (m *HomeModel) Blur() {
	m.focused = false
}

// ConsumesTab returns whether this view consumes Tab key.
func (m HomeModel) ConsumesTab() bool {
	return false
}

// ConsumesEsc returns whether this view consumes Esc key. A pending
// delete confirmation owns Esc: backing out of it must not fall through
// to the app-level "leave typing mode" or agent-cancel action.
func (m HomeModel) ConsumesEsc() bool {
	return m.deleting >= 0
}

// CapturesAllKeys returns whether this view should receive all keys
// before global shortcuts are applied.
func (m HomeModel) CapturesAllKeys() bool {
	return m.deleting >= 0
}

// Scroll moves the cursor. Single steps wrap, matching the Settings tab;
// page jumps stop at the ends so a half-page jump cannot silently lap the
// list and land the reader back where they started.
func (m *HomeModel) Scroll(lines int) {
	n := m.totalItems()
	if n == 0 {
		return
	}
	if lines == -1 && m.actionCursor == 0 {
		m.actionCursor = n - 1
		return
	}
	if lines == 1 && m.actionCursor == n-1 {
		m.actionCursor = 0
		return
	}
	m.actionCursor = max(0, min(n-1, m.actionCursor+lines))
}

// GotoTop scrolls to top action.
func (m *HomeModel) GotoTop() {
	m.actionCursor = 0
}

// GotoBottom scrolls to bottom action.
func (m *HomeModel) GotoBottom() {
	if m.totalItems() > 0 {
		m.actionCursor = m.totalItems() - 1
	}
}
