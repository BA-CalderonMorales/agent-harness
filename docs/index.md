# Agent Harness Docs

Start with [Architecture](architecture.md) for how the v0.5.0 domain tree,
algebraic effects, and live agent loop fit together.

## Getting started

| Document | What |
|---|---|
| [Install](guides/install.md) | Prerequisites, source build, release binaries, Docker |
| [Usage](guides/usage.md) | Tabs, controls, compose mode, slash commands |
| [Local models](guides/local-models.md) | llama.cpp, GGUF download, overrides |
| [Lemonade evaluation](guides/lemonade.md) | NPU setup, multimodal candidates, caching, validation gaps |
| [Environment variables](guides/environment-variables.md) | Every override, one table |
| [Supported models](guides/supported_models.md) | Provider/model matrix |

## How it works

[Trace a user journey to its owning domain](domains.md) and [compare six local models](../evals/reports/npu.md).

| Document | What |
|---|---|
| [Architecture](architecture.md) | Root domain layout, effect boundaries, and turn flow |
| [Conversation flow](architecture/conversation_flow.md) | How a turn moves through the app |
| [Loop architecture](architecture/loop-architecture.md) | Agent loop mechanics and recovery bounds |
| [Loop ledger](architecture/loop.md) | Historical experiment ledger behind loop features |
| [Command approval](architecture/command-approval.md) | Approval flow and permission stacking |
| [OpenShell](guides/openshell.md) | Optional kernel-enforced sandbox runtime and policy examples |
| [Security review](architecture/security-review.md) | Threat model, findings fixed and accepted |
| [TUI design patterns](contributing/tui-design-patterns.md) | Screen patterns reused across the 6-tab TUI |
| [Terminal testing](contributing/tui-testing.md) | Rendering and verifying terminal UI flows |
| [The journey](guides/journey.md) | Loop track, human-in-the-loop, and UX spec |
| [Desktop interaction](os/desktop-interaction.md) | Reference behaviors, recovery contracts, and model comparisons |
| [Sub-agents](architecture/subagents.md) | Definition files, named delegation, tool and model bounds |
| [Services and features](architecture/services-features.md) | Current integrations and future capability boundaries |

## Operating it

| Document | What |
|---|---|
| [Branch protection](contributing/branch-protection.md) | Branch rules, CI checks, and release flow |
| [Changelog](changelog.md) | What changed between releases |
| [Edge cases](architecture/edgecases.md) | Non-obvious behaviors |
| [Parity](architecture/parity.md) | Feature parity notes |
| [DX improvements](contributing/dx-improvements.md) | Developer-experience notes |

## Building it

| Document | What |
|---|---|
| [Why Blood (v0.5.0)](design/why-blood.md) | Why v0.5.0 moved from Go to std-only Blood, with benchmarks |
| [OpenShell decision](design/openshell-integration-decision.md) | Why OpenShell is external and sandboxed separately |
| [Demo](guides/demo.md) | Recording, mock server, making new demos |
| [Release notes](releases/v0.1.1.md) | Historical release ledger |

The final Go implementation (`v0.4.8`) remains preserved in git history at tag
`v0.4.8`.
