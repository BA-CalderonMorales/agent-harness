# Evals

Black-box adversarial evaluation harness sitting outside the compiled binary.
The worker runs inside Linux Bubblewrap (`sandbox/`) with no host home, no
secrets, and no grader access; the host verifies outcomes in a fresh,
network-less workspace (`grader/`).

```text
evals/
├── tasks/          # what is measured (cases.json, generated task families)
├── sandbox/        # untrusted containment wall (bwrap, PTY, FIFO protocol, limits)
├── grader/         # host-owned verification (O_NOFOLLOW copy, hidden checks, diagnose.py)
├── runners/        # interactive.py, unattended.py, campaign.py, ratchet.py
├── reports/        # recorded live-model observations and baselines
├── profiles/       # environment configs (lemonade/, openshell/)
└── tests/          # boundary security tests and real-binary PTY journeys
```

The sole wire between `src/` and `evals/` is the opt-in schema-v1 JSONL stream
(`src/tui/shell/event_log.blood` <-> `evals/sandbox/protocol.py`), passed via
`AGENT_HARNESS_EVENT_PIPE` (named FIFO) or `AGENT_HARNESS_EVENT_LOG` (exclusive
`0600` file), never both.

## Commands

```bash
# Deterministic black-box CI gate (real binary + bwrap + PTY + scripted provider)
make eval-gate

# Unattended live-model run (Lemonade running locally; outputs review.md)
make eval-live CASE="greeting coding recovery weather cancel" MODEL=qwen3.5-dflash2-4b-FLM

# Paired A/B comparison of any two compiled binaries (retain / reject / canary)
make eval-ab BASELINE=/path/to/a CANDIDATE=/path/to/b

# Bounded monotonic self-improvement ratchet (isolated worktree -> gates -> paired A/B)
make eval-ratchet MODEL=auto FAMILIES="bugfix edit_target paths"

# List tasks or record a human review verdict
python3 evals/runners/interactive.py list
python3 evals/runners/interactive.py review evals/results/<batch>/<case>/report.json
```

`needs_review` means objective checks passed; it is not a model pass. Always
inspect `review.md` and `events.jsonl` before recording a verdict. Generated
run artifacts stay under ignored `evals/results/`.

## Reports

| Report | Scope |
|---|---|
| [v0.5.1 improvements](reports/v0.5.1-improvements.md) | Live 5-case before/after and paired A/B campaign vs `v0.5.0` |
| [v0.5.0 live baseline](reports/v0.5.0-baseline.md) | Unattended 5-case run on `qwen3.5-dflash2-4b-FLM` (Lemonade) |
| [NPU comparison](reports/npu.md) | Historical six-model Lemonade comparison |
| [Starting baseline](reports/baseline.md) | Earlier `qwen3.5-4b-FLM` evidence and trial log |
| [Context recovery](reports/context-recovery.md) | Synthetic-page replay after compaction |
