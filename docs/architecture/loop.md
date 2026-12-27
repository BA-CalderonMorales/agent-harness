# Outcome Loop Ledger

The outcome loop is the project's experiment ledger: every validated
hypothesis here became a feature you can use in the released version. This
ledger describes the state of the loop as of **v0.3.7** — all 21 experiments
below are validated and live in the shipped harness. For how the loop moves a
turn today, see [Loop architecture](loop-architecture.md); for what landed in
which release, see [Changelog](../changelog.md) and the
[release ledger](../releases).

## Method

- One active outcome at a time
- One active experiment per outcome
- Commit after each experiment
- KISS: minimal changes, maximum DX impact

## Experiment Ledger

| ID | Experiment | Hypothesis | Status |
|----|------------|------------|--------|
| 001 | auto-context-injection | If we enrich git context and system prompt with status, commits, and file tree, the LLM will provide more relevant first responses without extra tool calls. | validated |
| 002 | output-truncation | If we cap bash and read outputs at ~12k chars / ~300 lines, the agent loop will not crash from context overflow on large files or verbose commands. | validated |
| 003 | auto-resume-session | If we load the most recent session on startup instead of always creating a new one, users experience seamless continuity across restarts. | validated |
| 004 | edit-tool-reliability | If we add replace_all and better error messages to the edit tool, failed edits drop and user trust rises. | validated |
| 005 | loop-auto-compact | If the loop auto-compacts old messages when token count exceeds 80% of limit, long sessions won't hit hard blocking errors. | validated |
| 006 | slash-commit | If we add a /commit command that stages and commits, users stay in flow without leaving the TUI. | validated |
| 007 | project-type-welcome | If the welcome message detects go.mod/package.json/etc., users immediately know the agent understands their stack. | validated |
| 008 | slash-branch | If we add a /branch command for create/switch/list/delete, users manage branches without leaving the TUI. | validated |
| 009 | slash-plan | If we add a /plan command that puts the agent into planning mode, users get visibility into multi-step tasks before execution. | validated |
| 010 | sub-agent-execution | If the agent tool actually runs a sub-query with fresh context and returns results, users can delegate parallel tasks. | validated |
| 011 | slash-pr | If we add a /pr command that creates PRs via gh CLI, users complete the full git workflow inside the TUI. | validated |
| 012 | slash-init | If we add a /init command that scaffolds standard project files, users bootstrap projects without leaving the TUI. | validated |
| 013 | llm-summarize-compact | If we summarize old messages with the LLM before dropping them, context quality stays high in long sessions. | validated |
| 014 | slash-memory | If we add a /memory command that shows system prompt and recent context, users can debug what the LLM sees. | validated |
| 015 | slash-skills-content | If /skills shows actual skill prompts instead of just names, users understand what capabilities are loaded. | validated |
| 016 | dynamic-model-list | If /model fetches live models from the provider API, users see current offerings without manual updates. | validated |
| 017 | slash-agents | If /agents shows available agent types with descriptions, users can delegate effectively. | validated |
| 018 | slash-test | If /test auto-detects and runs project tests, users stay in flow during TDD. | validated |
| 019 | slash-worktree | If /worktree manages git worktrees, users switch branches without stashing on Termux. | validated |
| 020 | markdown-export | If /export produces Markdown transcripts, conversations become shareable and human-readable. | validated |
| 021 | graceful-shutdown | If SIGINT/SIGTERM triggers session save before exit, abrupt termination never loses conversation state. | validated |

## Picks

- **001 auto-context-injection**: Enriching git context + system prompt improves
  startup awareness. Commit: 13eb7e9.

## Failures

_None yet._

## Decisions

- 2026-04-17: Focus on context injection first (highest DX leverage) before
  touching TUI or tools.

## Roadmap Candidates

Open outcome candidates for the next batches, in rough priority order:

1. **Visual diff rendering** - Structured diffs in TUI instead of raw git diff
2. **Session forking** - `/session fork` to branch conversations
3. **OAuth authentication** - Browser flow for cloud model providers
4. **Plugin system** - Hook-based extensibility
5. **Parity documentation** - Refresh parity.md against current behavior

Each candidate follows the same method: pick one, run one experiment, commit,
validate.
