package main

import (
	"github.com/BA-CalderonMorales/agent-harness/internal/core/record"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/state"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"sort"
)

// getSessionInfos returns session info for TUI. Empty sessions are
// dropped: a just-created session has nothing to resume, and "0 msgs ·
// 0 turns" in Recent Sessions is noise on the first boot.
func (app *App) getSessionInfos() []tui.SessionInfo {
	sessions, unreadable, err := app.sessionManager.ListSessionsWithIssues()
	if err != nil {
		sessions = []state.SessionMetadata{}
		unreadable = 0
	}

	// Ensure current session is included (a fresh, not-yet-saved session
	// is invisible on disk and would otherwise vanish from the list the
	// moment it is created).
	currentSession := app.sessionManager.GetCurrent()
	sessions = ensureCurrentSession(sessions, currentSession)

	infos := convertToSessionInfos(sessions, currentSession)
	store := app.ensureProjectsStore()
	projBySession := map[string]string{}
	if list, err := store.Load(); err == nil {
		for _, p := range list {
			for _, sid := range p.SessionIDs {
				projBySession[sid] = p.Name
			}
		}
	}
	filtered := infos[:0]
	for _, info := range infos {
		if info.MessageCount > 0 {
			info.ProjectName = projBySession[info.ID]
			filtered = append(filtered, info)
		}
	}
	if unreadable > 0 {
		if len(filtered) == 0 {
			filtered = append(filtered, tui.SessionInfo{UnreadableCount: unreadable})
		} else {
			filtered[0].UnreadableCount = unreadable
		}
	}
	return filtered
}

// ensureCurrentSession adds the current session to the list when it is
// missing (fresh in-memory session not yet persisted). Dedupes
// defensively: the disk list may already contain it.
func ensureCurrentSession(sessions []state.SessionMetadata, current *state.Session) []state.SessionMetadata {
	if current == nil || current.ID == "" {
		return sessions
	}
	for _, s := range sessions {
		if s.ID == current.ID {
			return sessions
		}
	}
	return append(sessions, current.GetMetadata())
}

// convertToSessionInfos converts SessionMetadata to SessionInfo.
func convertToSessionInfos(sessions []state.SessionMetadata, current *state.Session) []tui.SessionInfo {
	infos := make([]tui.SessionInfo, 0, len(sessions))
	for _, s := range sessions {
		infos = append(infos, tui.SessionInfo{
			ID:           s.ID,
			Title:        sessionLabel(s),
			MessageCount: s.MessageCount,
			Turns:        s.Turns,
			CreatedAt:    s.CreatedAt,
			UpdatedAt:    s.UpdatedAt,
			Model:        s.Model,
			IsActive:     current != nil && s.ID == current.ID,
		})
	}
	sort.Slice(infos, func(i, j int) bool {
		return infos[i].UpdatedAt.After(infos[j].UpdatedAt)
	})
	return infos
}

// Session lists can appear on shared screens. Use the start time and
// a short disambiguator without exposing the opening prompt.
func sessionLabel(s state.SessionMetadata) string {
	id := shortSessionID(s.ID)
	if s.CreatedAt.IsZero() {
		return "Session " + id
	}
	return s.CreatedAt.Local().Format("Jan 02 15:04") + " · " + id
}

func shortSessionID(id string) string { return string([]rune(id)[:min(8, len([]rune(id)))]) }

// recordMessage keeps the session's structured record current. Call it right
// after the message was added to the session and before the session is saved,
// so the record line and the message land in the same write. The record is
// evidence only: nothing reads it back into a request yet.
func (app *App) recordMessage(msg types.Message) {
	s := app.session
	if s == nil {
		return
	}
	if s.Record.IsZero() && len(s.Messages) > 1 {
		// A session that predates the record (or one whose file had no record
		// line) rebuilds from its whole transcript, which already holds msg.
		s.Record = record.Fold(s.Messages)
		return
	}
	s.Record = record.Apply(s.Record, msg)
}

// rebuildRecord gives a session loaded from a file without a record line the
// record its transcript implies. A session that has one is left alone.
func rebuildRecord(s *state.Session) {
	if s != nil && s.Record.IsZero() && len(s.Messages) > 0 {
		s.Record = record.Fold(s.Messages)
	}
}
