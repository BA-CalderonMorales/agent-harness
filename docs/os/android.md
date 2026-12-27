# Android app

The dedicated Agent Harness Android app lives in [`android/`](../../android).
It runs the Go core on the phone, behind a native WebView shell. People do
not need Termux, a terminal emulator, or a Go toolchain on the device.

The app builds in this repository as a debug APK and a release AAB. It is
**not published on Google Play yet**. Emulator validation is recorded below;
physical-device validation and signing are still required before release.

## Execution mode

- **On-device core.** Gradle cross-compiles `cmd/agent-harness` as a PIE
  executable for each ABI and packages it as `jniLibs/<abi>/libagent-harness.so`.
  `ServerRuntime` starts that file inside the app process sandbox with:
  `serve --addr 127.0.0.1:0 --token <random> --workspace <filesDir>/workspace --platform android --exit-on-stdin`.
- **Local API and UI.** The Go server exposes a token-protected loopback HTTP
  and SSE API plus the embedded mobile client from
  `internal/interface/mobileweb`. The WebView loads
  `http://127.0.0.1:<port>/?token=...`.
- **Workspace.** Tools run on the device inside the app-private
  `<filesDir>/workspace` folder. Shell commands run in the app sandbox, not on
  a development host. No shared storage permission is requested.
- **Credentials and settings.** Config, sessions, logs, and the credential
  store use app-private folders under `<filesDir>`. `allowBackup` is false.
  API keys never appear in `/api/state` and are not logged.
- **Inference.** The app does not bundle a model runtime. Use a hosted
  provider API key, or point a local provider at an OpenAI-compatible server
  on the same Wi-Fi network (for example `http://192.168.1.20:8080/v1`).
  A phone cannot reach `127.0.0.1` on a computer; on a fresh Android install
  the app marks the loopback default as not ready and opens the Connect sheet.
- **Lifecycle.** The server belongs to the app process. Android force-stop
  kills both processes. The next launch starts a new server on a new port and
  resumes the last saved session. There is no background service and the app
  does not promise work while it is closed.
- **Trust boundary.** The server binds loopback only, requires a random token
  for `/api/*`, sends CSP and no-sniff headers, and blocks WebView navigation
  away from localhost. Cleartext traffic is enabled for loopback and LAN model
  servers. Debug builds enable WebView inspection; release builds do not.

## Main files

| Path | Role |
| --- | --- |
| `android/src/main/kotlin/.../HarnessApp.kt` | Starts the runtime on app creation. |
| `android/src/main/kotlin/.../ServerRuntime.kt` | Executes the Go binary, reads `AH_SERVE_URL`, keeps pipes drained, reports startup errors. |
| `android/src/main/kotlin/.../MainActivity.kt` | Edge-to-edge WebView shell, loading and error overlays, back handling. |
| `android/build.gradle.kts` | Single-module Android build; `buildGoBinaries` cross-compiles both ABIs. |
| `cmd/agent-harness/serve*.go` | Loopback server, SSE turn bridge, approvals, questions, providers, settings, sessions, logs. |
| `internal/interface/mobileweb/` | Embedded mobile UI: Chat, Sessions, Logs, Settings, approval and question sheets. |

## Prerequisites

- JDK 17 or newer (JDK 21 was used).
- Android SDK with platform 36 and build-tools. The Android CLI
  (`android sdk install platforms/android-36 build-tools/36.1.0`) or Android
  Studio can install these.
- Android NDK (for example `android sdk install ndk/29.0.14206865`). The Go
  runtime is built with cgo so DNS lookups use Android's resolver. Without
  an NDK, the build falls back to pure Go, but name resolution may fail on a
  device.
- Go toolchain from `go.mod` on `PATH`.

## Build and sideload

From the repository root:

```bash
scripts/android/build.sh          # debug APK
scripts/android/build.sh release  # release AAB
```

Or use the Android CLI directly:

```bash
cd android
android build
# Output: android/build/outputs/apk/debug/AgentHarness-debug.apk
adb install -r build/outputs/apk/debug/AgentHarness-debug.apk
```

`./gradlew assembleDebug` does the same debug build. The script and Gradle
create `android/local.properties` with `sdk.dir` when one is missing and an SDK
is found at `ANDROID_HOME`, `ANDROID_SDK_ROOT`, or `~/Android/Sdk`.

The desktop server can also run on its own:

```bash
go run ./cmd/agent-harness serve --addr 127.0.0.1:8080 --workspace .
```

Open the printed `AH_SERVE_URL` in a browser. Desktop mode marks loopback local
providers as ready; the phone marks the fresh loopback default as not ready.

## Signing and Google Play

For local use, install the debug APK. For Google Play internal testing or
production, create an upload keystore once and keep it out of git:

```bash
keytool -genkeypair -v -keystore ~/agent-harness-upload.jks \
  -alias agent-harness -keyalg RSA -keysize 2048 -validity 10000
```

Add `android/keystore.properties` (gitignored):

```properties
AGENT_HARNESS_KEYSTORE_FILE=/absolute/path/to/agent-harness-upload.jks
AGENT_HARNESS_KEYSTORE_PASSWORD=change-me
AGENT_HARNESS_KEY_ALIAS=agent-harness
AGENT_HARNESS_KEY_PASSWORD=change-me
```

Build the signed bundle and upload
`android/build/outputs/bundle/release/AgentHarness-release.aab` to Play
Console (Internal testing first):

```bash
scripts/android/build.sh release
```

Application id: `com.bacalderonmorales.agentharness`. Initial version:
`0.1.0` (version code `1`). Play Console account setup, app review, content
declarations, and the first upload need the account owner. Never commit a
keystore or its passwords. Without signing properties, `bundleRelease`
builds an unsigned bundle; configure an upload key before uploading.

## Validation status

Tested on the Android emulator `medium_phone` (Android 16 / API 36, x86_64):

- Debug APK install, launch, Go runtime execution from `nativeLibraryDir`,
  WebView load, and launcher icon.
- Fresh-install setup state, provider connect sheet, LAN/loopback validation,
  and model list fetch over HTTPS (DNS resolved; OpenAI returned 401 for a
  deliberately invalid test key).
- Streaming chat, markdown and code blocks, tool card, workspace file write
  after **Approve once**, question sheet with option answer, and **Stop**
  cancellation.
- Sessions, Logs, and Settings tabs; screen rotation to landscape; back from
  Chat; force-stop and relaunch with session restore.
- `android build` (debug APK) and `./gradlew bundleRelease` (AAB build).

Not yet validated on a physical device:

- Soft keyboard entry and IME resize (the emulator used a hardware keyboard
  and only showed a compact IME toolbar).
- Network loss and recovery during a turn, and mid-turn process death.
- Real Wi-Fi connection to a LAN model server, cellular-only networks, and
  battery or background behavior.
- 16 KB page-size devices, multiple Android versions below API 36, screen
  readers, and other OEM WebViews.
- Signing with a real upload key, Play Console internal testing, and store
  review.

Validate these items on physical devices before a public release. Keep this
section and the README status current as evidence arrives.
