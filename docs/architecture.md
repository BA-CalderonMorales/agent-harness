# Agent Harness Architecture

Starting with `v0.5.0`, Agent Harness is a std-only Blood package defined in
root `package.blood` (`src: "src"`, zero external dependencies). The final Go
implementation stays preserved in git history at tag `v0.4.8`.

## A turn through the application

1. `src/app/main.blood` boots under `std.sys.Host` and dispatches into
   `src/cli/` (`agent_harness.cli.run`).
2. Interactive launches enter the 6-tab TUI in `src/tui/` (`Home`, `Chat`,
   `Projects`, `Sessions`, `Logs`, `Settings`); headless invocations run `ask`,
   `run`, `setup`, `settings`, `sessions`, `projects`, or `--diagnose`.
3. Submitted prompts invoke `src/loop/` (`engine.blood`, `executor.blood`) with
   explicit algebraic effects defined in `src/contracts/effects/effects.blood`:
   `LlmProvider`, `ToolRuntime`, `ApprovalGate`, `EventSink`, and `AuditLog`.
4. `src/http/` streams OpenAI-compatible SSE responses (`decoding_speed_tps` /
   `timings.predicted_per_second`), while `src/tools/` executes workspace tools
   after permission checks in `src/permissions/`.
5. `src/state/` persists append-only JSONL sessions and `src/projects/` stores
   project assignments atomically.

## Domain map

[Trace a user journey to its owning files](domains.md).

| Domain | Responsibility |
|---|---|
| `src/app/` | Entrypoint (`main.blood`) and release micro-benchmarks (`bench.blood`). |
| `src/contracts/` | Algebraic effect signatures (`effects/`) and shared types/`CancelToken` (`structs/`). |
| `src/config/` | Layered YAML/JSON config, env pins, defaults (`VERSION = "0.5.1"`), atomic user settings save. |
| `src/state/` | Append-only JSONL session store, atomic rewrite, resume, legacy v1/v2/v3 compatibility. |
| `src/projects/` | Persistent `projects.json` for creating, renaming, deleting, and assigning chats. |
| `src/hardware/` | CPU/GPU/NPU/RAM detection (`ReadOnlyHost`) and model-fit ranking. |
| `src/permissions/` | 5-layer policy stack (`deny > allow > ask > mode > tool`), wildcards, session approval caching. |
| `src/loop/` | Multi-turn dispatch, recovery, reactive compaction, repetition guard, cancellation. |
| `src/commands/` | 31 slash commands, export redaction (`text`/`markdown`/`json`), git helpers. |
| `src/http/` | Std-only HTTP/1.1, chunked SSE streaming, OpenAI encoding, HTTPS fallback. |
| `src/tools/` | 11 tools across `catalog/`, `fs/`, `shell/`, `todo/`, and `web/` (SSRF guard + search cascade). |
| `src/cli/` | Argument parsing and headless subcommands (`ask`, `run`, `setup`, `settings`, `sessions`, `projects`, `--diagnose`). |
| `src/tui/` | 6-tab TUI organized into `structs/`, `theme/`, `screen/`, `editor/`, `shell/`, `overlays/`, `home/`, `chat/`, `projects/`, `sessions/`, `logs/`, `settings/`, and `tests/`. |
| `evals/` | Real-terminal evaluation journeys, generated task campaigns, and independent host grading. |

## Permissions and effect boundaries

- **`ReadOnlyHost`**: `--diagnose` and hardware probing run under a
  compile-time read-only effect boundary and structurally cannot write files or
  spawn commands.
- **`ApprovalGate`**: synchronous effect inside the loop eliminates overlapping
  modal approval dialogs. Pressing `5`/`s` (or `/approve-all`, `/trust`) caches
  session-wide approval without mutating persisted `settings.json`.
- **Workspace guards**: `src/tools/fs/` prevents workspace escapes;
  `src/tools/web/guard.blood` blocks private/loopback fetches unless
  `AGENT_HARNESS_ALLOW_PRIVATE_FETCH` is explicitly enabled.

## Verification

`make verify` runs:

1. `scripts/verify/verify-structure.sh --strict` (every non-test `.blood` file
   `<= 400` lines, zero loose files directly under `src/`).
2. `blood check` (type and ownership verification).
3. `blood test` (deterministic unit, contract, tool, CLI, and 6-tab TUI
   journey suite).

`make build` compiles the release binary to `./build/agent-harness`.
