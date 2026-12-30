# agent-harness (std-only Blood port)

Std-only Blood (`blood 0.0.26`) port of `agent-harness` on branch `feat/blood-rewrite` (`main` is untouched at `b7c4dc9`).

Zero external Blood dependencies — `package.blood` uses only `std.*`. Every non-test `.blood` source file is within the 400-line house budget (73/73 files).

## Feature Parity Matrix

| Area | Go Source | Blood Port | Parity Status |
|---|---|---|---|
| Algebraic effects & contracts | `internal/pkg/{types,messages}`, interfaces | `src/contracts/` | `LlmProvider`, `ToolRuntime`, `ApprovalGate`, `CancelToken`, `EventSink`, `AuditLog`, strictly read-only `ReadOnlyHost` |
| Layered config & persistence | `internal/core/config/` | `src/config/` | YAML + JSON precedence, env pins, provider defaults, atomic `save_user_settings_patch` for all 19 core keys, Go compat fixtures |
| Session JSONL store | `internal/core/state/` | `src/state/` | Append-only JSONL, atomic rewrite, prefix lookup, auto-save/resume, Go v1/v2/v3 record compatibility |
| Permissions & approval | `internal/runtime/permissions/`, `internal/interface/approval/` | `src/permissions/` | 5-layer stack (`deny > allow > ask > mode > tool`), wildcards, `merge_permission_decisions`, 3-denial fallback, `Approve`/`ApproveAll`/`Reject`/`RejectAll` caching |
| Core agent loop | `internal/agent/loop/` | `src/loop/` | Multi-turn dispatch, fail-closed `AuditLog`, `MaxOutputTokens` doubling recovery, `PromptTooLong` reactive compaction, stale read-tool clearing, repetition guard with one-shot failed-read recovery, `CancelToken` |
| Builtin workspace tools | `internal/runtime/tools/builtin/` | `src/tools/` | 9 real tools: `read`, `ls`, `glob`, `grep`, `write`, `edit`, `delete` (`rm`/`delete_file`), `bash`, `todo_write` with workspace escape protection and LLM param aliases |
| Hardware-aware model fit | — (new in Blood port) | `src/hardware/` | Portable Linux detector (`profile.blood`, `detect_hardware_ro` under `ReadOnlyHost`) + scoring/ranking engine (`recommend.blood`) adapting to NPU (FLM), NVIDIA/AMD GPU, CPU-only, and RAM tiers |
| OpenAI HTTP & SSE client | `internal/runtime/llm/` | `src/http/` | Std-only HTTP/1.1 (`std.sys.Net` + `std.sys.Dns` + `std.sys.Poll`), incremental chunked SSE streaming (`Tick`/`ThinkingDelta`/`TextDelta` emitted as chunks arrive), `stream_options.include_usage`, FLM `decoding_speed_tps` & llama.cpp `timings.predicted_per_second` extraction, `curl -N -i --config -` HTTPS fallback, `tools` schema & `role: "tool"` encoding |
| Projects organization | — (new in Blood port) | `src/projects/` | Persistent `projects.json` (atomic `.tmp`+rename): create, rename, delete (keeps session files), assign/reassign chats across projects, lookup badges |
| Slash commands, export & git | `internal/interface/commands/`, `internal/pkg/git/` | `src/commands/` | 31-command registry (`/projects`, `/project [new\|add\|remove]`, etc.) powering autocomplete & palette, redacted `text`/`markdown`/`json` export, `git` branch/diff/commit |
| Headless CLI | `cmd/agent-harness/`, `internal/interface/cli/` | `src/cli/` | `--version`, `--help`, `--diagnose` (`ReadOnlyHost`), global `-C`/`--cwd`, `-m`/`--model`, `--provider`, `setup [--models \| --test] [--json]`, multi-word streaming `ask [--json \| --no-stream] <prompt... \| ->` (combines piped stdin), agentic `run [--plan \| --yes/-y] [--max-turns N] [--json] <prompt... \| ->` (read-only by default, stderr tool progress, streamed stdout), `sessions [list] [--json]`, `projects [list] [--json]`, `settings [list\|get\|set\|reset] [--json]` |
| 6-tab TUI & journeys | `internal/interface/tui/` | `src/tui/` | Bordered frame with ANSI-aware `clip_to_width`, 4-tier degrading 6-tab bar (`Home`, `Chat`, `Projects`, `Sessions`, `Logs`, `Settings`), 20 Go truecolor themes, inset adaptive status bar, 2-column `Home` dashboard with hardware fit summary, Go-parity inset multi-line composer (UTF-8 multi-byte input, bracketed paste `\x1b[?2004h`, readline chords `Ctrl+A/E/W/K/U` & `Alt+←/→`/`Ctrl+←/→`, `Alt+Enter`/`Ctrl+J` newline, smart slash-menu `Up/Down/Enter` prefix resolution, history recall preserving unsent draft, `@file` fuzzy workspace mention picker with safe `<attached_file>` prompt expansion, shared cursor geometry, priority mode line), live streaming repaints with spinner/elapsed/natural `tok/s`/reasoning tail/`▍` caret, framed fenced code blocks (`┌─ lang` / `│` / `└─`), composer scroll-up badge (`↑ N lines above · G bottom`) with `PageUp`/`PageDown`, unified `Agent` turn bubbles with paired/grouped tool rows + `todo_write` checklist + `e` expand frame, active-only 4-beat track, rich `ApprovalDialog` diff previews + bash risk badge + `Reject + Suggest` note propagation, master-detail `Sessions` with human titles/previews, aligned `Logs` table with `f` filter & real `duration_ms` timings, categorized `Settings` with dynamic model-fit rationale panel, live hardware-ranked filterable `ModelPicker` with inline badges & fit card, `Projects` tab with `ProjectPicker`/`ProjectInput` overlays & cross-tab `m` store-to-project, `CommandPalette`, `ProviderPicker`, `Help`, `reduced_motion` |

Intentionally out of scope for std-only Blood: encrypted credential vault, MCP SDK, `glamour`, `yaml/v3`, mobile web client, and `android/`.

## Build, Test, Run

```bash
cd blood
blood check
blood test
blood build --release -o ../build/agent-harness-blood
blood run agent_harness.bench.main --release
```

On this host, Blood is installed at `/home/bmoe/.blood/bin/blood`.

## Benchmarks (Linux x86_64, AMD Ryzen AI 7 PRO 350)

### Binary Size & Cold Start (20 runs each)

| Metric | Go (`./build/agent-harness`) | Blood (`./build/agent-harness-blood`) | Ratio |
|---|---:|---:|---:|
| Binary size | 20.77 MiB (21,782,793 B) | 2.1 MiB (release) | **~9.9x smaller** |
| `--version` (median) | 10.96 ms | 0.45 ms | **24.12x faster** |
| `--help` (median) | 11.69 ms | 0.49 ms | **24.05x faster** |
| `--diagnose` (median) | 11.40 ms | 0.57 ms | **20.10x faster** |
| `settings list --json` | 11.26 ms | 0.55 ms | **20.39x faster** |
| `setup --json` (openrouter) | 11.66 ms | 0.60 ms | **19.44x faster** |

### Micro-Benchmarks (release)

| Benchmark | Go | Blood | Notes |
|---|---:|---:|---|
| `permissions.evaluate` | 231.8 ns/op (2 allocs, 128 B) | 377.6 ns/op (10 allocs, 944 B) | Go uses pre-parsed `map[string]any`; Blood parses raw JSON per call |
| `loop.run_query_2turn` | 9,596 ns/op (72 allocs, 7,217 B) | 786.0 ns/op (36 allocs, 5,808 B) | **12.2x faster** without per-query goroutine/channel overhead |
| `config.parse_merge` | — | 2,519.4 ns/op (51 allocs, 7,096 B) | YAML + JSON parse & merge |
| `state.jsonl_roundtrip` | — | 2,311.7 ns/op (31 allocs, 5,208 B) | Encode + decode 2-message session |
| Determinism | — | 100/100 identical runs | `turns=2, tokens=29` |

### Tests & Structure

- `blood test`: **81/81 passed** (unit, contract, hardware detection & model-fit ranking, `tok/s` SSE/timings parsing, streaming/chunked, tool CRUD, UTF-8/bracketed-paste/readline/slash-menu/history-draft editor ops, `@file` fuzzy mentions & traversal guards, fenced code blocks & scroll badge, Chat UX/composer/bubbles, approval diff previews, live model picker filtering, headless CLI `ask`/`run`/`sessions`/`projects` parsing & JSON formatting, and all 6 polished tab journeys).
- Live `qwen3.5-dflash2-4b-FLM` verification: `Agent (4.1s · 22.1 tok/s)` from FLM's `decoding_speed_tps`, `Home` fit summary, `Settings` dynamic model rationale, `--diagnose` & `setup --models` ranked best-fit-first across all 24 Lemonade models, `ModelPicker` fit badges + rationale card, piped streaming `ask` (`HELLO BLOOD`), `ask --json` (`decoding_tps: 13.3`), headless `run --plan` (`→ read README.md`, `✓ read (0ms)`), and tmux TUI verification (UTF-8 typing, bracketed multi-line paste, `@README` autocomplete, scroll-up badge, and `Logs` tab).
- Blood file budget: **73/73** non-test source files ≤ 400 lines (Go currently has 11 TUI files over 400 lines).

## Key Learnings for Go Backport

1. **Synchronous algebraic-effect `ApprovalGate`**: Eliminates overlapping modal approval dialogs and per-query goroutine/channel races — the loop itself pauses inside `request_approval` while keeping `beat = Review` visible.
2. **Strict `ReadOnlyHost` boundary**: Guarantees at compile time that `--diagnose` and read-only inspection paths cannot write disk or exec subprocesses.
3. **Pure `step_key` / `step_approval_key` reducers**: Make every tab switch, overlay, mode ring, autocomplete, and approval flow deterministically testable at every pane size (`40x15`, `80x24`, `120x30`) with zero TTY flakiness.
4. **Hard `clip_to_width` frame invariant**: Applied at the outer frame wrapper so no long path, model ID, or log entry can ever wrap or shift the border chrome.
5. **Pre-parsed permission inputs**: Retain Go's advantage (`232 ns / 2 allocs` vs `378 ns / 10 allocs` when parsing JSON inside `evaluate`).
