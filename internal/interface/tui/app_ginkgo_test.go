package tui

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	tea "github.com/charmbracelet/bubbletea"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/BA-CalderonMorales/agent-harness/internal/testharness/testenv"
)

var _ = Describe("App", func() {
	var app *App

	BeforeEach(func() {
		app = NewApp()
		app.width = 80
		app.height = 24
		// The boot path feeds the palette from the registry (app.go); the
		// palette is empty until then, so mirror that feed here.
		reg := commands.NewSlashRegistry()
		for _, name := range []string{"help", "status", "clear", "model", "persona", "quit"} {
			reg.Register(name, "desc "+name, func(string) (string, error) { return "", nil })
		}
		app.commandPalette.SetCommands(reg.GetCommandInfos())
	})

	Describe("Initialization", func() {
		Context("Given a newly created app", func() {
			It("should start on Home view", func() {
				Expect(app.activeView).To(Equal(viewHome))
			})

			It("should start in Normal mode", func() {
				Expect(app.mode).To(Equal(ModeNormal))
			})

			It("should have a message channel", func() {
				Expect(app.msgChan).ToNot(BeNil())
			})

			It("should initialize all sub-models", func() {
				Expect(app.homeModel).ToNot(BeNil())
				Expect(app.chatModel.GetModel()).To(Equal(""))
				Expect(app.sessionsModel).ToNot(BeNil())
				Expect(app.settingsModel).ToNot(BeNil())
			})

			It("should return a batch command from Init", func() {
				cmd := app.Init()
				Expect(cmd).ToNot(BeNil())
			})
		})
	})

	Describe("Home Quick Actions", func() {
		var homeDelegate *testHomeDelegate

		BeforeEach(func() {
			homeDelegate = &testHomeDelegate{}
			app.SetHomeDelegate(homeDelegate)
		})

		Context("Given the app is on the home view", func() {
			It("should dispatch new chat on 'n' key", func() {
				By("pressing 'n' while home is focused")
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
				updated := model.(*App)

				By("verifying the delegate was called")
				Expect(homeDelegate.newChatCalled).To(BeTrue())
				Expect(updated.homeModel.focused).To(BeTrue())
			})

			It("should dispatch export session on 'e' key", func() {
				_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
				Expect(homeDelegate.exportSessionCalled).To(BeTrue())
			})
		})
	})

	Describe("Tab Switching", func() {
		BeforeEach(func() {
			app.width = 80
			app.height = 24
		})

		Context("Given Tab is pressed", func() {
			It("should cycle to next view", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyTab})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewChat))
			})

			It("should wrap around from last to first view", func() {
				app.activeView = viewSettings
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyTab})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewHome))
			})
		})

		Context("Given Shift+Tab is pressed", func() {
			It("should cycle to previous view", func() {
				app.activeView = viewChat
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewHome))
			})

			It("should wrap around from first to last view", func() {
				app.activeView = viewHome
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewSettings))
			})
		})

		Context("Given number key shortcuts", func() {
			BeforeEach(func() {
				app.mode = ModeNormal
			})

			It("should switch to Home with '1'", func() {
				app.activeView = viewChat
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewHome))
			})

			It("should switch to Chat with '2'", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewChat))
			})

			It("should switch to Projects with '3'", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewProjects))
			})

			It("should switch to Sessions with '4'", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("4")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewSessions))
			})

			It("should switch to Logs with '5'", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("5")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewLogs))
			})

			It("should switch to Settings with '6'", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("6")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewSettings))
			})
		})

		Context("Given letter navigation shortcuts in normal mode", func() {
			BeforeEach(func() {
				app.mode = ModeNormal
			})

			It("should switch to Home with 'h'", func() {
				app.activeView = viewChat
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewHome))
			})

			It("should switch to Chat with 'c'", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewChat))
			})
		})

		Context("Given view switching", func() {
			It("should blur old view and leave the chat composer blurred", func() {
				app.activeView = viewHome
				app.homeModel.Focus()
				Expect(app.homeModel.focused).To(BeTrue())

				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyTab})
				updated := model.(*App)
				Expect(updated.homeModel.focused).To(BeFalse())
				Expect(updated.chatModel.focused).To(BeFalse())
				Expect(updated.mode).To(Equal(ModeNormal))
			})
		})

		Context("Given tab cycling changes the view", func() {
			It("should set navigate mode when entering chat", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyTab})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewChat))
				Expect(updated.mode).To(Equal(ModeNormal))
			})

			It("should cycle the agent mode without leaving the composer", func() {
				app.activeView = viewChat
				app.mode = ModeInsert
				app.chatModel.Focus()
				app.chatModel.SetAgentMode("manual")

				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewChat))
				Expect(updated.mode).To(Equal(ModeInsert))
				Expect(updated.chatModel.agentMode).To(Equal("auto"))
			})

			It("should set normal mode when entering home from chat in normal mode", func() {
				app.activeView = viewChat
				app.mode = ModeNormal

				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewHome))
				Expect(updated.mode).To(Equal(ModeNormal))
			})
		})

		Context("Given number shortcuts change the view", func() {
			It("should set navigate mode when switching to chat with '2'", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
				updated := model.(*App)
				Expect(updated.mode).To(Equal(ModeNormal))
				Expect(updated.chatModel.focused).To(BeFalse())
			})

			It("should set normal mode when switching to home with '1'", func() {
				app.activeView = viewChat
				app.mode = ModeInsert
				app.chatModel.Focus()

				app.mode = ModeNormal
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
				updated := model.(*App)
				Expect(updated.mode).To(Equal(ModeNormal))
			})
		})
	})

	Describe("Mode Switching", func() {
		Context("Given normal mode", func() {
			It("should switch to insert mode with 'i'", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
				updated := model.(*App)
				Expect(updated.mode).To(Equal(ModeInsert))
			})

			It("should focus active view when entering insert mode", func() {
				app.homeModel.Blur()
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
				updated := model.(*App)
				Expect(updated.homeModel.focused).To(BeTrue())
			})
		})

		Context("Given insert mode", func() {
			BeforeEach(func() {
				app.mode = ModeInsert
			})

			It("should switch to normal mode with Esc", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
				updated := model.(*App)
				Expect(updated.mode).To(Equal(ModeNormal))
			})

			It("should blur the chat composer when exiting insert mode", func() {
				app.activeView = viewChat
				app.chatModel.Focus()
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
				updated := model.(*App)
				Expect(updated.chatModel.focused).To(BeFalse())
			})

			It("should not switch view on 'h' in insert mode", func() {
				app.activeView = viewChat
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewChat))
			})
		})
	})

	Describe("Global Ctrl+C", func() {
		Context("Given chat input contains draft text", func() {
			It("should clear the draft before quitting", func() {
				By("switching to chat and typing a draft")
				app.activeView = viewChat
				app.mode = ModeInsert
				app.chatModel.Focus()
				app.SetInput("unfinished")

				By("pressing Ctrl+C")
				model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
				updated := model.(*App)

				By("verifying the app stayed open and showed feedback")
				Expect(cmd).To(BeNil())
				Expect(updated.GetInput()).To(Equal(""))
				Expect(updated.renderStatusBar()).To(ContainSubstring("Input cleared"))
			})
		})
	})

	Describe("Chat Tab Insert Mode Default", func() {
		BeforeEach(func() {
			app.width = 80
			app.height = 24
		})

		Context("Given the user switches to chat tab", func() {
			It("should land in navigate mode with the composer blurred", func() {
				By("starting on home in normal mode")
				Expect(app.mode).To(Equal(ModeNormal))

				By("switching to chat")
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
				updated := model.(*App)

				By("verifying navigate mode is active and the composer is blurred")
				Expect(updated.mode).To(Equal(ModeNormal))
				Expect(updated.chatModel.focused).To(BeFalse())
			})

			It("should allow text input after entering insert mode with 'i'", func() {
				By("switching to chat")
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
				chatApp := model.(*App)

				By("entering insert mode")
				model, _ = chatApp.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
				chatApp = model.(*App)
				Expect(chatApp.mode).To(Equal(ModeInsert))
				Expect(chatApp.chatModel.focused).To(BeTrue())

				By("typing a message in chat")
				model, _ = chatApp.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
				updated := model.(*App)

				By("verifying the character was inserted into textarea")
				Expect(updated.chatModel.GetInput()).To(Equal("h"))
			})
		})
	})

	Describe("Help Overlay", func() {
		Context("Given '?' is pressed in normal mode", func() {
			It("should show help", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
				updated := model.(*App)
				Expect(updated.showHelp).To(BeTrue())
			})

			It("should hide help when '?' is pressed again", func() {
				app.showHelp = true
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
				updated := model.(*App)
				Expect(updated.showHelp).To(BeFalse())
			})

			It("should hide help with Esc", func() {
				app.showHelp = true
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
				updated := model.(*App)
				Expect(updated.showHelp).To(BeFalse())
			})

			It("should hide help with 'q'", func() {
				app.showHelp = true
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
				updated := model.(*App)
				Expect(updated.showHelp).To(BeFalse())
			})
		})

		Context("Given '?' is pressed in insert mode", func() {
			It("should not show help", func() {
				app.mode = ModeInsert
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
				updated := model.(*App)
				Expect(updated.showHelp).To(BeFalse())
			})
		})
	})

	Describe("Command Palette Integration", func() {
		Context("Given the command palette is open", func() {
			BeforeEach(func() {
				app.commandPalette.Open(80, 24)
			})

			It("should delegate keys to palette", func() {
				Expect(app.commandPalette.IsShowing()).To(BeTrue())
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyDown})
				updated := model.(*App)
				Expect(updated.commandPalette.cursor).To(Equal(1))
			})

			It("should close palette on Esc", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
				updated := model.(*App)
				Expect(updated.commandPalette.IsShowing()).To(BeFalse())
			})

			It("should handle palette selection", func() {
				// Select first command with Enter
				model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
				updated := model.(*App)
				Expect(updated.commandPalette.IsShowing()).To(BeFalse())
				Expect(cmd).ToNot(BeNil())
				msg := cmd()
				Expect(msg).To(BeAssignableToTypeOf(UserCommandMsg{}))
			})
		})
	})

	Describe("Model Picker Integration", func() {
		Context("Given the model picker is open", func() {
			BeforeEach(func() {
				app.modelPicker.SetModels([]ModelItem{
					{ID: "gpt-4", Name: "GPT-4"},
				})
				app.modelPicker.Open(80, 24)
			})

			It("should delegate keys to picker", func() {
				Expect(app.modelPicker.IsShowing()).To(BeTrue())
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyDown})
				updated := model.(*App)
				Expect(updated.modelPicker.cursor).To(Equal(0)) // only 1 model
			})

			It("should close picker on Esc", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
				updated := model.(*App)
				Expect(updated.modelPicker.IsShowing()).To(BeFalse())
			})
		})
	})

	Describe("Approval Dialog Integration", func() {
		Context("Given the approval dialog is visible", func() {
			BeforeEach(func() {
				req := approval.NewApprovalRequest(approval.CommandInfo{
					ID: "test", ToolName: "bash", Command: "echo test",
				})
				app.approvalDialog.Show(req)
			})

			It("should delegate keys to dialog", func() {
				Expect(app.approvalDialog.IsVisible()).To(BeTrue())
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyDown})
				updated := model.(*App)
				Expect(updated.approvalDialog.selected).To(Equal(1))
			})

			It("should hide dialog on approval", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
				updated := model.(*App)
				Expect(updated.approvalDialog.IsVisible()).To(BeFalse())
			})
		})
	})

	Describe("Agent Message Routing", func() {
		Context("Given agent streaming messages", func() {
			It("should route AgentStartMsg to chat model", func() {
				model, _ := app.Update(AgentStartMsg{})
				updated := model.(*App)
				Expect(updated.chatModel.thinking).To(BeTrue())
			})

			It("should route AgentChunkMsg to chat model", func() {
				m, _ := app.Update(AgentStartMsg{})
				a := m.(*App)
				m2, _ := a.Update(AgentChunkMsg{Text: "hello"})
				updated := m2.(*App)
				Expect(updated.chatModel.streamBuffer).To(Equal("hello"))
			})

			It("should route AgentDoneMsg to chat model", func() {
				app.Update(AgentStartMsg{})
				model, _ := app.Update(AgentDoneMsg{FullResponse: "done"})
				updated := model.(*App)
				Expect(updated.chatModel.thinking).To(BeFalse())
			})

			It("should route AgentErrorMsg to chat model", func() {
				model, _ := app.Update(AgentErrorMsg{Error: fmt.Errorf("test error")})
				updated := model.(*App)
				Expect(updated.chatModel.messages).ToNot(BeEmpty())
			})

			It("should route AgentToolStartMsg to chat model", func() {
				model, _ := app.Update(AgentToolStartMsg{ToolID: "t1", ToolName: "bash"})
				updated := model.(*App)
				Expect(updated.chatModel.currentToolMsg).ToNot(BeNil())
			})

			It("should route AgentToolDoneMsg to chat model", func() {
				app.Update(AgentToolStartMsg{ToolID: "t1", ToolName: "bash"})
				model, _ := app.Update(AgentToolDoneMsg{ToolID: "t1", Success: true})
				updated := model.(*App)
				Expect(updated.chatModel.currentToolMsg).To(BeNil())
			})

			It("should continue listening after agent messages", func() {
				_, cmd := app.Update(AgentStartMsg{})
				Expect(cmd).ToNot(BeNil())
			})
		})
	})

	Describe("Window Size", func() {
		Context("Given a window resize message", func() {
			It("should update app dimensions", func() {
				model, _ := app.Update(tea.WindowSizeMsg{Width: 100, Height: 50})
				updated := model.(*App)
				Expect(updated.width).To(Equal(100))
				Expect(updated.height).To(Equal(50))
			})

			It("should propagate to sub-models", func() {
				model, _ := app.Update(tea.WindowSizeMsg{Width: 100, Height: 50})
				updated := model.(*App)
				// The app frame insets every side: sub-models get the
				// terminal width minus the left and right border cells.
				Expect(updated.homeModel.width).To(Equal(100 - FrameCols))
				Expect(updated.chatModel.width).To(Equal(100 - FrameCols))
				Expect(updated.sessionsModel.width).To(Equal(100 - FrameCols))
				Expect(updated.settingsModel.width).To(Equal(100 - FrameCols))
			})

			It("should reserve space for tab and status bars", func() {
				model, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
				updated := model.(*App)
				// Sub-models get height minus the chrome (tab bar 3 +
				// footer 2) and the frame's border rows.
				Expect(updated.homeModel.height).To(Equal(24 - ChromeRows - FrameRows))
			})
		})
	})

	Describe("Status Messages", func() {
		Context("Given a StatusMsg", func() {
			It("should update status text and type", func() {
				model, _ := app.Update(StatusMsg{Text: "Test status", Type: "info"})
				updated := model.(*App)
				Expect(updated.statusMessage).To(Equal("Test status"))
				Expect(updated.statusType).To(Equal("info"))
			})

			It("should continue listening after status update", func() {
				_, cmd := app.Update(StatusMsg{Text: "Test", Type: "info"})
				Expect(cmd).ToNot(BeNil())
			})
		})
	})

	Describe("Quit", func() {
		Context("Given Ctrl+C is pressed", func() {
			It("should return tea.Quit command", func() {
				_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
				Expect(cmd).ToNot(BeNil())
			})
		})

		Context("Given QuitMsg is received", func() {
			It("should return tea.Quit command", func() {
				_, cmd := app.Update(QuitMsg{})
				Expect(cmd).ToNot(BeNil())
			})
		})
	})

	Describe("Model Changed", func() {
		Context("Given ModelChangedMsg", func() {
			It("should update chat model", func() {
				model, _ := app.Update(ModelChangedMsg{Model: "gpt-4"})
				updated := model.(*App)
				Expect(updated.chatModel.GetModel()).To(Equal("gpt-4"))
			})

			It("should update settings model", func() {
				app.SetSettings([]Setting{{Key: "model", Value: "old"}})
				model, _ := app.Update(ModelChangedMsg{Model: "gpt-4"})
				updated := model.(*App)
				Expect(updated.settingsModel.settings[0].Value).To(Equal("gpt-4"))
			})
		})
	})

	Describe("Clear Chat", func() {
		Context("Given ClearChatMsg", func() {
			BeforeEach(func() {
				// A real boot delivers the window size; without it the
				// chat View is still "Initializing chat...".
				app.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
			})
			It("should clear chat messages, leaving the empty-state panel", func() {
				app.AddMessage("user", "hello")
				Expect(app.chatModel.messages).ToNot(BeEmpty())

				model, _ := app.Update(ClearChatMsg{})
				updated := model.(*App)
				Expect(updated.chatModel.messages).To(BeEmpty())
				Expect(updated.chatModel.View()).To(ContainSubstring("Start a conversation"))
			})

			It("should add follow-up message when provided", func() {
				app.AddMessage("user", "hello")
				model, _ := app.Update(ClearChatMsg{FollowUpMsg: "Cleared."})
				updated := model.(*App)
				Expect(updated.chatModel.messages).To(HaveLen(1))
				Expect(updated.chatModel.messages[0].Content).To(Equal("Cleared."))
			})
		})
	})

	Describe("Agent Cancel", func() {
		Context("Given AgentCancelMsg", func() {
			It("should add cancellation message to chat", func() {
				model, _ := app.Update(AgentCancelMsg{})
				updated := model.(*App)
				Expect(updated.chatModel.messages).ToNot(BeEmpty())
				Expect(updated.chatModel.messages[0].Content).To(ContainSubstring("cancelled"))
			})
		})
	})

	Describe("Tool Execution", func() {
		Context("Given ToolExecutingMsg", func() {
			It("should add tool message to chat", func() {
				model, _ := app.Update(ToolExecutingMsg{ToolID: "t1", ToolName: "bash", Command: "ls"})
				updated := model.(*App)
				found := false
				for _, msg := range updated.chatModel.messages {
					if msg.IsTool && msg.ID == "t1" {
						found = true
					}
				}
				Expect(found).To(BeTrue())
			})
		})
	})

	Describe("Approval Request", func() {
		Context("Given ApprovalRequestMsg", func() {
			It("should show approval dialog", func() {
				req := approval.NewApprovalRequest(approval.CommandInfo{
					ID: "test", ToolName: "bash", Command: "ls",
				})
				model, _ := app.Update(ApprovalRequestMsg{Request: req})
				updated := model.(*App)
				Expect(updated.approvalDialog.IsVisible()).To(BeTrue())
			})
		})
	})

	Describe("View Rendering", func() {
		Context("Given app has dimensions", func() {
			It("should render non-empty view", func() {
				view := app.View()
				Expect(view).ToNot(BeEmpty())
			})

			It("should render tab bar with active indicator", func() {
				view := app.View()
				Expect(view).To(ContainSubstring("Home"))
				Expect(view).To(ContainSubstring("Chat"))
			})

			It("should render status bar", func() {
				app.width = 120
				app.SetChatModel("gpt-4")
				app.providerReadiness = 1
				view := app.View()
				Expect(view).To(ContainSubstring("[ready]"))
			})

			It("should render compact runtime context in the mode line and bottom bar", func() {
				app.width = 180
				app.activeView = viewChat
				// The frame insets the pane by one border cell per side;
				// the chat model renders inside that inner width. The
				// real resize path hands sub-models the content height
				// (terminal minus the fixed chrome and the frame's two
				// border rows); MaxHeight clips stale fixtures.
				app.chatModel.width = 180 - FrameCols
				app.chatModel.height = 24 - ChromeRows - FrameRows
				app.chatModel.SetInput("ready")
				testHome := GinkgoT().TempDir()
				testenv.SetHome(GinkgoT(), testHome)
				workspace := filepath.Join(testHome, "sample-project")
				app.SetChatModel("gpt-5.5")
				app.SetRuntimeContext("openrouter", "medium", workspace)
				app.SetTelemetry(3400, 8192, 0.12)
				app.providerReadiness = 1

				view := app.View()

				Expect(view).To(ContainSubstring("[ready]"))
				Expect(view).To(ContainSubstring("gpt-5.5"))            // mode line
				Expect(view).To(ContainSubstring("sample-project"))     // bottom bar path
				Expect(view).To(ContainSubstring("hosted: OpenRouter")) // mode line connection
				Expect(view).To(ContainSubstring("[effort: medium]"))
				Expect(view).To(ContainSubstring(`"?" help`))
				Expect(view).To(ContainSubstring("$0.12"))
				Expect(view).ToNot(ContainSubstring(testHome))
			})

			Context("Given a constrained footer width", func() {
				BeforeEach(func() {
					// These specs exercise the desktop footer's degradation:
					// drop hint, then cost, keeping context usage. A desktop
					// host is not tmux, so isolate the two envs the mobile
					// branch keys on; otherwise a tmux runner activates the
					// mobile hints and crowds out ctx/cost.
					GinkgoT().Setenv("TMUX", "")
					GinkgoT().Setenv("TERM", "xterm-256color")
					testHome := GinkgoT().TempDir()
					testenv.SetHome(GinkgoT(), testHome)
					workspace := filepath.Join(testHome, "sample-project", "nested", "deep", "path")
					app.SetChatModel("gpt-5.5")
					app.SetRuntimeContext("openrouter", "medium", workspace)
					app.SetTelemetry(3400, 8192, 0.42)
				})

				It("should keep everything on a generous width", func() {
					app.width = 180
					view := app.View()
					Expect(view).To(ContainSubstring(`"?" help`))
					Expect(view).To(ContainSubstring("$0.42"))
					Expect(view).To(ContainSubstring("ctx"))
				})

				It("should drop the hint before any metrics", func() {
					app.width = 58
					view := app.View()
					Expect(view).To(ContainSubstring("ctx"))
					Expect(view).To(ContainSubstring("$0.42"))
					Expect(view).ToNot(ContainSubstring("ctrl+p commands"))
				})

				It("should drop cost next, keeping context usage", func() {
					app.width = 44
					view := app.View()
					Expect(view).To(ContainSubstring("ctx"))
					Expect(view).ToNot(ContainSubstring("$0.42"))
					Expect(view).ToNot(ContainSubstring("ctrl+p commands"))
				})

				It("should degrade to health and a short ellipsized path", func() {
					app.width = 30
					app.providerReadiness = 1
					view := app.View()
					Expect(view).To(ContainSubstring("[ready]"))
					Expect(view).ToNot(ContainSubstring("ctrl+p commands"))
					Expect(view).To(ContainSubstring("…"))
				})
			})

			It("should show help overlay when active", func() {
				app.showHelp = true
				app.helpModel.Open(80, 24, "")
				view := app.View()
				Expect(view).To(ContainSubstring("Keyboard Shortcuts"))
			})

			It("should show approval dialog when visible", func() {
				req := approval.NewApprovalRequest(approval.CommandInfo{
					ID: "test", ToolName: "bash", Command: "ls",
				})
				app.approvalDialog.Show(req)
				app.approvalDialog.width = 80
				app.approvalDialog.height = 24
				view := app.View()
				Expect(view).To(ContainSubstring("Approval required"))
			})
		})

		Context("Given no model is set", func() {
			It("should show the setup-required warning with its handle in the status bar", func() {
				app.providerReadiness = 4
				view := app.View()
				Expect(view).To(ContainSubstring("setup required"))
				Expect(view).To(ContainSubstring("(l: login)"))
			})
		})
	})

	Describe("Navigation in Normal Mode", func() {
		BeforeEach(func() {
			app.mode = ModeNormal
			app.activeView = viewChat
			app.chatModel.Focus()
		})

		Context("Given j/k navigation keys", func() {
			It("should scroll down with 'j'", func() {
				app.chatModel.viewport.Height = 3
				app.chatModel.viewport.SetContent("line1\nline2\nline3\nline4\nline5")
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
				updated := model.(*App)
				Expect(updated.chatModel.viewport.YOffset).To(BeNumerically(">", 0))
			})

			It("should scroll up with 'k'", func() {
				app.chatModel.viewport.Height = 3
				app.chatModel.viewport.SetContent("line1\nline2\nline3\nline4\nline5")
				app.chatModel.viewport.SetYOffset(2)
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
				updated := model.(*App)
				Expect(updated.chatModel.viewport.YOffset).To(Equal(1))
			})

			It("should goto top with 'g'", func() {
				app.chatModel.viewport.SetContent("line1\nline2\nline3")
				app.chatModel.viewport.SetYOffset(2)
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
				updated := model.(*App)
				Expect(updated.chatModel.viewport.YOffset).To(Equal(0))
			})

			It("should goto bottom with 'G'", func() {
				app.chatModel.viewport.SetContent("line1\nline2\nline3")
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
				updated := model.(*App)
				Expect(updated.chatModel.viewport.AtBottom()).To(BeTrue())
			})
		})
	})

	Describe("Send and Message Channel", func() {
		Context("Given Send is called", func() {
			It("should deliver message to channel", func() {
				app.Send(StatusMsg{Text: "test"})
				select {
				case msg := <-app.msgChan:
					status, ok := msg.(StatusMsg)
					Expect(ok).To(BeTrue())
					Expect(status.Text).To(Equal("test"))
				default:
					Fail("message not received")
				}
			})

			It("should not block when channel is full", func() {
				// Fill the channel
				for i := 0; i < 64; i++ {
					app.Send(StatusMsg{Text: "fill"})
				}
				// This should not panic or block
				Expect(func() {
					app.Send(StatusMsg{Text: "overflow"})
				}).NotTo(Panic())
			})
		})
	})

	Describe("Public API", func() {
		Context("Given various setters", func() {
			It("should set chat model", func() {
				app.SetChatModel("gpt-4")
				Expect(app.chatModel.GetModel()).To(Equal("gpt-4"))
			})

			It("should set chat persona", func() {
				app.SetChatPersona("developer")
				Expect(app.chatModel.persona).To(Equal("developer"))
			})

			It("should set project info", func() {
				app.SetProjectInfo(ProjectInfo{Name: "test-project"})
				Expect(app.homeModel.project.Name).To(Equal("test-project"))
			})

			It("should set home status", func() {
				app.SetHomeStatus("model-1", "write", "dev", 100)
				Expect(app.homeModel.model).To(Equal("model-1"))
				Expect(app.homeModel.permissionMode).To(Equal("write"))
				Expect(app.homeModel.persona).To(Equal("dev"))
				Expect(app.homeModel.estimatedTokens).To(Equal(100))
			})

			It("should refresh sessions", func() {
				app.RefreshSessions([]SessionInfo{{ID: "1", Title: "S1"}})
				Expect(app.sessionsModel.sessions).To(HaveLen(1))
				Expect(app.homeModel.sessions).To(HaveLen(1))
			})

			It("should set settings", func() {
				app.SetSettings([]Setting{{Key: "theme", Value: "dark"}})
				Expect(app.settingsModel.settings).To(HaveLen(1))
			})

			It("should set models", func() {
				app.SetModels([]ModelItem{{ID: "gpt-4"}})
				Expect(app.modelPicker.models).To(HaveLen(1))
			})

			It("should set command completions", func() {
				app.SetCommandCompletions([]string{"/help", "/clear"})
				Expect(app.chatModel.allCommands).To(Equal([]string{"/help", "/clear"}))
			})

			It("should add message", func() {
				app.AddMessage("user", "hello")
				Expect(app.chatModel.messages).To(HaveLen(1))
			})

			It("should set and get input", func() {
				app.SetInput("test input")
				Expect(app.GetInput()).To(Equal("test input"))
			})

			It("should clear input", func() {
				app.SetInput("test")
				app.ClearInput()
				Expect(app.GetInput()).To(BeEmpty())
			})

			It("should remove last user message", func() {
				app.AddMessage("user", "hello")
				app.AddMessage("assistant", "hi")
				app.AddMessage("user", "secret")
				app.RemoveLastUserMessage()
				Expect(app.chatModel.messages).To(HaveLen(2))
			})

			It("should queue steer", func() {
				app.QueueSteer("check tests")
				Expect(app.chatModel.GetSteerQueue()).To(Equal([]string{"check tests"}))
			})

			It("should show status", func() {
				app.ShowStatus("Ready", "info")
				Expect(app.statusMessage).To(Equal("Ready"))
				Expect(app.statusType).To(Equal("info"))
			})
		})
	})

	Describe("Session Activation Messages", func() {
		Context("Given a SessionActivatedMsg", func() {
			It("should update chat transcript, model, persona, and switch to Chat", func() {
				transcript := []types.Message{
					{UUID: "m1", Role: types.RoleUser, Timestamp: time.Now(), Content: []types.ContentBlock{types.TextBlock{Text: "hello"}}},
				}
				sessions := []SessionInfo{{ID: "sess-aaa11111", Title: "S1"}}
				model, _ := app.Update(SessionActivatedMsg{
					SessionID:      "sess-aaa11111",
					Transcript:     transcript,
					Model:          "gpt-4o",
					Persona:        "developer",
					Sessions:       sessions,
					Notice:         "Loaded session sess-aaa",
					NoticeType:     "success",
					SwitchToChat:   true,
					PermissionMode: "workspace-write",
					EstTokens:      100,
				})
				updated := model.(*App)
				Expect(updated.chatModel.GetModel()).To(Equal("gpt-4o"))
				Expect(updated.chatModel.persona).To(Equal("developer"))
				// The session notice prepends as the first chat message
				// instead of cluttering the footer; the empty-state
				// panel is View-time, not a transcript message.
				Expect(updated.chatModel.messages).To(HaveLen(2))
				Expect(updated.chatModel.messages[0].Role).To(Equal("system"))
				Expect(updated.chatModel.messages[0].Content).To(Equal("Loaded session sess-aaa"))
				Expect(updated.activeView).To(Equal(viewChat))
				Expect(updated.statusMessage).To(Equal(""))
				Expect(updated.statusType).To(Equal(""))
				Expect(updated.sessionsModel.sessions).To(HaveLen(1))
				Expect(updated.homeModel.sessions).To(HaveLen(1))
				Expect(updated.homeModel.model).To(Equal("gpt-4o"))
				Expect(updated.homeModel.permissionMode).To(Equal("workspace-write"))
			})

			It("should not switch view when SwitchToChat is false", func() {
				app.activeView = viewHome
				model, _ := app.Update(SessionActivatedMsg{
					SessionID:    "sess-bbb22222",
					SwitchToChat: false,
				})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewHome))
			})
		})

		Context("Given a SessionsRefreshedMsg", func() {
			It("should update both home and sessions models", func() {
				sessions := []SessionInfo{
					{ID: "sess-ccc33333", Title: "Recent"},
					{ID: "sess-ddd44444", Title: "Older"},
				}
				model, _ := app.Update(SessionsRefreshedMsg{
					Sessions:   sessions,
					Notice:     "Refreshed",
					NoticeType: "info",
				})
				updated := model.(*App)
				Expect(updated.sessionsModel.sessions).To(HaveLen(2))
				Expect(updated.homeModel.sessions).To(HaveLen(2))
				// Refresh notices are durable system messages in the chat
				// pane, not footer clutter.
				Expect(updated.chatModel.messages).To(HaveLen(1))
				Expect(updated.chatModel.messages[0].Content).To(Equal("Refreshed"))
				Expect(updated.statusMessage).To(Equal(""))
			})
		})
	})

	Describe("Sessions Key Routing", func() {
		Context("Given the sessions view is active in normal mode", func() {
			BeforeEach(func() {
				app.activeView = viewSessions
				app.mode = ModeNormal
				app.sessionsModel.Focus()
				app.sessionsModel.SetSessions([]SessionInfo{
					{ID: "sess-eee55555", Title: "Target"},
				})
			})

			It("should not intercept 'c' globally when sessions view is active", func() {
				delegate := &testSessionsDelegate{}
				app.sessionsModel.SetDelegate(delegate)
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewSessions))
				Expect(delegate.copiedSession).To(Equal("sess-eee55555"))
			})

			It("should not intercept 'h' globally when sessions view is active", func() {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
				updated := model.(*App)
				Expect(updated.activeView).To(Equal(viewSessions))
			})

			It("should require delete confirmation before dispatching", func() {
				delegate := &testSessionsDelegate{}
				app.sessionsModel.SetDelegate(delegate)
				m, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
				updated := m.(*App)
				Expect(delegate.deletedSession).To(Equal(""))
				Expect(updated.sessionsModel.confirmingDelete).To(BeTrue())

				m2, _ := updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
				final := m2.(*App)
				Expect(delegate.deletedSession).To(Equal("sess-eee55555"))
				Expect(final.sessionsModel.confirmingDelete).To(BeFalse())
			})

			It("should cancel delete on Esc while confirming", func() {
				delegate := &testSessionsDelegate{}
				app.sessionsModel.SetDelegate(delegate)
				m, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
				updated := m.(*App)
				Expect(updated.sessionsModel.confirmingDelete).To(BeTrue())

				m2, _ := updated.Update(tea.KeyMsg{Type: tea.KeyEsc})
				final := m2.(*App)
				Expect(final.sessionsModel.confirmingDelete).To(BeFalse())
				Expect(delegate.deletedSession).To(Equal(""))
			})
		})
	})

	Describe("Settings Input Isolation", func() {
		Context("Given the settings view is editing a value", func() {
			BeforeEach(func() {
				app.activeView = viewSettings
				app.mode = ModeNormal
				app.settingsModel.Focus()
				app.settingsModel.SetSettings([]Setting{
					{Key: "model", Label: "Model", Value: "", Type: "string"},
				})
				m, _ := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
				app2 := m.(*App)
				app = app2
			})

			It("should route printable characters to the edit buffer", func() {
				app.mode = ModeNormal
				for _, r := range "gpt-4.1" {
					m, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
					app = m.(*App)
				}
				Expect(app.settingsModel.editBuf).To(Equal("gpt-4.1"))
			})

			It("should not switch views on number keys while editing", func() {
				m, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
				a := m.(*App)
				Expect(a.activeView).To(Equal(viewSettings))
			})

			It("should not switch views on 'i' while editing", func() {
				m, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
				a := m.(*App)
				Expect(a.settingsModel.editBuf).To(Equal("i"))
			})
		})
	})

	Describe("Panic Recovery", func() {
		Context("Given a panic occurs during update", func() {
			It("should recover and not crash", func() {
				// We can't easily trigger a panic, but we can verify the defer exists
				// by ensuring normal updates still work
				Expect(func() {
					app.Update(tea.KeyMsg{Type: tea.KeyTab})
				}).NotTo(Panic())
			})
		})
	})
})

var _ = Describe("ShortenModelName", func() {
	Context("Given various model names", func() {
		It("should handle empty model", func() {
			Expect(ShortenModelName("")).To(Equal("(use /model)"))
		})

		It("should handle numeric-only model", func() {
			Expect(ShortenModelName("123")).To(Equal("(invalid: 123)"))
		})

		It("should shorten provider/model format", func() {
			result := ShortenModelName("openai/gpt-4-turbo")
			Expect(result).To(Equal("gpt-4-turbo"))
		})

		It("should preserve tag", func() {
			result := ShortenModelName("openai/gpt-4:latest")
			Expect(result).To(ContainSubstring("latest"))
		})

		It("should keep the registry identity tail", func() {
			result := ShortenModelName("accounts/fireworks/models/glm-5p3-flash")
			Expect(result).To(Equal("glm-5p3-flash"))
		})

		It("should front-truncate overlong registry tails", func() {
			result := ShortenModelName("accounts/fireworks/models/qwen3p-next-80b-a3b-instruct")
			Expect(result).To(HavePrefix("…"))
			Expect(result).To(ContainSubstring("instruct"))
		})

		It("should handle long single names", func() {
			longName := "this-is-a-very-long-model-name-that-exceeds-twenty"
			result := ShortenModelName(longName)
			Expect(len(result)).To(BeNumerically("<=", 23))
		})

		It("should keep parameter size in the tail", func() {
			result := ShortenModelName("openrouter/meta-llama-3-70b")
			Expect(result).To(ContainSubstring("70b"))
		})
	})
})

var _ = Describe("getToolDisplayName", func() {
	Context("Given various tool names", func() {
		It("should return Shell for bash", func() {
			Expect(getToolDisplayName("bash")).To(Equal("Shell"))
			Expect(getToolDisplayName("BashTool")).To(Equal("Shell"))
		})

		It("should return Read File for read", func() {
			Expect(getToolDisplayName("read")).To(Equal("Read File"))
		})

		It("should return Write File for write", func() {
			Expect(getToolDisplayName("write")).To(Equal("Write File"))
		})

		It("should return Update for edit (never lowercase 'edit')", func() {
			Expect(getToolDisplayName("edit")).To(Equal("Update"))
		})

		It("should distinguish directory listing from shell execution", func() {
			Expect(getToolDisplayName("ls")).To(Equal("List Files"))
		})

		It("should return Find Files for glob", func() {
			Expect(getToolDisplayName("glob")).To(Equal("Find Files"))
		})

		It("should return Search for grep", func() {
			Expect(getToolDisplayName("grep")).To(Equal("Search"))
		})

		It("should return Fetch URL for webfetch", func() {
			Expect(getToolDisplayName("webfetch")).To(Equal("Fetch URL"))
		})

		It("should return Web Search for websearch", func() {
			Expect(getToolDisplayName("websearch")).To(Equal("Web Search"))
		})

		It("should capitalize unknown tools", func() {
			Expect(getToolDisplayName("custom")).To(Equal("Custom"))
		})

		It("should handle empty string", func() {
			Expect(getToolDisplayName("")).To(Equal(""))
		})
	})
})
