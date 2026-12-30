# Environment Variables

All variables accept an `AGENT_HARNESS_*` prefix aliasing (e.g.
`AGENT_HARNESS_PROVIDER`), with `AH_*` taking precedence. Environment values
override every config file layer.

- `AH_PROVIDER`: local, ollama, flm, openrouter, openai, anthropic, fireworks, nvidia, omniroute
- `AH_RUNTIME`: llama.cpp, ollama, or another local runtime label
- `AH_MODEL`: model identifier
- `AH_MODEL_PATH`: local GGUF path when using a local runtime
- `AH_ENDPOINT_URL`: OpenAI-compatible API base URL
- `AH_CONTEXT_LENGTH`: model context window
- `AH_TEMPERATURE`: sampling temperature
- `AH_MAX_TOKENS`: maximum response tokens
- `AH_WORKSPACE_PATH`: repository workspace path
- `AH_LOCAL_SERVER_COMMAND`: command users should run for the local server
- `AH_API_KEY`: API key (not needed for local or ollama)
- `AH_PERMISSION_MODE`: read-only, workspace-write, danger-full-access
- `AH_PERSONA`: default persona (developer, designer, pm, scientist, explorer)
- `AGENT_HARNESS_SEARCH_ENDPOINT` enables the built-in web search tool.
  Supply a trusted SearXNG search URL that accepts JSON, such as
  `https://search.example.org/search`. Queries go to that service even with
  local inference. No endpoint is selected by default. Use `/diagnose` to
  see availability. No `AH_*` alias for this setting; use the full
  `AGENT_HARNESS_SEARCH_ENDPOINT` name. Direct page reads use `web_fetch` and
  contact the requested site. Headless `ask` has no tools.
- `AGENT_HARNESS_ALLOW_PRIVATE_FETCH`: set to `1` to let both web tools reach
  loopback, private, and link-local hosts (off by default; needed for tests
  and local documentation servers). Guarded fetches connect directly and
  ignore `HTTP_PROXY`/`HTTPS_PROXY`, because a proxy can forward a redirect
  to a private address; opting in restores proxy support
- `AGENT_HARNESS_REDUCED_MOTION`: set to `1` to hold the interface still
  (no shimmer, no movement); `reduced_motion: true` in settings does the
  same. The information stays, only the motion goes
- `AH_LOOP_TRACK`: set to `1` to show the Ask/Plan/Review/Try beat track
  above the composer; `loop_track: true` in settings does the same. Off by
  default — the live turn phase rides on the Agent header. It is a Labs
  flag: every Labs entry in `internal/core/config/labs.go` reads its own
  `AH_*` variable (or the `AGENT_HARNESS_*` spelling), and a set variable
  pins the flag for the session without being saved
- `OLLAMA_HOST`: Ollama server URL for the fallback Ollama scripts
- `AGENT_HARNESS_EVENT_LOG`: opt-in JSONL observation log for real TUI
  journeys. Requires a new destination; creates it with mode 0600 on Unix (Windows uses directory ACLs). Includes
  conversation/tool text. Used by `evals/runners/interactive.py run --unattended`; see
  `evals/README.md`. No `AH_*` alias for this observation-only setting

Advanced settings (e.g. `AGENT_HARNESS_CONFIG_HOME`) are read by
`internal/core/config/`. The config home holds `settings.json`, the
encrypted `credentials.enc`, and its `master.key`; pointing it at a profile
(`AGENT_HARNESS_CONFIG_HOME`, else `XDG_CONFIG_HOME/agent-harness`, else
`~/.config/agent-harness`) carries those credentials with it.
