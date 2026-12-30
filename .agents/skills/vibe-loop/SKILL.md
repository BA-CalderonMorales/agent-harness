---
name: vibe-loop
description: "Use when the user gives TUI/UX feedback, reports something feeling off in agent-harness, or asks to vet/polish the terminal experience. Runs the fast loop: reproduce in a live TUI, diagnose to source, fix with one surgical commit, verify with before/after evidence, then check in for a vibe call. Examples: 'the spinner feels dead', 'that dialog lies', 'ship the next round of polish'."
---

# Vibe Loop - fast TUI feedback -> surgical fix -> vibe check

The contract: the user gives a feeling or a complaint. You turn it into a
reproduction, a root cause, one surgical commit, live evidence, and a
steering question. Never batch unrelated fixes; never fix without seeing
the real TUI first.

## The Loop

1. **Reproduce live** - never diagnose from code alone.
2. **Diagnose to source** - file:line, state transition, and render path.
3. **Fix red/green** - failing test first for behavior bugs.
4. **One surgical commit** - conventional format, fix + its tests together,
   no unrelated hunks.
5. **Evidence** - live before/after from the tmux harness.
6. **Check in** - ranked findings menu + a specific vibe question. The
   user is the ultimate judge; adjust course on feel, not argument.

## Live harness

```bash
# terminal 1 - mock OpenAI-compatible server on 127.0.0.1:8080
(setsid python3 scripts/demo/mock-llm.py >/tmp/mock.log 2>&1 </dev/null &)

# terminal 2 - the real TUI with isolated env pins (120x32 tmux pane)
make build
tmux new-session -d -s vet -x 120 -y 32 './scripts/demo/demo-boot.sh'
tmux capture-pane -t vet -p
tmux send-keys -t vet i
tmux capture-pane -t vet -p > /tmp/frame.txt
```

- Key map: `1-6` tabs (`Home`, `Chat`, `Projects`, `Sessions`, `Logs`,
  `Settings`), `i`/`Esc` modes, `?` help, `Ctrl+P` palette, `j/k` scroll,
  `5`/`s` session approval inside the approval dialog.

### Harness traps

- `pkill -f mock-llm` matches your own shell command line - write
  `pkill -f "mock[-]llm"`.
- Always isolate smoke checks with temp `AGENT_HARNESS_CONFIG_HOME` /
  `AGENT_HARNESS_DATA_HOME` so `~/.config/agent-harness/settings.json` is never
  mutated.
- `send-keys i` followed immediately by text can leak a character into the
  composer - verify with a capture before pressing Enter.
- On `Chat` compose mode, send `Escape` before numeric tab keys (`1-6`).
- Streaming turns finish fast against the mock - capture during the active
  window or you will only see the settled header.

## Diagnosis patterns

- **State vs render**: check `src/tui/shell/` reducers (`keys.blood`,
  `keys_insert.blood`, `actions.blood`, `live_loop.blood`) separately from
  view renderers (`src/tui/home/`, `chat/`, `projects/`, `sessions/`, `logs/`,
  `settings/`).
- **Frame clipping**: outer border invariants live in
  `src/tui/screen/chrome.blood` (`clip_to_width`).
- **Effect boundaries**: keep `--diagnose` and inspection paths under
  `agent_harness.contracts.ReadOnlyHost` (`src/contracts/effects/effects.blood`).
- **Deterministic tests**: every tab journey, editor op, and chat interaction
  has pure reducer tests under `src/tui/tests/`.

## Fix discipline

- One concept per commit: `type(scope): description`. Fix and its tests in the
  same commit. Keep every non-test `.blood` source file at 400 lines or fewer.
- Verify with `make verify` (structure + check + test) and `make build`.
- Version lives in `package.blood` and `src/config/constants/defaults.blood`;
  release tags come from `cut-release.yml`.

## Ship (release strategy)

```bash
gh workflow run cut-release.yml -f dry_run=true
gh workflow run cut-release.yml
```

## Check-in protocol

Close every round with: what shipped (commit list), live before/after
captures, ranked findings you did not fix, and one concrete vibe question.
