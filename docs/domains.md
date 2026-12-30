# Follow a user journey

Start at the action you want to trace. Every domain keeps one concept per file
inside clear subdirectories under `src/`, with deterministic tests alongside
each domain under `tests/`.

| Journey | First place to look | Tests |
|---|---|---|
| Boot & CLI dispatch | `src/app/main.blood`, `src/cli/structs/args.blood`, `src/cli/logic/dispatch.blood` | `src/cli/tests/cli_tests.blood` |
| Diagnostic (`ReadOnlyHost`) | `src/cli/logic/diagnose.blood`, `src/hardware/logic/profile.blood` | `src/hardware/tests/hardware_tests.blood` |
| Headless `ask` / `run` / `setup` | `src/cli/logic/ask.blood`, `run.blood`, `setup.blood` | `src/cli/tests/cli_tests.blood` |
| Settings persistence | `src/config/logic/loader.blood`, `save.blood`, `src/cli/logic/settings.blood` | `src/config/tests/config_tests.blood`, `src/cli/tests/settings_tests.blood` |
| Home dashboard | `src/tui/home/home_view.blood`, `src/hardware/logic/recommend.blood` | `src/tui/tests/tabs_ux_tests.blood` |
| Chat composer, `@file`, steering | `src/tui/editor/editor_ops.blood`, `file_mentions.blood`, `src/tui/shell/steer.blood` | `src/tui/tests/editor_tests.blood`, `chat_ux_tests.blood` |
| Markdown tables & formatting | `src/tui/chat/chat_view.blood`, `chat_markdown.blood`, `chat_tables.blood` | `src/tui/tests/chat_ux_tests.blood` |
| Projects organization | `src/projects/logic/store.blood`, `src/tui/projects/projects_view.blood`, `src/tui/shell/keys_projects.blood` | `src/projects/tests/projects_tests.blood`, `src/tui/tests/projects_journey_tests.blood` |
| Sessions list, search, filter | `src/state/logic/store.blood`, `jsonl.blood`, `src/tui/sessions/sessions_view.blood` | `src/state/tests/state_tests.blood`, `src/tui/tests/tabs_polish_tests.blood` |
| Logs & audit trail | `src/tui/logs/logs_view.blood`, `src/tui/shell/session_io.blood` | `src/tui/tests/tabs_polish_tests.blood` |
| Settings tab & theme swatches | `src/tui/settings/settings_view.blood`, `src/tui/theme/themes.blood` | `src/tui/tests/tabs_ux_tests.blood` |
| Tool approval & permissions | `src/permissions/logic/engine.blood`, `policy.blood`, `src/tui/overlays/overlays.blood` | `src/permissions/tests/permissions_tests.blood`, `src/tui/tests/journey_tests.blood` |
| Agent loop & compaction | `src/loop/logic/engine.blood`, `executor.blood`, `compaction.blood`, `recovery.blood` | `src/loop/tests/loop_tests.blood` |
| Web search & fetch | `src/tools/web/search.blood`, `search_parse.blood`, `fetch.blood`, `guard.blood` | `src/tools/tests/web_tools_tests.blood` |
| Workspace tools | `src/tools/fs/fs.blood`, `src/tools/shell/shell.blood`, `src/tools/todo/todo.blood` | `src/tools/tests/tools_tests.blood` |
| HTTP/SSE streaming & `tok/s` | `src/http/logic/stream.blood`, `sse.blood`, `openai.blood`, `chunked.blood` | `src/http/tests/http_tests.blood` |
| Slash commands, export & git | `src/commands/logic/registry.blood`, `redact.blood`, `git.blood` | `src/commands/tests/commands_tests.blood` |

## Where changes belong

- Keep algebraic effect signatures and shared types in `src/contracts/`.
- Put one concept per file inside its domain/subdomain directory and stay within
  the 400-line budget for non-test `.blood` files.
- Keep zero loose `.blood` files directly under `src/`.
- Keep tests in `src/<domain>/tests/*_tests.blood` and isolate config/data paths
  when running live smoke checks.
- Put automation in `scripts/` and documentation in `docs/`.

## Verify a change

```sh
make verify
make build
```

For TUI changes, check both `80x24` and wide (`110x30`+) layouts in `src/tui/tests/`
or via an isolated `tmux` session.
