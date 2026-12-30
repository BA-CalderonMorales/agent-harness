# Six local models on AMD Ryzen AI

December 2026 · Ryzen AI 7 PRO 350 NPU · Lemonade 2026.52.0 · FastFlowLM 1.0.17

**For quick edits**, try DFlash2 4B. **For precise tool instructions**, try Ornith.
**For short explanations**, try Qwen 9B. These are starting points from one machine.
All six models greeted without tools and eventually passed the same four Python tests.

| Lemonade ID | Download | Coding | ML reply | What the tests missed |
|---|---:|---:|---:|---|
| qwen3.5-dflash2-4b-FLM | 3.9 GB | 27.4 / 32.5 s | 2.39 s | Targeted the test module. Same ML answer as standard 4B. |
| qwen3.5-4b-FLM | 3.2 GB | 46.9 s | 3.07 s | Corrected a failing edit and reran the tests. |
| qwen3.5-2b-FLM | 1.9 GB | 25.6 s | 3.25 s | Added a broken script entry point and recommended scaling before splitting. |
| ornith1.5-9b-FLM | 7.6 GB | 43.8 s | 14.58 s | Ran the exact test command on the first edit. Exceeded the two-sentence limit. |
| qwen3.5-9b-FLM | 7.6 GB | 52.2 s | 5.39 s | Clear logistic regression and training-only scaling advice. |
| gemma4-it-12b-FLM | 8.7 GB | 81.8 s | 9.07 s | Concise code. Recovered from a denied task list request. Used python3. |

## Try it on your machine

Run from the checkout with Lemonade running. Choose an installed ID and leave room
for context, the runtime and other apps. Download sizes are approximate. If a model
is slow or fails to load, try a smaller one before increasing context.

```sh
make build
export AH_PROVIDER=lemonade AH_ENDPOINT_URL=http://127.0.0.1:13305/v1
./build/agent-harness setup --models
export AH_MODEL=qwen3.5-dflash2-4b-FLM
python3 evals/run.py run greeting coding --model "$AH_MODEL" --unattended --timeout 110
./build/agent-harness setup --test
time ./build/agent-harness ask 'In two short sentences, choose a baseline algorithm to predict whether a user will cancel using age and monthly spend. Explain why and how to scale features without data leakage.'
```

Follow the [isolation and review instructions](README.md) for unattended runs.
Check that the agent reads both files, edits only names.py, runs the tests and reports
the real result. For the explanation, look for a binary classifier and a scaler fit
only on training data. Random forests generally do not need scaling.

Coding time covers the TUI task after greeting, with 8,192 context and temperature
0.2. ML time covers one warm headless request. Some downloads overlapped early
runs. Treat these as observations, not stable rankings. The first Qwen 9B attempt
stalled on overlapping approval dialogs. The rerun finished after serialization.
The first DFlash2 stream reordered text. After fixing the timer listener, the
second stream matched the final answer. These harness issues are separate from
model quality. The broader [baseline](baseline.md) uses different cases.
