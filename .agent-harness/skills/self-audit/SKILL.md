---
name: self-audit
description: Audit one file or domain directory of this repository against a fixed quality model, report findings with line numbers, and propose a patch validated by make verify. Use when asked to review a module for bugs, size budget violations, unused code, missing tests, or inefficient patterns. Never commits, pushes, or edits the working tree.
---

# Self-Audit

> **Purpose:** Let the harness review its own code the way a reviewer would, with explicit rules and existing tests as the judge. The output is a report and a patch. A human decides what lands.

## Hard Rules

1. **Read-only on the working tree.** Do not edit, create, or delete files outside `tmp/self-audit/`.
2. **No commits, pushes, tags, PRs, or settings changes.** Those are the user's decisions.
3. **One target per run.** A target is one file or one domain directory under `src/`. Refuse a whole-repository scope and ask for a narrower one.
4. **Human checkpoint for architecture.** If a proposed change touches `src/contracts/`, the settings or permission model, persistence formats, or the agent loop's control flow, stop after the report and ask for sign-off.
5. **Validation is the judge.** A proposed patch is only better if `make verify` passes on the scratch copy with no regressions.
6. **Stay inside budget.** Report at most 10 ranked findings per run.

## Inputs

- `target`: a file or domain path, for example `src/loop/logic/engine.blood` or `src/projects`.
- `checks` (optional): a subset of the quality model below. Default: all.

## Quality Model

| Id | Rule | How to check |
|---|---|---|
| Q1 | Non-test `.blood` files stay at or under 400 lines, zero loose files at `src/` | `make verify-structure` |
| Q2 | Exported functions with branches have tests that fail without them | inspect matching `tests/*_tests.blood` |
| Q3 | No unused bindings, dead helpers, or avoidable clones | `make check` and `make lint` |
| Q4 | Errors are propagated (`?`) or explicitly handled, not silently swallowed | `rg -n "catch \{" <target>` |
| Q5 | Hard-coded paths, host names, or model IDs live in defaults | compare against `src/config/constants/defaults.blood` |
| Q6 | One file = one concept inside its domain/subdomain | inspect top-level declarations |
| Q7 | Terminal rendering clips cleanly at narrow widths (`40x15`, `80x24`) | check `src/tui/tests/` |
| Q8 | No dead code paths behind constant conditions | inspect conditionals |

## Procedure

1. **Scope.** Resolve `target` to `.blood` files (refuse if more than 12 non-test files). Confirm clean status in the target before creating scratch worktrees under `tmp/self-audit/`.
2. **Scan.** Record rule id, file, line, severity (`error`, `warning`, `note`), and a one-sentence reason.
3. **Baseline.** In a detached scratch worktree (`tmp/self-audit/base`), run `make verify` with isolated `HOME`, `AGENT_HARNESS_CONFIG_HOME`, and `AGENT_HARNESS_DATA_HOME`. Stop if baseline is red.
4. **Propose.** For each non-architecture `error` or `warning`, apply the smallest fix in `tmp/self-audit/candidate` (reset cleanly before each finding).
5. **Validate.** Run `make verify` in `tmp/self-audit/candidate`. Save accepted diffs under `tmp/self-audit/patches/`.
6. **Report.** Write `tmp/self-audit/report.json` with target, baseline, findings, validation results, and patch paths.
7. **Clean up.** Remove both scratch worktrees with `git worktree remove --force`. Keep `tmp/self-audit/` for review.
