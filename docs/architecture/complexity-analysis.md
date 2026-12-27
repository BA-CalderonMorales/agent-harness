# Complexity analysis

A snapshot of where the shipping code is hard to change, measured rather
than guessed. The numbers are reproducible with `make complexity`; see
[the report tool](../../scripts/verify/complexity-report/README.md) for the
definitions and flags.

## Cleanup baseline: 0.4.1 preparation

Measured after retiring the unwired implementation islands, with the same
report tool and every existing test preserved:

| Metric | Value |
|---|---:|
| Source files | 268 |
| Source lines | 43,151 |
| Functions | 1,662 |
| Test lines | 38,723 |
| Source files over the 400-line goal | 10 |

Root `go list ./...` now lists 36 packages; 26 are application dependencies.
The report also walks nested tooling modules, so its package grouping differs.
This is source maintenance reduction, not a runtime speed claim. The highest
complexity remains in the live TUI, stream parser and agent lifecycle code;
those implementations and their tests were not refactored during cleanup.

## Historical baseline: 0.3.42

The tables below are a historical snapshot taken before the 0.3.42 release
commit, not the current package inventory. The 0.4.1 cleanup retires the
unwired session loop and related alternate buckets; those rows remain here
only to explain the original maintenance decision. Use `make complexity` for
current measurements and [architecture](../architecture.md) for current paths.

Snapshot taken at 0.3.42, before the release commit:

| Metric | Value |
|---|---|
| Source files | 310 |
| Source lines | 49,171 |
| Functions | 1,942 |
| Packages | 52 |
| Test lines | 35,384 (0.72x source) |
| Source files over the 400-line goal | 9 |
| Functions at complexity 21 or higher | 34 |

The distribution is steep and healthy at the low end: 1,542 functions at
complexity 1-5, 284 at 6-10, 59 at 11-15, 22 at 16-20, and 35 at 21 or
above. The tail is small enough to name.

Cyclomatic complexity here is `1 +` every branch (`if`, `for`, `range`,
`case`, `select`, `&&`, `||`). Tests are excluded from source metrics so
the numbers describe the code a maintainer has to hold in their head.

## Domains

| Domain | Files | Source lines | Functions | Max complexity | Over 400 | Tests |
|---|---:|---:|---:|---:|---:|---:|
| `internal/interface/tui` | 76 | 15,998 | 599 | 89 | 8 | 16,158 |
| `internal/runtime` | 65 | 6,905 | 212 | 62 | 0 | 3,521 |
| `internal/session` | 36 | 6,305 | 260 | 20 | 0 | 0 |
| `cmd/agent-harness` | 43 | 5,479 | 178 | 42 | 0 | 5,247 |
| `internal/core` | 32 | 4,759 | 214 | 43 | 1 | 2,450 |
| `internal/agent` | 17 | 3,134 | 116 | 46 | 0 | 3,549 |
| `internal/ui` | 13 | 2,312 | 123 | 27 | 0 | 156 |
| `pkg` | 8 | 1,045 | 71 | 12 | 0 | 276 |
| tests, e2e, scripts | 20 | 3,234 | 169 | 24 | 0 | 4,027 |

Three observations drive the recommendations:

1. **The TUI is a third of the source and holds every over-budget file.**
   It is also the best-tested domain by line count (15.5k test lines), so
   the pressure is comprehension, not correctness.
2. **`internal/session` is 13% of the source with no tests at all.** Per
   `AGENTS.md` it is the modular bucket rewrite and not the live path.
   Untested and unreachable is dead weight for maintainers and a trap for
   agents that find it first and assume it runs.
3. **`internal/runtime/tools/builtin` is where untrusted input meets the
   OS and the network, and it has the thinnest coverage** (40.4%, versus
   82.7% for the TUI). Tests added in 0.3.39 and 0.3.40 raised the fetch
   and ask paths; the shell classifier and filesystem tools remain lightly
   covered.

## Hot spots

The ten functions with the highest cyclomatic complexity:

| Complexity | Lines | Function | File |
|---:|---:|---|---|
| 89 | 500 | `Update` | `internal/interface/tui/chat_update.go` |
| 77 | 392 | `Update` | `internal/interface/tui/app_update.go` |
| 62 | 271 | `readSSE` | `internal/runtime/llm/sse.go` |
| 61 | 222 | `handleKeys` | `internal/interface/tui/app_keys.go` |
| 58 | 265 | `handleKeys` | `internal/interface/tui/chat_keys.go` |
| 46 | 227 | `queryLoop` | `internal/agent/loop.go` |
| 43 | 129 | `extractValues` | `internal/core/config/layered_merge.go` |
| 42 | 205 | `runDiagnose` | `cmd/agent-harness/diagnose.go` |
| 42 | 195 | `runSingleTool` | `internal/agent/executor_run.go` |

The shape is consistent: the top two are Bubble Tea handlers whose
complexity comes from a flat `switch` over message types, not from deep
nesting. That is cheap to read in small doses and expensive to change
because every new message widens the same function. The key handling
that used to be the worst offender is now data (see the keymap), which
is why `handleKeys` fell from complexity 102 to 61.
`readSSE`, `queryLoop`, `consumeStream`, and `runSingleTool` are
different: their branches are protocol and lifecycle state, and they are
the functions most likely to hide a regression.

Files over the 400-line goal, all but one in the TUI:

| Lines | File |
|---:|---|
| 696 | `internal/interface/tui/chat.go` |
| 674 | `internal/interface/tui/chat_view.go` |
| 566 | `internal/interface/tui/logs.go` |
| 559 | `internal/interface/tui/chat_update.go` |
| 483 | `internal/interface/tui/chat_turns.go` |
| 446 | `internal/core/config/secure.go` |
| 427 | `internal/interface/tui/components.go` |
| 414 | `internal/interface/tui/app_update.go` |
| 403 | `internal/interface/tui/app.go` |

## Test coverage by domain

Statement coverage from `go test -cover ./...`, grouped by the same
domains:

| Package | Coverage |
|---|---:|
| `internal/interface/tui` | 82.9% |
| `internal/interface/tui/themeinit` | 100% |
| `internal/interface/approval` | 89.2% |
| `internal/interface/commands` | 86.4% |
| `internal/runtime/services/mcp` | 81.2% |
| `internal/runtime/llm` | 72.3% |
| `internal/runtime/tools` | 72.7% |
| `internal/core/diag` | 81.1% |
| `internal/core/planning` | 66.4% |
| `internal/agent` | 66.1% |
| `internal/core/state` | 63.7% |
| `internal/core/config` | 54.9% |
| `cmd/agent-harness` | 51.5% |
| `internal/runtime/permissions` | 47.6% |
| `pkg/git` | 35.3% |
| `internal/runtime/tools/builtin` | 40.4% |
| `internal/ui` | 7.7% |
| `internal/session`, `internal/skills`, `internal/tasks`, `internal/core/audit`, `pkg/bash`, `pkg/sandbox` | no tests |

Packages with no tests are not automatically a problem: `internal/session`
is not on the live path, and `pkg/sandbox` may be a thin wrapper. The
combination that matters is reachability plus low coverage. At that snapshot this was
`builtin` (all process and network I/O), `internal/ui` (terminal input),
and `pkg/git` (subprocess construction).

## Recommendations, in order

1. **Keep the TUI out of refactor-and-release changes.** Its handlers are
   the highest-complexity code, its tests are behavior-level, and a split
   of `handleKeys` or `Update` is a pure move that still touches every
   keybinding. If it is split, do it as its own release with no logic
   changes, one file per key family, and the existing tests as the gate.
2. **Give `builtin` the coverage its risk demands.** Start with table
   tests for `isDangerousCommand`/`detectDestructive`, path handling in
   `read`/`write`/`edit`, and the truncation boundaries in `bash_exec`.
   These are cheap tests for behavior that is currently asserted only by
   comments.
3. **Keep one live path.** The 0.4.1 cleanup retires the unwired
   `internal/session` rewrite instead of presenting untested alternatives as
   working capabilities. Future extensions need tests on the live app path.
4. **Extract export redaction into one package.** The rule list now
   exists twice (`internal/core/state/session_export.go` and
   `internal/runtime/tools/builtin/export_redact.go`) and must be edited
   in lockstep. One package with one table removes a whole class of
   drift.
5. **Split `internal/core/config/secure.go`.** It is the only
   non-TUI file over budget; store, migration, and status are separable
   and already covered by tests.
6. **Ratchet, do not freeze.** `make complexity COMPLEXITY_ARGS="-strict"`
   and `-max-complexity=N` can gate new growth in CI once the worst
   offenders are below the chosen line. Gating today would fail on ten
   existing files and teach everyone to ignore the gate.

## Guardrails for agents

- `make complexity` prints the ranked lists and package table. Read it
  before picking a file to change.
- `make verify` enforces the 400-line report and the full suite. It is
  advisory on file size by design; `scripts/verify-structure.sh --strict`
  fails when a hard gate is wanted.
- When a change must touch a top-five function, say so in the pull
  request and name the behavior the tests pin. Complexity is a proxy for
  blast radius, not a verdict.
