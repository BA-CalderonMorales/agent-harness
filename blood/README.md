# agent-harness (std-only Blood vertical slice)

Experimental std-only Blood (`blood 0.0.26`) port of the core `agent-harness` vertical slice on branch `feat/blood-rewrite` (`main` is untouched at `b7c4dc9`).

Zero external Blood dependencies — `package.blood` uses only `std.*`.

## What Is Ported

| Package | Go Source Equivalent | Notes |
|---|---|---|
| `src/contracts/` | `internal/pkg/{types,messages}`, interfaces | Algebraic effect services: `LlmProvider`, `ToolRuntime`, `ApprovalGate`, `CancelToken`, `EventSink`, `AuditLog`, and strictly read-only `ReadOnlyHost` |
| `src/config/` | `internal/core/config/` | Layered YAML + JSON loader (`project < user < local < env`), pin flags, provider defaults, compat JSON fixture parsing |
| `src/state/` | `internal/core/state/` | Append-only JSONL session store, atomic temp+rename rewrite, prefix lookup, Go v1/v2/v3 record compatibility |
| `src/permissions/` | `internal/runtime/permissions/`, `internal/interface/approval/` | 5-layer stack (deny > allow > ask > mode > tool), wildcards, `merge_permission_decisions`, 3-denial fallback, interactive/yolo approval caching via `ApprovalGate` |
| `src/loop/` | `internal/agent/loop/` | Turns, tool dispatch, fail-closed `AuditLog`, `MaxOutputTokens` doubling recovery, `PromptTooLong` reactive compaction, stale read-tool clearing, repetition guard with one-shot failed-read recovery, cancellation via `CancelToken` |
| `src/http/` | `internal/runtime/llm/` | Pure std-only HTTP/1.1 (`std.sys.Net` + `std.sys.Dns`) for local endpoints + `curl --config -` stdin fallback for HTTPS API keys |
| `src/cli/` | `cmd/agent-harness/`, `internal/interface/cli/` | `--version`, `--help`, `--diagnose` (runs strictly under `ReadOnlyHost`), `setup [--models \| --test] [--json]`, `ask <prompt\|->` |
| `src/tui/` | `internal/interface/tui/` | Calm 4-zone terminal UI (`std.sys.Tty` + `std.sys.Poll`) with `/home`, `/chat`, `/diagnose`, `/help`, `/mode`, `/exec`, `/persona`, `/limit`, `/clear`, `/demo` |
| `src/bench.blood` | micro-benchmarks | `std.perf.Bencher` suite + 100x determinism verification |

Out of scope for this experiment: `glamour`, `yaml/v3`, MCP SDK, encrypted credential store, and `android/`.

## Build, Test, Run

```bash
cd blood
blood check
blood test
blood build --release -o ../build/agent-harness-blood
blood run agent_harness.bench.main --release
```

Note: on this host, Blood is installed at `/home/bmoe/.blood/bin/blood`.

## Parity Summary (vs `./build/agent-harness`)

- `--version` and `--help`: pass (exit 0, matching structure)
- `--diagnose`: pass (resolved `provider`, `model`, `endpoint`, masked `sk-t...7890`, zero secret leakage)
- `setup --json` (`AH_PROVIDER=openrouter`): pass (exact 5 keys `detail`, `model`, `next`, `provider`, `state`; `state: "unverified"`)
- `setup --json` (unreachable local endpoint): pass (exit 0; Go `unavailable`, Blood `unreachable`)
- `ask` validation (missing arg, whitespace): pass (nonzero exit on both)
- Live ephemeral OpenAI mock (`127.0.0.1`):
  - `setup --json`: both `listed` (rc=0)
  - `setup --models --json`: both `["mock-local-1", "mock-local-2"]` (rc=0)
  - `setup --test --json`: both `ready` (rc=0)
  - `ask "Say hi"`: both `MOCK_OK_REPLY` (rc=0)
- Non-TTY TUI smoke render (`AH_DEBUG_SIZE=100x28 ./build/agent-harness-blood < /dev/null`): pass

## Benchmarks (Linux x86_64, AMD Ryzen AI 7 PRO 350)

### Binary Size and Cold Start (20 runs each)

| Metric | Go (`./build/agent-harness`) | Blood (`./build/agent-harness-blood`) | Ratio |
|---|---:|---:|---:|
| Binary size | 20.77 MiB (21,782,793 B) | 1.04 MiB (1,092,056 B) | **19.95x smaller** |
| `--version` (median) | 11.11 ms | 0.43 ms | **25.64x faster** |
| `--help` (median) | 11.20 ms | 0.42 ms | **26.39x faster** |
| `--diagnose` (median) | 12.03 ms | 0.52 ms | **23.13x faster** |
| `setup --json` (median) | 11.07 ms | 0.52 ms | **21.42x faster** |

### Micro-Benchmarks (release)

| Benchmark | Go | Blood | Notes |
|---|---:|---:|---|
| `permissions.evaluate` | 231.8 ns/op (2 allocs, 128 B) | 352.0 ns/op (10 allocs, 944 B) | Go receives pre-parsed `map[string]any`; Blood parses raw JSON per call |
| `loop.run_query_2turn` | 9,596 ns/op (72 allocs, 7,217 B) | 747.5 ns/op (36 allocs, 5,808 B) | **12.8x faster** without goroutine/channel spawn overhead |
| `config.parse_merge` | — | 2,299.8 ns/op (51 allocs, 7,096 B) | YAML + JSON parse & merge |
| `state.jsonl_roundtrip` | — | 2,204.9 ns/op (31 allocs, 5,208 B) | Encode + decode 2-message session |
| Determinism | — | 100/100 identical runs | `turns=2, tokens=29` |

### Test Suite Speed and Determinism

- Blood `blood test` (33/33 passed, 3 consecutive runs): `0.366s`, `0.376s`, `0.375s` (19 cached, 14 executed, 0 failed)
- Go equivalent packages (cached): `1.010s`

## Key Architectural Learnings for Go Backport

1. **Read-only host boundary (`ReadOnlyHost`)**: Making `--diagnose` and read-only `setup` take a strictly read-only interface guarantees at compile time they cannot write disk or exec subprocesses.
2. **Effect-injected loop (`LlmProvider`, `ToolRuntime`, `ApprovalGate`, `CancelToken`, `EventSink`, `AuditLog`)**: Running a 2-turn loop synchronously with injected interfaces eliminates per-query goroutine/channel setup (~12.8x lower overhead in mock/deterministic tests) and makes fail-closed auditing and cancellation trivial to verify.
3. **Zero-orphan repetition settlement**: Blood's explicit `RepetitionDecision` enum makes "settle every pending call before returning BlockingLimit" impossible to skip on early returns.
4. **Pre-parsed tool input for permission matching**: Keep permission evaluation operating on structured/pre-parsed fields (Go's advantage: 232 ns / 2 allocs vs 352 ns / 10 allocs when re-parsing JSON).
