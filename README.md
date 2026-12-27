<div align="center">

# Agent Harness

**A clean-room, pattern-derived agent harness for building coding agents**

> **Safe Testing Recommended**: Agent Harness is a harness for AI coding tools
> that can modify files and execute commands. For the safest experience, test in
> a remote development environment such as
> [GitHub Codespaces](https://github.com/codespaces), [Coder](https://coder.com/),
> or [DevPod](https://devpod.sh/). For a local boundary the agent cannot prompt
> its way out of, run the harness under
> [NVIDIA OpenShell](docs/guides/openshell.md) (optional, Linux/macOS/WSL 2).

[![Go](https://img.shields.io/badge/Go-1.26-blue.svg?logo=go&style=flat-square)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square)](https://opensource.org/licenses/MIT)
[![Docs](https://img.shields.io/badge/docs-latest-blue.svg?style=flat-square)](https://github.com/BA-CalderonMorales/agent-harness/blob/main/docs/index.md)
[![CI](https://img.shields.io/github/actions/workflow/status/BA-CalderonMorales/agent-harness/ci.yml?style=flat-square)](https://github.com/BA-CalderonMorales/agent-harness/actions/workflows/ci.yml)

<img src="docs/demo-tui.gif" alt="On-device Lemonade session showing model choice, approval to read a Go function and a temperature conversion" width="100%">

[View the still](docs/demo-tui.png) · [Record this demo](docs/guides/demo.md) · [Compare local models](evals/npu.md)

</div>

## Install

The one-liner installs the binary into `/usr/local/bin` (override with
`--dir` for a user-owned install). Platforms, prerequisites, and manual paths:
[Installation](docs/guides/install.md). To update, rerun the installer with the same
installation directory; your settings and sessions stay in place. See
[Updating](docs/guides/install.md#updating).

```bash
# Any Linux or macOS shell
curl -fsSL https://raw.githubusercontent.com/BA-CalderonMorales/agent-harness/main/scripts/install.sh | bash

# Or build from source (this repository)
go build -o build/agent-harness ./cmd/agent-harness
```

The dedicated Android app lives in `android/`: a small WebView shell around the
Go core, with no Termux needed. Debug APK and release AAB builds work locally,
but no Google Play release ships yet. From 0.4.0, native Termux builds are
best-effort and installations below the release Go requirement are unsupported.
See [Android app](docs/os/android.md) and
[Termux policy](docs/guides/install.md#termux-android).

## Quick Start

Press `p` on Home, choose your provider and highlight a model. For Lemonade,
the picker shows task suggestions for [six tested models](evals/npu.md).
Start with a smaller model for fast replies and leave memory for the conversation.
Press Enter and type your first question. See [Usage](docs/guides/usage.md) for shortcuts.

```bash
# From this repository
make build
./build/agent-harness

# local-first: the repository defaults to a llama.cpp server and a local GGUF:
#   ./scripts/dev/ah-local.sh            # local server + TUI
#   ./build/agent-harness --diagnose # resolve config, check the endpoint
```

Remote providers work the same way — switch provider and model in the Settings
tab or with env vars, then `/login` when a key is needed:

```bash
AH_PROVIDER=openrouter \
AH_MODEL=nvidia/nemotron-3-super-120b-a12b:free \
./build/agent-harness
```

## Headless use

With Lemonade running, choose an ID from your server. The following example
saves the provider and model in your user settings.

```sh
agent-harness settings set provider lemonade
agent-harness setup --models
agent-harness settings set model qwen3.5-dflash2-4b-FLM
agent-harness setup --test
agent-harness ask 'Explain goroutines in two sentences.'
```

`agent-harness setup` checks the selected model against the local catalog without loading weights.
`listed` means the server advertises the model. `agent-harness setup --test` sends one short
prompt to the configured local runtime and reports `ready` only after text comes back.
Add `--json` for scripts. A failed test exits nonzero. Hosted inference is skipped.
If Lemonade reports that FastFlowLM failed to start, open `lemonade logs` and check
the backend. Other models marked FLM depend on the same runtime.
Hosted providers receive the prompt and may charge for it. Local servers need memory for both weights and context.

```bash
agent-harness ask 'Reply with OK'
printf '%s' 'Explain a Go channel' | agent-harness ask -
```

Only the prompt is sent. This command runs without tools, project instructions or session history.
For Ollama, start the service if needed, run `ollama list`, and substitute an installed name for MODEL.

```bash
AH_PROVIDER=ollama AH_ENDPOINT_URL=http://127.0.0.1:11434/v1 AH_MODEL=MODEL agent-harness ask 'Reply with OK'
```

## Commands

The TUI has five tabs (`Home`, `Chat`, `Sessions`,
`Logs`, `Settings`) with vim-style navigation and a slash-command system for
operations. `/help` lists every command in place; `Ctrl+P` opens the command
palette.

**Key controls**

| Key | Purpose |
|---|---|
| `1` - `5` / `Tab` | Jump to a tab / cycle tabs |
| `j` `k` `g` `G` | Scroll the active pane |
| `i` / `Esc` | Enter / leave compose mode |
| `h` `c` | Jump to Home / Chat |
| `/` / `Ctrl+P` | Slash suggestion / command palette |
| `Ctrl+R` | Cycle reasoning effort |
| `?` | Help overlay |
| `Ctrl+C` | Clear the draft, then quit |

**Slash commands**

| Group | Commands |
|---|---|
| Core | `/help` `/clear` `/compact` `/version` `/workspace` |
| Session | `/status` `/session` `/steer` |
| Model | `/model` `/current-model` |
| Settings | `/config` `/permissions` `/login` `/logout` |
| Git | `/branch` `/pr` |
| Output | `/cost` `/export` |
| Tools | `/agents` `/skills` `/audit` `/plan` |

**Headless flags**

```bash
agent-harness --diagnose   # resolve config, check model file + endpoint
agent-harness --version
```

## Layout

The repository separates the live agent loop, application wiring, runtime
services and terminal interface.

```text
cmd/agent-harness/           # the app: boot, command wiring, TUI delegates
internal/
├── agent/
│   ├── prompt/              # instructions and token estimates
│   ├── loop/                # streaming, tools, recovery and compaction
│   └── usage/               # per-turn and cumulative costs
├── core/                    # cross-cutting state
│   ├── audit/               # tool-activity ledger
│   ├── config/              # layered YAML + env + user settings
│   ├── persona/             # behavior modes
│   ├── planning/            # tested workflow utility; not wired into the app
│   └── state/               # session model and persistence
├── interface/               # the public surfaces
│   ├── cli/                 # headless setup and single prompts
│   ├── approval/            # command approval system
│   ├── commands/            # slash command registry
│   └── tui/                 # the terminal UI (Bubble Tea)
├── runtime/
│   ├── llm/                 # OpenAI-compatible client, SSE, probing
│   ├── permissions/         # permission stacking
│   ├── services/            # provider services
│   └── tools/               # tool descriptors, registry and built-ins
├── pkg/                     # shared implementations
└── testharness/             # isolated fixtures and terminal frames
e2e/                         # application behavior contracts
evals/                       # real model trials and independent grading
scripts/                     # build, verification, demo and release tools
docs/                        # architecture and journeys
```

Each domain keeps one concept per file with a facade for its public surface,
and tests mirror the sources beside them. Files target 400 lines or fewer and
`make verify` measures that shape so it stays observable. Developers:
[Find the owner of a user journey](docs/domains.md).

## Docs

Browse the whole folder from the [docs index](docs/index.md). What this is
for, and how the loop moves a turn: [Architecture](docs/architecture.md).

| Document | What |
|---|---|
| [Usage](docs/guides/usage.md) | Tabs, controls, compose mode, slash commands |
| [Installation](docs/guides/install.md) | Platforms, prerequisites, manual paths |
| [Local models](docs/guides/local-models.md) | llama.cpp, GGUF download, overrides |
| [Environment variables](docs/guides/environment-variables.md) | Every override, one table |
| [Conversation flow](docs/architecture/conversation_flow.md) | How a turn moves through the app |
| [Loop architecture](docs/architecture/loop-architecture.md) | The agent loop, buckets, naming |
| [Command approval](docs/architecture/command-approval.md) | How commands get approved |
| [OpenShell](docs/guides/openshell.md) | Optional kernel-enforced sandbox runtime |
| [Security review](docs/architecture/security-review.md) | Findings, accepted risks, threat model |
| [Branch protection](docs/contributing/branch-protection.md) | Release flow and branch rules |
| [Supported models](docs/guides/supported_models.md) | Provider/model matrix |
| [Demo](docs/guides/demo.md) | The recording, the mock server, making new demos |

## License

MIT
