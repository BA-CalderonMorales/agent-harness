# Agent Harness Docs

Start here -- [Architecture](architecture.md): what this is for, and how the
agent loop moves a turn. The README's [demo GIF](../README.md) shows the whole
surface in one take.

## Getting started

| Document | What |
|---|---|
| [Install](guides/install.md) | Platforms, prerequisites, manual paths |
| [Usage](guides/usage.md) | Tabs, controls, compose mode, slash commands |
| [Local models](guides/local-models.md) | llama.cpp, GGUF download, overrides |
| [Lemonade evaluation](guides/lemonade.md) | ZBook setup, multimodal candidates, caching, validation gaps |
| [Environment variables](guides/environment-variables.md) | Every override, one table |
| [Android app](os/android.md) | On-device app source, build, validation, and distribution |
| [Supported models](guides/supported_models.md) | Provider/model matrix |

## How it works

[Find an implementation by user journey](domains.md) and [compare six local models](../evals/npu.md).

| Document | What |
|---|---|
| [Architecture](architecture.md) | Why the harness is shaped this way |
| [Conversation flow](architecture/conversation_flow.md) | How a turn moves through the app |
| [Loop architecture](architecture/loop-architecture.md) | The live agent loop, execution boundaries and retired rewrite |
| [Loop ledger](architecture/loop.md) | The validated-experiment ledger behind the features |
| [Command approval](architecture/command-approval.md) | How commands get approved, permissions stacking |
| [OpenShell](guides/openshell.md) | Optional kernel-enforced sandbox runtime and policy examples |
| [Security review](architecture/security-review.md) | Threat model, findings fixed and accepted |
| [TUI design patterns](contributing/tui-design-patterns.md) | The screen patterns the UI reuses |
| [Terminal testing](contributing/tui-testing.md) | Rendering the real model in tests, golden frames |
| [The journey](guides/journey.md) | The 0.4.0 spec: loop track, human-in-the-loop, sketch, plane |
| [Desktop interaction](os/desktop-interaction.md) | Reference behaviors, recovery contracts, and model comparisons |
| [Sub-agents](architecture/subagents.md) | Definition files, named delegation, tool and model bounds |
| [Services and features](architecture/services-features.md) | Current integrations and future capability boundaries |

## Operating it

| Document | What |
|---|---|
| [Branch protection](contributing/branch-protection.md) | Branch rules and the release flow |
| [Changelog](changelog.md) | What changed between releases |
| [Edge cases](architecture/edgecases.md) | Non-obvious behaviors |
| [Parity](architecture/parity.md) | Feature parity edges |
| [Termux edge cases](os/termux_edge_cases.md) | Historical portability notes; see current Termux policy |
| [DX improvements](contributing/dx-improvements.md) | Recent developer-experience work |

## Building it

| Document | What |
|---|---|
| [Complexity analysis](architecture/complexity-analysis.md) | Domain size, hot spots, coverage gaps, and `make complexity` |
| [OpenShell decision](design/openshell-integration-decision.md) | Why OpenShell is external, why the SDK waits, why Sentry is out |
| [Demo](guides/demo.md) | The recording, the mock server, making new demos |
| [Release notes](releases/v0.1.1.md) | The release ledger |
