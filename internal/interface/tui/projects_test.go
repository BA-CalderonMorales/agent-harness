package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type stubProjectsDelegate struct {
	created, renamed, described, deleted, opened, newChat, unfiled string
}

func (d *stubProjectsDelegate) OnProjectCreate(name, _ string)    { d.created = name }
func (d *stubProjectsDelegate) OnProjectRename(id, name string)   { d.renamed = id + ":" + name }
func (d *stubProjectsDelegate) OnProjectDescribe(id, desc string) { d.described = id + ":" + desc }
func (d *stubProjectsDelegate) OnProjectDelete(id string)         { d.deleted = id }
func (d *stubProjectsDelegate) OnProjectOpenSession(id string)    { d.opened = id }
func (d *stubProjectsDelegate) OnProjectNewChat(id string)        { d.newChat = id }
func (d *stubProjectsDelegate) OnProjectUnfileSession(id string)  { d.unfiled = id }

func TestProjectsModelKeysAndLayout(t *testing.T) {
	del := &stubProjectsDelegate{}
	m := NewProjectsModel()
	m.SetDelegate(del)
	m.Focus()
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m.SetProjects([]ProjectEntry{
		{ID: "p1", Name: "Sprint", Description: "Core features", Sessions: []SessionInfo{{ID: "s1", Title: "Search fix", Turns: 3}}},
	})

	// Create
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	for _, r := range "Docs" {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if del.created != "Docs" {
		t.Fatalf("created = %q, want Docs", del.created)
	}

	// New chat in selected project
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	if del.newChat != "p1" {
		t.Fatalf("newChat = %q, want p1", del.newChat)
	}

	// Switch to sessions pane, open & unfile
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if del.opened != "s1" {
		t.Fatalf("opened = %q, want s1", del.opened)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	if del.unfiled != "s1" {
		t.Fatalf("unfiled = %q, want s1", del.unfiled)
	}

	// Delete confirm
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if del.deleted != "p1" {
		t.Fatalf("deleted = %q, want p1", del.deleted)
	}

	// Wide & narrow frame width safety
	for _, w := range []int{40, 80, 100} {
		m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: 20})
		view := m.View()
		for i, ln := range strings.Split(view, "\n") {
			if ansi.StringWidth(ln) > w {
				t.Fatalf("w%d row %d overflowed: %q", w, i, ln)
			}
		}
	}
}
