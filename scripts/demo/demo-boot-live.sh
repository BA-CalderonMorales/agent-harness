#!/usr/bin/env bash
# Record a real local turn without showing the operator's projects or sessions.
set -euo pipefail
unset NO_COLOR CLICOLOR
export TERM=xterm-256color COLORTERM=truecolor
binary="$PWD/build/agent-harness"
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
export HOME="$scratch" XDG_DATA_HOME="$scratch/data"
export AGENT_HARNESS_CONFIG_HOME="$scratch/config" AH_SESSION_DIR="$scratch/sessions"
export AH_PROVIDER=lemonade AH_MODEL=qwen3.5-dflash2-4b-FLM
export AH_ENDPOINT_URL=http://127.0.0.1:13305/v1 AH_PERMISSION_MODE=read-only
mkdir "$scratch/weather-station"
cd "$scratch/weather-station"
git init -q -b main
printf 'package main\n\nfunc fahrenheit(c float64) float64 {\n    return c * 9 / 5 + 32\n}\n' > convert.go
"$binary" "$@"
