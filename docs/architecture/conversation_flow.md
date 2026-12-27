# Conversation flow

This page follows the current interactive and headless request paths. The
classification helper does not return canned answers or make the application
work offline.

## TUI conversation

1. Startup resolves provider, model, project, settings and session in
   `cmd/agent-harness`.
2. A submitted chat message reaches `turnProfile`. A standalone greeting
   gets a short prompt and no tools. Other messages, including a greeting
   followed by a request, use the normal prompt and enabled tools.
3. `internal/agent/conversation.ClassifyInput` classifies the text for that
   prompt choice. It does not own conversation history or execute turns.
4. The loop sends the selected model the prompt, history and tool descriptors.
   It streams text and tool calls. The executor applies tool validation and
   permission decisions. A tool result or error returns to the next loop turn.
5. The app displays events, records the conversation and persists session
   state. Provider or tool failures are surfaced as failures with recovery
   guidance. A listed local model has not yet proven that inference works.

The greeting shortcut still makes a provider request. The selected model can
fail to load, time out, or return no text. See
`cmd/agent-harness/turn_profile_test.go` and
`internal/interface/tui/local_reply_test.go`.

## Headless request

`agent-harness setup` checks provider configuration and local model
discovery. `setup --test` sends one short prompt only to a local provider and
requires an actual text reply. `agent-harness ask` sends one prompt directly
to the selected provider without the interactive tool loop or saved chat
history. Hosted setup checks do not send prompts. See
`internal/interface/cli/headless_test.go`.

## Classifier behavior

The classifier's precedence keeps work requests on the full path, even when
they start with conversational language.

| Example | Classification | TUI request |
|---|---|---|
| `Hello` | Greeting | Selected model, short prompt, no tools |
| `What can you do?` | Capability question | Normal prompt and tools |
| `How are you?` | Casual | Normal prompt and tools |
| `Hello, please fix names.py` | Task | Normal prompt and tools |
| `Thanks, now run the tests` | Task | Normal prompt and tools |

Classification does not decide whether a specific tool exists or is enabled.
Tool availability comes from the live registry and current mode.

## Related paths

- TUI turn profile: `cmd/agent-harness/turn_profile.go`
- Classifier: `internal/agent/conversation/classify.go`
- Live loop: `internal/agent/loop/`
- Tool execution: `internal/agent/loop/executor/`
- Headless CLI: `internal/interface/cli/`
- Journey map: `../domains.md`
