<div align="center">

# Agent Harness

**A clean-room, std-only Blood agent harness for building and owning coding agents**

> **Safe Testing Recommended**: Agent Harness is a harness for AI coding tools
> that can modify files and execute commands. For the safest experience, test in
> a remote development environment such as
> [GitHub Codespaces](https://github.com/codespaces), [Coder](https://coder.com/),
> or [DevPod](https://devpod.sh/). For a local boundary the agent cannot prompt
> its way out of, run the harness under
> [NVIDIA OpenShell](docs/guides/openshell.md) (optional, Linux/macOS/WSL 2).

[![Blood](https://img.shields.io/badge/Blood-0.0.26%20std--only-b12222.svg?style=flat-square)](https://blood-lang.org/)
[![Version](https://img.shields.io/badge/version-0.5.0-blue.svg?style=flat-square)](package.blood)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square)](https://opensource.org/licenses/MIT)
[![CI](https://img.shields.io/github/actions/workflow/status/BA-CalderonMorales/agent-harness/ci.yml?style=flat-square)](https://github.com/BA-CalderonMorales/agent-harness/actions/workflows/ci.yml)

<img src="docs/demo-tui.gif" alt="On-device Lemonade session showing model choice, approval to read a file, and a temperature conversion" width="100%">

[View the still](docs/demo-tui.png) · [Record this demo](docs/guides/demo.md) · [Compare local models](evals/npu.md)

</div>

## Install

Agent Harness v0.5.0 is built with **std-only Blood** (`package.blood` has zero
external dependencies). Install the Blood toolchain and build from source:

```bash
# Install Blood (Linux x86-64/arm64, macOS Apple Silicon; Linux requires Clang 16+)
curl -fsSL https://blood-lang.org/install.sh | sh
export PATH="$HOME/.blood/bin:$PATH"

# Build release binary to ./build/agent-harness
make build

# Optional: install agent-harness and the `ah` shortcut into ~/.local/bin
make install
```

Pre-built release binaries are also published on GitHub Releases for Linux
AMD64 and macOS ARM64.

## Quick Start

Press `p` or `M` on `Home` to choose your provider and highlight a model.
Hardware-aware ranking inspects your CPU, GPU/NPU, and RAM to surface models
that fit your machine without guesswork. Press Enter and type your first prompt.

```bash
make run                         # build (if stale) and launch the 6-tab TUI
make diagnose                    # ReadOnlyHost config, endpoint, and search check
make setup                       # probe local server and rank models by hardware
```

Remote providers work the same way via Settings or environment variables:

```bash
AH_PROVIDER=openrouter \
AH_MODEL=nvidia/nemotron-3-super-120b-a12b:free \
./build/agent-harness
```

## Headless Use

With Lemonade, Ollama, or any OpenAI-compatible server running, configure your
provider and model, verify connectivity, and run either single-turn `ask` or the
full multi-turn agent loop with `run`:

```bash
agent-harness settings set provider lemonade
agent-harness setup --models
agent-harness settings set model qwen3.5-dflash2-4b-FLM
agent-harness setup --test

# Single-turn streaming answer (accepts multi-word prompts or stdin `-`)
agent-harness ask "explain git rebase in two sentences"
printf '%s' 'Explain ownership in Blood' | agent-harness ask -

# Headless agent loop (read-only by default; pass --yes to allow writes/shell)
agent-harness run "summarize README.md"
agent-harness run --yes "fix the failing test in calc.py"

# List saved sessions and projects (add --json for scripting)
agent-harness sessions --json
agent-harness projects --json
```

Global flags `-C`/`--cwd`, `-m`/`--model`, and `--provider` work across
subcommands. `agent-harness --diagnose` runs under a compile-time `ReadOnlyHost`
effect boundary so it structurally cannot modify files or execute commands.

## Commands and TUI

The TUI has six tabs (`Home`, `Chat`, `Projects`, `Sessions`, `Logs`, `Settings`)
with vim-style navigation, a padded multi-line composer, `@file` fuzzy workspace
mentions, live mid-turn conversation steering across all 4 modes, streaming
`tok/s` telemetry, session-wide command approval (`5`/`s`, `/approve-all`,
`/trust`), hardware-aware model fit hints, and built-in `web_search` /
`web_fetch` tools with a zero-CAPTCHA public RSS/API cascade and SSRF guard.

**Key controls**

| Key | Purpose |
|---|---|
| `1` - `6` / `Tab` | Jump to a tab / cycle tabs (`Projects` sits right after `Chat`) |
| `j` `k` `g` `G` | Scroll the active pane |
| `i` / `Esc` | Enter / leave compose mode |
| `h` `c` | Jump to Home / Chat |
| `/` / `Ctrl+P` | Slash autocomplete / command palette |
| `@` | Fuzzy workspace file mention picker |
| `m` | File active chat into a project (Chat tab) |
| `5` / `s` | Approve all future commands for the current session (Approval dialog) |
| `Ctrl+R` | Cycle reasoning effort |
| `?` | Help overlay |
| `Ctrl+C` | Clear the draft, then quit |

**Slash commands**

| Group | Commands |
|---|---|
| Core | `/help` `/clear` `/compact` `/version` `/workspace` |
| Session | `/status` `/session` `/steer` `/projects` `/project` |
| Model | `/model` `/current-model` |
| Settings | `/config` `/permissions` `/approve-all` `/trust` `/login` `/logout` |
| Git | `/branch` `/diff` `/commit` `/pr` |
| Output | `/cost` `/export` |
| Tools | `/agents` `/skills` `/audit` `/plan` |

**Headless flags**

```bash
agent-harness --diagnose   # resolve config, hardware, model file, endpoint, web search
agent-harness --version    # print version and runtime
agent-harness --help       # print CLI usage
```

## Layout

The repository uses a clean root domain and subdomain tree so both humans and
coding agents can navigate straight to a concept without hunting through mixed
buckets. Every non-test `.blood` source file is capped at 400 lines, enforced by
`make verify`.

```text
package.blood                # std-only manifest (version 0.5.0, src: "src")
src/
├── app/                     # entrypoint (main.blood) and release benchmarks
├── contracts/
│   ├── effects/             # LlmProvider, ToolRuntime, ApprovalGate, ReadOnlyHost
│   └── structs/             # shared types and CancelToken
├── config/                  # constants/, structs/, logic/, tests/
├── state/                   # JSONL session store (structs/, logic/, tests/)
├── projects/                # persistent chat organization (structs/, logic/, tests/)
├── hardware/                # CPU/GPU/NPU/RAM detection & model-fit ranking
├── permissions/             # 5-layer policy engine (structs/, logic/, tests/)
├── loop/                    # agent loop, recovery, compaction, repetition guard
├── commands/                # 31 slash commands, export redaction, git helpers
├── http/                    # std-only HTTP/1.1, chunked SSE, OpenAI client
├── tools/
│   ├── catalog/             # tool descriptors & runtime dispatch
│   ├── fs/                  # read, ls, glob, grep, write, edit, delete
│   ├── shell/               # bash execution with workspace guards
│   ├── todo/                # todo_write checklist state
│   ├── web/                 # SSRF guard, multi-provider web_search, web_fetch
│   └── tests/               # tool and web guard test suites
├── cli/                     # structs/, logic/, tests/ (ask, run, setup, diagnose)
└── tui/
    ├── structs/             # Size, View, shared TUI state types
    ├── theme/               # 20 truecolor palettes
    ├── screen/              # term, screen buffer, ANSI-aware frame chrome
    ├── editor/              # input decoding, UTF-8/readline ops, @file mentions
    ├── shell/               # reducers, key handling, steering, live loop, session I/O
    ├── overlays/            # approval dialog, model/provider/project pickers, palette
    ├── home/                # Home dashboard
    ├── chat/                # Chat view, formatting, Unicode Markdown & tables
    ├── projects/            # Projects tab
    ├── sessions/            # Sessions tab with search & project filter
    ├── logs/                # Logs tab with stats strip & detail inspector
    ├── settings/            # Settings tab with swatches & model-fit rationale
    └── tests/               # deterministic tab, editor, chat, and journey tests
evals/                       # real model trials and independent grading
scripts/                     # verify, release, demo, dev, and install scripts
docs/                        # architecture notes and guides
```

## Development

```bash
make verify            # strict <= 400-line & domain layout check, blood check, blood test
make check             # typecheck and ownership check
make test              # run all 104 deterministic Blood tests
make bench             # run release micro-benchmarks
make map               # inspect Blood package tree and module graph
make clean             # remove ./build
```

## Docs

Browse [docs/index.md](docs/index.md) for architecture notes, guides, and
contributor rules.

| Document | What |
|---|---|
| [Usage](docs/guides/usage.md) | Tabs, controls, compose mode, slash commands |
| [Installation](docs/guides/install.md) | Platforms, prerequisites, manual paths |
| [Local models](docs/guides/local-models.md) | Lemonade, Ollama, llama.cpp overrides |
| [Environment variables](docs/guides/environment-variables.md) | Every override, one table |
| [OpenShell](docs/guides/openshell.md) | Optional kernel-enforced sandbox runtime |
| [Branch protection](docs/contributing/branch-protection.md) | Release flow and branch rules |
| [Demo](docs/guides/demo.md) | Recording, mock server, making new demos |

## License

MIT

## Why Blood (v0.5.0)

Starting with `v0.5.0`, the official implementation moved from Go to std-only
Blood. Here is the reasoning behind the switch:

1. **Tighter back-and-forth across sessions and updates.** Streaming responses,
   tool approvals, mid-turn steering, and TUI repaints felt noticeably faster
   and calmer in day-to-day use.
2. **Fewer runtime and UI issues.** Leveraging Blood's algebraic effects
   (`LlmProvider`, `ToolRuntime`, `ApprovalGate`, `ReadOnlyHost`), compile-time
   ownership, and native Rust/LLVM-backed toolchain eliminated whole classes of
   goroutine/channel races and overlapping modal bugs.
3. **Why not just use Rust directly?** Could this have been written in Rust?
   Yes — and part of this choice is intentional exploration as a builder,
   testing what an effect-typed systems language brings to an agent harness.
4. **Still want it in Go (or another language)?** The final Go codebase stays
   preserved in git history at tag `v0.4.8`. If you prefer Go (or Rust, Python,
   TypeScript, etc.), point your coding agent at this repository and ask it to
   rewrite the clean domain tree in whichever language you want.
5. **Measured before porting.** Before making the switch official, both
   implementations were benchmarked side by side on Linux x86_64 (AMD Ryzen AI 7
   PRO 350):

| Metric | Go (`v0.4.7`) | Blood (`v0.5.0`) | Difference |
|---|---:|---:|---:|
| Release binary size | 20.77 MiB | 2.3 MiB | ~9.0x smaller |
| `--version` cold start (median) | 10.96 ms | 0.45 ms | 24.1x faster |
| `--help` cold start (median) | 11.69 ms | 0.49 ms | 24.1x faster |
| `--diagnose` cold start (median) | 11.40 ms | 0.57 ms | 20.1x faster |
| `settings list --json` | 11.26 ms | 0.55 ms | 20.4x faster |
| `loop.run_query_2turn` | 9,596 ns/op | 786 ns/op | 12.2x faster |
| Non-test files over 400 lines | 11 files | 0 files | 100% compliant |
