#!/usr/bin/env bash
# Build the Agent Harness Android app.
# Usage: scripts/android/build.sh [debug|release]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
MODE="${1:-debug}"

if [[ "$MODE" != "debug" && "$MODE" != "release" ]]; then
  echo "usage: $0 [debug|release]" >&2
  exit 2
fi

if [[ -z "${JAVA_HOME:-}" && -d "$HOME/.local/jdk" ]]; then
  export JAVA_HOME="$HOME/.local/jdk"
fi
if [[ -n "${JAVA_HOME:-}" ]]; then
  export PATH="$JAVA_HOME/bin:$PATH"
fi
if ! command -v java >/dev/null 2>&1; then
  echo "JDK 17 or newer is required. Set JAVA_HOME or put java on PATH." >&2
  exit 1
fi

cd "$ROOT/android"

SDK_CANDIDATE="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}"
if [[ -z "${ANDROID_HOME:-}" && -d "$SDK_CANDIDATE" ]]; then
  export ANDROID_HOME="$SDK_CANDIDATE"
fi
if [[ ! -f local.properties && -n "${ANDROID_HOME:-}" && -d "${ANDROID_HOME}" ]]; then
  printf 'sdk.dir=%s\n' "$ANDROID_HOME" > local.properties
fi

if [[ "$MODE" == "debug" && -n "$(command -v android || true)" ]]; then
  android build
else
  if [[ "$MODE" == "release" ]]; then
    ./gradlew bundleRelease --console=plain
  else
    ./gradlew assembleDebug --console=plain
  fi
fi

echo "Debug APK: android/build/outputs/apk/debug/AgentHarness-debug.apk"
echo "Release AAB: android/build/outputs/bundle/release/AgentHarness-release.aab"
