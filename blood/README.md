# agent-harness (std-only Blood port)

Std-only Blood (`blood 0.0.26`) port of `agent-harness` on branch `feat/blood-rewrite` (`main` is untouched at `b7c4dc9`).

Zero external Blood dependencies — `package.blood` uses only `std.*`. Every non-test `.blood` source file is within the 400-line house budget (79/79 files).

## Feature Parity Matrix

| Area | Go Source | Blood Port | Parity Status |
|---|---|---|---|
| Algebraic effects & contracts | `internal/pkg/{types,messages}`, interfaces | `src/contracts/` | `LlmProvider`, `ToolRuntime`, `ApprovalGate`, `CancelToken`, `EventSink`, `AuditLog`, strictly read-only `ReadOnlyHost` |
| Layered config & persistence | `internal/core/config/` | `src/config/` | YAML + JSON precedence, env pins, provider defaults, atomic `save_user_settings_patch` for all 19 core keys, Go compat fixtures |
| Session JSONL store | `internal/core/state/` | `src/state/` | Append-only JSONL, atomic rewrite, prefix lookup, auto-save/resume, Go v1/v2/v3 record compatibility |
| Permissions & approval | `internal/runtime/permissions/`, `internal/interface/approval/` | `src/permissions/` | 5-layer stack (`deny > allow > ask > mode > tool`), wildcards, `merge_permission_decisions`, 3-denial fallback, `Approve`/`ApproveAll`/`Reject`/`RejectAll` caching |
| Core agent loop | `internal/agent/loop/` | `src/loop/` | Multi-turn dispatch, fail-closed `AuditLog`, `MaxOutputTokens` doubling recovery, `PromptTooLong` reactive compaction, stale read-tool clearing, repetition guard with one-shot failed-read recovery, `CancelToken` |
| Builtin workspace tools | `internal/runtime/tools/builtin/` | `src/tools/` | 11 real tools: `read`, `ls`, `glob`, `grep`, `write`, `edit`, `delete` (`rm`/`delete_file`), `bash`, `todo_write`, `web_search` (`search_web`, multi-provider cascade: SearXNG `AGENT_HARNESS_SEARCH_ENDPOINT` → `BRAVE_API_KEY` → `TAVILY_API_KEY` → zero-CAPTCHA Bing News/Web RSS, Google News RSS, HN Algolia, Wikipedia with whole-token relevance filtering & untrusted-excerpt tagging), `web_fetch` (`fetch_url`, readable HTML/CDATA extraction + SSRF guard via `AGENT_HARNESS_ALLOW_PRIVATE_FETCH`), with workspace escape protection, LLM param aliases, and XML tool-arg sanitization (`sanitize_llm_tool_arg`) |
| Hardware-aware model fit | — (new in Blood port) | `src/hardware/` | Portable Linux detector (`profile.blood`, `detect_hardware_ro` under `ReadOnlyHost`) + scoring/ranking engine (`recommend.blood`) adapting to NPU (FLM), NVIDIA/AMD GPU, CPU-only, and RAM tiers |
| OpenAI HTTP & SSE client | `internal/runtime/llm/` | `src/http/` | Std-only HTTP/1.1 (`std.sys.Net` + `std.sys.Dns` + `std.sys.Poll`), incremental chunked SSE streaming (`Tick`/`ThinkingDelta`/`TextDelta` emitted as chunks arrive), `stream_options.include_usage`, FLM `decoding_speed_tps` & llama.cpp `timings.predicted_per_second` extraction, `curl -N -i --config -` HTTPS fallback, `tools` schema & `role: "tool"` encoding |
| Projects organization | — (new in Blood port) | `src/projects/` | Persistent `projects.json` (atomic `.tmp`+rename): create, rename, delete (keeps session files), assign/reassign chats across projects, lookup badges |
| Slash commands, export & git | `internal/interface/commands/`, `internal/pkg/git/` | `src/commands/` | 31-command registry (`/projects`, `/project [new\|add\|remove]`, etc.) powering autocomplete & palette, redacted `text`/`markdown`/`json` export, `git` branch/diff/commit |
| Headless CLI | `cmd/agent-harness/`, `internal/interface/cli/` | `src/cli/` | `--version`, `--help`, `--diagnose` (`ReadOnlyHost`), global `-C`/`--cwd`, `-m`/`--model`, `--provider`, `setup [--models \| --test] [--json]`, multi-word streaming `ask [--json \| --no-stream] <prompt... \| ->` (combines piped stdin), agentic `run [--plan \| --yes/-y] [--max-turns N] [--json] <prompt... \| ->` (read-only by default, stderr tool progress, streamed stdout), `sessions [list] [--json]`, `projects [list] [--json]`, `settings [list\|get\|set\|reset] [--json]` |
| 6-tab TUI & journeys | `internal/interface/tui/` | `src/tui/` | Bordered frame with ANSI-aware `clip_to_width`, 4-tier degrading 6-tab bar (`Home`, `Chat`, `Projects`, `Sessions`, `Logs`, `Settings`), 20 Go truecolor themes, inset adaptive status bar, 2-column `Home` dashboard (`[M] Pick model`, git dirty badge, last `tok/s`, hardware fit summary, wide Recent Sessions + Projects columns), Go-parity inset multi-line composer (+2 lines vertical padding — 1 blank line above & below typing area, UTF-8 multi-byte input, bracketed paste `\x1b[?2004h`, readline chords `Ctrl+A/E/W/K/U` & `Alt+←/→`/`Ctrl+←/→`, `Alt+Enter`/`Ctrl+J` newline, live mid-turn conversation steering across all 4 modes, smart slash-menu `Up/Down/Enter` prefix resolution, history recall preserving unsent draft, `@file` fuzzy workspace mention picker with safe `<attached_file>` prompt expansion, shared cursor geometry, priority mode line), live streaming repaints with spinner/elapsed/natural `tok/s`/reasoning tail/`▍` caret, rich Markdown (Unicode box-drawn tables, blockquotes, bullets, numbered lists, horizontal rules, framed fenced code blocks, colorized `/diff`), composer scroll-up badge (`↑ N lines above · G bottom`) with `PageUp`/`PageDown`, unified `Agent` turn bubbles with paired/grouped tool rows + `todo_write` checklist + `e`/`[`/`]` expandable inspector + active `[Project]` badge & `m` filing, active-only 4-beat track, rich `ApprovalDialog` diff previews + bash risk badge + `Reject + Suggest`, `Projects` tab (`e` description editor, `c` new chat in project, pane scroll, preview card, `ProjectPicker`/`ProjectInput` overlays), `Sessions` tab (live `/` search, `p` project filter `all`/`<project>`/`unfiled`, master-detail preview), `Logs` tab (populated `DETAIL` targets, `<1ms` fast timings, stats summary strip, `f` filter, wide side-by-side detail inspector), `Settings` tab (cursor-following scroll at `80x24`, theme swatches `● ● ● ●`, hardware tag, `ProviderPicker`, `r` reset, dynamic model-fit rationale), live hardware-ranked filterable `ModelPicker`, `CommandPalette`, `Help`, `reduced_motion` |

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

### Quick Make Targets

From the repository root:

```bash
make blood-run                                    # build if stale & launch 6-tab TUI
make blood-verify                                 # <= 400-line check, blood check, blood test
make blood-ask PROMPT="explain git rebase"        # stream one answer
make blood-agent PROMPT="summarize README.md"     # headless read-only agent loop
make blood-agent PROMPT="fix calc.py" RUN_ARGS="--yes"
make blood-setup                                  # probe server & rank models by hardware
make blood-diagnose                               # ReadOnlyHost diagnostic
make blood-install                                # install agent-harness-blood + ahb shortcut
```

## Benchmarks (Linux x86_64, AMD Ryzen AI 7 PRO 350)

### Binary Size & Cold Start (20 runs each)

| Metric | Go (`./build/agent-harness`) | Blood (`./build/agent-harness-blood`) | Ratio |
|---|---:|---:|---:|
| Binary size | 20.77 MiB (21,782,793 B) | 2.3 MiB (release) | **~9.0x smaller** |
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

- `blood test`: **104/104 passed** (unit, contract, hardware detection & model-fit ranking, `tok/s` SSE/timings parsing, streaming/chunked, Qwen3.5 user-query template guard & `.User` compaction anchoring, tool CRUD, SSRF `web_guard` IPv4/IPv6/hostname/URL/HTML/CDATA/entity extraction, `sanitize_llm_tool_arg` XML tag stripping, `web_search` multi-provider parsers (SearXNG, Brave, Tavily, Bing Web/News RSS `apiclick.aspx` unwrap, Google News CDATA, HN Algolia, Wikipedia, DuckDuckGo Lite) + `query_wants_news` routing + `filter_relevant_results` whole-token relevance gate + `merge_dedup_results` + `web_fetch` private-IP refusal + newline-safe tool details, UTF-8/bracketed-paste/readline/slash-menu/history-draft editor ops, live mid-turn steering across all 4 modes, composer vertical padding & cursor parking, `@file` fuzzy mentions & traversal guards, Unicode Markdown tables/lists/blockquotes/colorized diffs, scroll badge, `[`/`]` expandable stepper, `Home` dashboard & wide Projects column, `Projects` descriptions/`NewChatInProject`, `Sessions` `/` search & `p` project filter, `Logs` populated `DETAIL`/stats/`<1ms`/wide split, `Settings` `80x24` scrolling/swatches/`ProviderPicker`/reset, session-wide `ApproveSession` (`5`/`s`, `/approve-all`, `/trust`), approval diff previews, live model picker filtering, headless CLI `ask`/`run`/`sessions`/`projects`, and all 6 tab journeys).
- Live `qwen3.5-dflash2-4b-FLM` web search verification: `--diagnose` displays `Web Search: public RSS/API cascade (Bing Web/News RSS, Google News RSS, HN Algolia, Wikipedia)`. All three live queries passed with zero leaked `</parameter>`/`<param=...>` tags: OpenAI subagent wedding (`✓ web_search 717ms` → `✓ web_fetch 287ms`, real Dec 24, 2026 details), Omaha NE weather (`✓ web_search 520ms`, whole-token filter dropped Seattle geo-default miss from `"channel"` substring), and Rust async trait docs (`✓ web_search 486ms/767ms`, real async closures & trait solver hits).
- Live `qwen3.5-dflash2-4b-FLM` session-approval verification: pressed `s` on the first `ApprovalDialog` (`Write File`), automatically approved the follow-up `Shell $ cat hello.txt (2ms)` without prompting, showed the inline confirmation note & live `auto: session` mode line (`Agent (5.1s · 32.6 tok/s)`), and left `settings.json` at `execution_mode: interactive`. Compacted `[user-summary, assistant(tool_call), tool]` returned `HTTP 200`.
- Live `qwen3.5-dflash2-4b-FLM` steering verification: interrupted mid-sentence in both `plan: read only` (`STEERED OK` in `0.6s · 30.0 tok/s`) and `chat: no tools` (`MANUAL STEER OK` in `0.7s · 19.5 tok/s`) modes, with exact 1-line top/bottom composer padding.
- Live `qwen3.5-dflash2-4b-FLM` gauntlet: headless `run --yes` bugfix (clean stdout/stderr newline separation, `read` → `edit` → `bash python3 test_calc.py` passing in `15ms`, clean summary table), live TUI `110x30` `Chat` (`Agent (1.8s · 45.4 tok/s)` with `@calc.py` attached + Unicode box-drawn Markdown table), `Home` (`master (2 changed)`, `★ best · NPU fast`), `Projects` (`Sprint`, description, preview card), `Sessions` (`[Sprint] [active]`), `Logs` (stats strip, `package.blood` targets, `<1ms`, side-by-side detail), and `Settings` at `80x24` (clean scroll to `Appearance`, `theme` swatches, `reduced_motion`, `↑ more`).
- Blood file budget: **79/79** non-test source files ≤ 400 lines (Go currently has 11 TUI files over 400 lines).

## Key Learnings for Go Backport

1. **Synchronous algebraic-effect `ApprovalGate`**: Eliminates overlapping modal approval dialogs and per-query goroutine/channel races — the loop itself pauses inside `request_approval` while keeping `beat = Review` visible.
2. **Strict `ReadOnlyHost` boundary**: Guarantees at compile time that `--diagnose` and read-only inspection paths cannot write disk or exec subprocesses.
3. **Pure `step_key` / `step_approval_key` reducers**: Make every tab switch, overlay, mode ring, autocomplete, and approval flow deterministically testable at every pane size (`40x15`, `80x24`, `120x30`) with zero TTY flakiness.
4. **Hard `clip_to_width` frame invariant**: Applied at the outer frame wrapper so no long path, model ID, or log entry can ever wrap or shift the border chrome.
5. **Pre-parsed permission inputs**: Retain Go's advantage (`232 ns / 2 allocs` vs `378 ns / 10 allocs` when parsing JSON inside `evaluate`).
