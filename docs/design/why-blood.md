# Why Blood (v0.5.0)

Starting with `v0.5.0`, the official implementation of Agent Harness moved from
Go to std-only Blood (`package.blood`, zero external dependencies). Here is the
reasoning behind the switch.

## Five reasons for the move

1. **Tighter back-and-forth across sessions and updates.** Streaming responses,
   tool approvals, mid-turn steering, and TUI repaints felt noticeably faster
   and calmer in day-to-day use.
2. **Fewer runtime and UI issues.** Leveraging Blood's algebraic effects
   (`LlmProvider`, `ToolRuntime`, `ApprovalGate`, `ReadOnlyHost`), compile-time
   ownership, and native LLVM/Rust-backed toolchain eliminated whole classes of
   goroutine/channel races and overlapping modal bugs.
3. **Why not just use Rust directly?** Could this have been written directly in
   Rust? Yes — and part of this choice is intentional exploration as a builder,
   testing what an effect-typed systems language brings to an agent harness.
4. **Still want it in Go (or another language)?** The final Go codebase stays
   preserved in git history at tag `v0.4.8`. If you prefer Go (or Rust, Python,
   TypeScript, etc.), point your coding agent at this repository and ask it to
   rewrite the clean domain tree (`src/<domain>/...`) in whichever language you
   want.
5. **Measured before committing.** Before making the switch official, both
   implementations were benchmarked side by side on Linux x86_64 (AMD Ryzen AI 7
   PRO 350).

## Benchmarks (Go v0.4.7 baseline vs Blood v0.5.0)

| Metric | Go (`v0.4.7`) | Blood (`v0.5.0`) | Difference |
|---|---:|---:|---:|
| Release binary size | 20.77 MiB | 2.3 MiB | ~9.0x smaller |
| `--version` cold start (median) | 10.96 ms | 0.45 ms | 24.1x faster |
| `--help` cold start (median) | 11.69 ms | 0.49 ms | 24.1x faster |
| `--diagnose` cold start (median) | 11.40 ms | 0.57 ms | 20.1x faster |
| `settings list --json` | 11.26 ms | 0.55 ms | 20.4x faster |
| `loop.run_query_2turn` | 9,596 ns/op | 786 ns/op | 12.2x faster |
| Non-test files over 400 lines | 11 files | 0 files | 100% compliant |

## What changed architecturally

- **Synchronous `ApprovalGate` effect**: The agent loop pauses cleanly inside
  `request_approval` while keeping the active beat visible, removing overlapping
  approval dialogs and channel races.
- **Compile-time `ReadOnlyHost` boundary**: `--diagnose` and hardware probing
  structurally cannot modify files or spawn commands.
- **Pure reducer tests**: Every tab switch, overlay, editor operation, and
  approval flow runs deterministically in unit tests without TTY flakiness.
- **Hard frame clipping**: Outer border chrome clips every rendered row to the
  terminal width (counting ANSI-stripped scalar characters; double-width glyphs
  are not yet special-cased) so long ASCII paths, model IDs, or logs cannot
  break borders.
- **Agent-navigable domain layout**: Every non-test `.blood` source file lives
  under a clear top-level domain/subdomain folder in `src/` and stays at or
  under 400 lines, enforced by `make verify`.

See [Architecture](../architecture.md) and [Domains](../domains.md) for the
full layout and journey map.
