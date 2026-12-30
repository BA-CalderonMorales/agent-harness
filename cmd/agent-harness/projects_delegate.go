package main

import (
	"fmt"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/projects"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

func (app *App) ensureProjectsStore() *projects.Store {
	if app.projectsStore == nil {
		app.projectsStore = projects.NewStore(config.DataHome())
	}
	return app.projectsStore
}

func (app *App) buildProjectEntries() []tui.ProjectEntry {
	store := app.ensureProjectsStore()
	list, err := store.Load()
	if err != nil {
		return []tui.ProjectEntry{}
	}
	allSessions := app.getSessionInfos()
	byID := make(map[string]tui.SessionInfo, len(allSessions))
	for _, s := range allSessions {
		byID[s.ID] = s
	}
	out := make([]tui.ProjectEntry, 0, len(list))
	for _, p := range list {
		var assigned []tui.SessionInfo
		for _, sid := range p.SessionIDs {
			if s, ok := byID[sid]; ok {
				assigned = append(assigned, s)
			}
		}
		out = append(out, tui.ProjectEntry{
			ID:          p.ID,
			Name:        p.Name,
			Description: p.Description,
			Sessions:    assigned,
		})
	}
	return out
}

func (app *App) refreshProjectsUI(ta *tui.App) {
	if ta == nil {
		return
	}
	ta.Send(tui.ProjectsRefreshedMsg{Entries: app.buildProjectEntries()})
	ta.Send(tui.SessionsRefreshedMsg{Sessions: app.getSessionInfos()})
}

type tuiProjectsDelegate struct {
	app    *App
	tuiApp *tui.App
}

func (d *tuiProjectsDelegate) OnProjectCreate(name, desc string) {
	if _, err := d.app.ensureProjectsStore().Create(name, desc); err != nil {
		d.tuiApp.Send(tui.StatusMsg{Text: fmt.Sprintf("Failed to create project: %v", err), Type: "error"})
		return
	}
	d.app.refreshProjectsUI(d.tuiApp)
}

func (d *tuiProjectsDelegate) OnProjectRename(id, name string) {
	if err := d.app.ensureProjectsStore().Rename(id, name); err != nil {
		d.tuiApp.Send(tui.StatusMsg{Text: fmt.Sprintf("Failed to rename project: %v", err), Type: "error"})
		return
	}
	d.app.refreshProjectsUI(d.tuiApp)
}

func (d *tuiProjectsDelegate) OnProjectDescribe(id, desc string) {
	if err := d.app.ensureProjectsStore().SetDescription(id, desc); err != nil {
		d.tuiApp.Send(tui.StatusMsg{Text: fmt.Sprintf("Failed to update description: %v", err), Type: "error"})
		return
	}
	d.app.refreshProjectsUI(d.tuiApp)
}

func (d *tuiProjectsDelegate) OnProjectDelete(id string) {
	if err := d.app.ensureProjectsStore().Delete(id); err != nil {
		d.tuiApp.Send(tui.StatusMsg{Text: fmt.Sprintf("Failed to delete project: %v", err), Type: "error"})
		return
	}
	d.app.refreshProjectsUI(d.tuiApp)
}

func (d *tuiProjectsDelegate) OnProjectOpenSession(sessionID string) {
	d.app.loadSession(sessionID, d.tuiApp)
}

func (d *tuiProjectsDelegate) OnProjectNewChat(projectID string) {
	if err := d.app.startFreshSession(d.app.config.Model); err != nil {
		d.tuiApp.Send(tui.StatusMsg{Text: fmt.Sprintf("Failed to start new chat: %v", err), Type: "error"})
		return
	}
	d.app.setSessionAutoApproved(false, d.tuiApp)
	_ = d.app.ensureProjectsStore().AssignSession(projectID, d.app.session.ID)
	d.app.refreshProjectsUI(d.tuiApp)
	d.tuiApp.Send(tui.SessionActivatedMsg{
		SessionID:      d.app.session.ID,
		Transcript:     nil,
		Model:          d.app.session.Model,
		Persona:        d.app.session.Persona,
		Sessions:       d.app.getSessionInfos(),
		Notice:         fmt.Sprintf("Started new chat %s", shortSessionID(d.app.session.ID)),
		NoticeType:     "success",
		SwitchToChat:   true,
		PermissionMode: d.app.config.PermissionMode.String(),
		EstTokens:      d.app.session.EstimateTokens(),
	})
}

func (d *tuiProjectsDelegate) OnProjectUnfileSession(sessionID string) {
	if err := d.app.ensureProjectsStore().UnassignSession(sessionID); err != nil {
		d.tuiApp.Send(tui.StatusMsg{Text: fmt.Sprintf("Failed to unfile session: %v", err), Type: "error"})
		return
	}
	d.app.refreshProjectsUI(d.tuiApp)
}

func (app *App) handleProjectSlashCommand(args string, ta *tui.App) (string, error) {
	parts := strings.Fields(strings.TrimSpace(args))
	if len(parts) == 0 {
		list, err := app.ensureProjectsStore().Load()
		if err != nil {
			return "", err
		}
		if len(list) == 0 {
			return "No projects yet. Use /project new <name> or press 6 for the Projects tab.", nil
		}
		lines := make([]string, 0, len(list))
		for _, p := range list {
			lines = append(lines, fmt.Sprintf("- %s (%d chats)", p.Name, len(p.SessionIDs)))
		}
		return strings.Join(lines, "\n"), nil
	}
	switch strings.ToLower(parts[0]) {
	case "new":
		name := strings.TrimSpace(strings.Join(parts[1:], " "))
		if name == "" {
			return "", fmt.Errorf("usage: /project new <name>")
		}
		p, err := app.ensureProjectsStore().Create(name, "")
		if err != nil {
			return "", err
		}
		app.refreshProjectsUI(ta)
		return fmt.Sprintf("Created project %q.", p.Name), nil
	case "add":
		name := strings.TrimSpace(strings.Join(parts[1:], " "))
		if name == "" {
			return "", fmt.Errorf("usage: /project add <name>")
		}
		store := app.ensureProjectsStore()
		p, ok := store.FindByName(name)
		if !ok {
			var err error
			p, err = store.Create(name, "")
			if err != nil {
				return "", err
			}
		}
		if app.session == nil || app.session.ID == "" {
			return "", fmt.Errorf("no active session to file")
		}
		if err := store.AssignSession(p.ID, app.session.ID); err != nil {
			return "", err
		}
		app.refreshProjectsUI(ta)
		return fmt.Sprintf("Filed current chat in project %q.", p.Name), nil
	case "remove", "unfile":
		if app.session == nil || app.session.ID == "" {
			return "", fmt.Errorf("no active session to unfile")
		}
		if err := app.ensureProjectsStore().UnassignSession(app.session.ID); err != nil {
			return "", err
		}
		app.refreshProjectsUI(ta)
		return "Removed current chat from its project.", nil
	default:
		return "", fmt.Errorf("usage: /project [new <name> | add <name> | remove]")
	}
}
