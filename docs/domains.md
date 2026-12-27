# Follow a user journey

Start at the action you can reproduce. An interactive turn goes from a TUI message to
the app delegate, through the loop and back to the TUI. A headless question goes
straight to the provider without tool execution or session history.

| Journey | First place to look | Edge case to keep |
|---|---|---|
| Connect on Home | `internal/interface/tui/login_dialog.go` and `cmd/agent-harness/login_wizard.go` | An advertised model can fail to load. Check `local_reply_test.go` in the TUI package. |
| Start a conversation | `cmd/agent-harness/turn_profile.go` and `internal/agent/conversation/classify.go` | A standalone greeting uses a short prompt with the selected model. A compound work request keeps the normal tools and prompt. Check `turn_profile_test.go`. |
| Check or ask in a pipe | `internal/interface/cli/setup.go` and `ask.go` | Stdin can remain open after cancellation. Formatting alone is an empty reply. See `headless_test.go`. |
| Send a chat message | `cmd/agent-harness/agent_turn.go` and `internal/agent/prompt/` | Tool schemas count towards the token budget. See `prompt/tokens_test.go` and `loop/budget_test.go`. |
| Approve a tool | `internal/agent/loop/executor/executor_run.go` and `cmd/agent-harness/request_approval.go` | Two parallel reads share one dialog. See `parallel_approval_test.go`. |
| Recover from a long turn | `internal/agent/loop/compaction.go` and `record_compaction.go` | Retain tool outcomes across compaction. See `loop/record_compaction_test.go`. |
| Stop a turn | `internal/interface/tui/chat_update.go` and `internal/agent/loop/stream.go` | Late chunks must not enter the next turn. See `chat_cancel_leak_test.go`. |
| Resume or delete | `internal/core/state/` and `cmd/agent-harness/sessions_delegate.go` | Keep the active model when resuming and stay on Sessions after deleting. See `sessions_delegate_test.go`. |
| Inspect Logs | `internal/core/diag/` and `internal/interface/tui/logs.go` | Separate catalog discovery from replies. Preserve detail at narrow widths and empty filters. See `logs_features_test.go`. |
| Change Settings | `internal/core/config/` and `cmd/agent-harness/settings_commit.go` | Respect environment overrides when persisting unrelated changes. See `settings_commit_pin_test.go`. |

## Where changes belong

- Keep startup, dependency wiring and callbacks in `cmd/agent-harness`. Place reusable behavior with the domain that owns the decision.
- Keep prompt construction and estimates in `internal/agent/prompt`, enforcement and recovery in `loop`, and cost accounting in `usage`. Subagent definitions live in `internal/agent/subagents`.
- Use `internal/runtime` for provider protocols, tools and permission rules. The live shell executor lives in `runtime/tools/builtin/bash`.
- Put shared implementations in `internal/pkg`. Keep tests beside the implementation.
- Use `internal/testharness` for reusable fixtures and `e2e/behaviors` for cross-package contracts. Use [evals](../evals/README.md) to measure real models. Record the machine, prompt and outcome separately from harness failures.
- Keep automation in `scripts` and decision guides in `docs`. When a package moves, check the Makefile, test shards, mutation targets and fixture paths.

## Verify a change

```sh
go test ./internal/agent/... ./internal/interface/tui ./cmd/agent-harness ./e2e/...
sh scripts/verify/test-shards.sh coverage
go test -race ./...
```

For a UI change, try the same path at 112×29 and 65×20. Verify the visible key
hint, current focus, recovery action and final state. Use a disposable profile
when checking persisted settings or session deletion.
