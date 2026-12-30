package main

import (
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

// tuiHomeDelegate connects TUI home dashboard to the app.
type tuiHomeDelegate struct {
	app    *App
	tuiApp *tui.App
}

func (d *tuiHomeDelegate) OnDeleteSession(id string) {
	d.app.deleteSession(id, d.tuiApp)
}

func (d *tuiHomeDelegate) OnNewChat() {
	// The rotation is startFreshSession's app-side path (the same one
	// login uses): save the current session, carry the persona,
	// re-anchor on a fresh session for the configured model.
	if err := d.app.startFreshSession(d.app.config.Model); err != nil {
		d.tuiApp.Send(tui.StatusMsg{Text: sprintf("Failed to start new chat: %v", err), Type: "error"})
		return
	}
	d.app.setSessionAutoApproved(false, d.tuiApp)
	if d.app.costTracker != nil {
		d.app.costTracker.SetModel(d.app.session.Model)
	}
	d.tuiApp.Send(tui.SessionActivatedMsg{
		SessionID:      d.app.session.ID,
		Transcript:     nil,
		Model:          d.app.session.Model,
		Persona:        d.app.session.Persona,
		Sessions:       d.app.getSessionInfos(),
		Notice:         sprintf("Started new chat %s", shortSessionID(d.app.session.ID)),
		NoticeType:     "success",
		SwitchToChat:   true,
		PermissionMode: d.app.config.PermissionMode.String(),
		EstTokens:      d.app.session.EstimateTokens(),
	})
}

func (d *tuiHomeDelegate) OnExportSession() {
	// The export journey: the modal lists the sessions (the same source
	// the Sessions tab uses), the pick runs the existing export, and the
	// bottom notification confirms with the file path. Esc cancels.
	d.tuiApp.OpenExportPicker(d.app.getSessionInfos())
}

func (d *tuiHomeDelegate) OnLoadSession(id string) {
	d.app.loadSession(id, d.tuiApp)
}
