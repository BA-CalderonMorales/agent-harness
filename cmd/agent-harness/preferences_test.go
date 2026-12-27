package main

import (
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config/secure"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"os"
	"testing"
)

func TestThemeSurvivesSettingsReload(t *testing.T) {
	t.Setenv("AGENT_HARNESS_CONFIG_HOME", t.TempDir())
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "local", Model: "chosen", Theme: "nord"}, "chosen")
	app.cwd = t.TempDir()
	app.commitConfigChange()
	loaded, err := config.NewLayeredLoader(app.cwd).Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Theme != "nord" {
		t.Fatalf("theme = %q, want nord", loaded.Theme)
	}
}

func TestTaglineSurvivesSettingsReload(t *testing.T) {
	t.Setenv("AGENT_HARNESS_CONFIG_HOME", t.TempDir())
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "local", Model: "chosen", Tagline: "Built for the long haul"}, "chosen")
	app.cwd = t.TempDir()
	app.commitConfigChange()
	loaded, err := config.NewLayeredLoader(app.cwd).Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Tagline != "Built for the long haul" {
		t.Fatalf("tagline = %q, want %q", loaded.Tagline, "Built for the long haul")
	}
}

func TestNewChatsKeepPreferredModelAfterVisitingHistory(t *testing.T) {
	for _, entry := range []string{"home", "sessions"} {
		t.Run(entry, func(t *testing.T) {
			app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "local", Model: "chosen"}, "historical")
			ui := tui.NewApp()
			if entry == "home" {
				(&tuiHomeDelegate{app: app, tuiApp: ui}).OnNewChat()
			} else {
				(&tuiSessionsDelegate{app: app, tuiApp: ui}).OnSessionNew()
			}
			if app.session.Model != "chosen" {
				t.Fatalf("new chat model = %q, want chosen", app.session.Model)
			}
		})
	}
}

func TestUnrelatedSettingsKeepPreferredModel(t *testing.T) {
	t.Setenv("AGENT_HARNESS_CONFIG_HOME", t.TempDir())
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "local", Model: "chosen", Theme: "nord"}, "historical")
	app.cwd = t.TempDir()
	app.commitConfigChange()
	loaded, err := config.NewLayeredLoader(app.cwd).Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Model != "chosen" {
		t.Fatalf("saved model = %q, want chosen", loaded.Model)
	}
}

func TestResumeKeepsPreferredModelAndHonorsPin(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		t.Run(map[bool]string{false: "history", true: "environment"}[pinned], func(t *testing.T) {
			app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "local", Model: "chosen", ModelPinned: pinned}, "historical")
			app.session.AddMessage(types.Message{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "hello"}}})
			if _, err := app.sessionManager.SaveCurrent(); err != nil {
				t.Fatal(err)
			}
			app.cwd, _ = os.Getwd()
			if err := app.initSession(); err != nil {
				t.Fatal(err)
			}
			if app.config.Model != "chosen" {
				t.Fatalf("default changed to %q", app.config.Model)
			}
			want := "historical"
			if pinned {
				want = "chosen"
			}
			if app.session.Model != want {
				t.Fatalf("resumed model = %q, want %q", app.session.Model, want)
			}
		})
	}
}

func TestCredentialsDoNotReplacePreferredModel(t *testing.T) {
	app := &App{config: &config.LayeredConfig{Model: "chosen"}}
	app.applySecureConfig(&secure.SecureConfig{Model: "stale-login-model"})
	if app.config.Model != "chosen" {
		t.Fatalf("model = %q, want chosen", app.config.Model)
	}
}

// An empty resumed session carries no conversation whose model to keep, so
// it follows the configured default. Before this, a session created before
// a boot-time model reset stayed on the stale model forever and the saved
// default never took effect until the user started another chat.
func TestResumeEmptySessionAdoptsConfiguredModel(t *testing.T) {
	app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "local", Model: "chosen"}, "stale")
	if _, err := app.sessionManager.SaveCurrent(); err != nil {
		t.Fatal(err)
	}
	app.cwd, _ = os.Getwd()
	if err := app.initSession(); err != nil {
		t.Fatal(err)
	}
	if app.session.Model != "chosen" {
		t.Fatalf("empty resumed session model = %q, want the configured %q", app.session.Model, "chosen")
	}
}

func TestManualResumeUsesSameModelPolicyAsBoot(t *testing.T) {
	for _, entry := range []string{"home", "sessions"} {
		for _, tc := range []struct {
			name          string
			pinned, empty bool
			want          string
		}{
			{"history", false, false, "historical"}, {"empty", false, true, "chosen"}, {"pinned", true, false, "chosen"},
		} {
			t.Run(entry+"/"+tc.name, func(t *testing.T) {
				app := newHandlerTestApp(t, &config.LayeredConfig{Provider: "local", Model: "chosen", ModelPinned: tc.pinned}, "historical")
				if !tc.empty {
					app.session.AddMessage(types.Message{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "hello"}}})
				}
				id := app.session.ID
				if _, err := app.sessionManager.SaveCurrent(); err != nil {
					t.Fatal(err)
				}
				if err := app.startFreshSession("chosen"); err != nil {
					t.Fatal(err)
				}
				ta := tui.NewApp()
				if entry == "home" {
					(&tuiHomeDelegate{app: app, tuiApp: ta}).OnLoadSession(id)
				} else {
					(&tuiSessionsDelegate{app: app, tuiApp: ta}).OnSessionSelect(id)
				}
				if app.session.ID != id || app.session.Model != tc.want || app.config.Model != "chosen" {
					t.Fatalf("got %q model %q, want %q model %q", app.session.ID, app.session.Model, id, tc.want)
				}
			})
		}
	}
}
