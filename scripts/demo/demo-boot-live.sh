#!/usr/bin/env bash
# Record a real local v0.5.0 session without exposing personal projects or sessions.
set -euo pipefail
unset NO_COLOR CLICOLOR
export TERM=xterm-256color COLORTERM=truecolor

project_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
binary="$project_root/build/agent-harness"

scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT

export HOME="$scratch"
export XDG_CONFIG_HOME="$scratch/xdg-config"
export XDG_DATA_HOME="$scratch/xdg-data"
export AGENT_HARNESS_CONFIG_HOME="$scratch/config"
export AGENT_HARNESS_DATA_HOME="$scratch/data"
export AH_SESSION_DIR="$scratch/sessions"
export AGENT_HARNESS_SESSION_DIR="$scratch/sessions"
export AH_PROVIDER=lemonade
export AH_RUNTIME=lemonade
export AH_MODEL=qwen3.5-dflash2-4b-FLM
export AH_ENDPOINT_URL=http://127.0.0.1:13305/v1
export AH_PERMISSION_MODE=read-only

mkdir -p "$scratch/config" "$scratch/data" "$scratch/sessions" "$scratch/weather-station"

cat > "$scratch/config/settings.json" <<'JSON'
{
  "provider": "lemonade",
  "runtime": "lemonade",
  "model": "qwen3.5-dflash2-4b-FLM",
  "endpoint_url": "http://127.0.0.1:13305/v1",
  "context_length": 16384,
  "max_tokens": 4096,
  "temperature": 0.0,
  "execution_mode": "interactive",
  "permission_mode": "read-only",
  "theme": "catppuccin"
}
JSON

cat > "$scratch/data/projects.json" <<'JSON'
{
  "projects": [
    {
      "id": "weather-station",
      "name": "Weather Station",
      "description": "On-device temperature conversion and sensor helpers",
      "created_at": "2026-12-30T12:00:00Z",
      "updated_at": "2026-12-30T12:00:00Z",
      "session_ids": []
    }
  ]
}
JSON

cd "$scratch/weather-station"
git init -q -b main
cat > convert.py <<'PY'
def fahrenheit(c: float) -> float:
    return c * 9 / 5 + 32
PY

"$binary" "$@"
