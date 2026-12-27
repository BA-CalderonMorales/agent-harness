# Installation Guide

Complete installation instructions for agent-harness on all supported platforms.

---

## Table of Contents

- [Quick Install](#quick-install)
- [Updating](#updating)
- [Linux](#linux)
- [macOS](#macos)
- [Windows](#windows)
- [Termux (Android)](#termux-android)
- [Docker](#docker)
- [Build from Source](#build-from-source)
- [Post-Installation](#post-installation)
- [Troubleshooting](#troubleshooting)

---

## Quick Install

### Universal Installer (Linux/macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/BA-CalderonMorales/agent-harness/main/scripts/install.sh | bash
```

Android: read the [Termux policy](#termux-android) and
[dedicated app direction](../os/android.md) before attempting a native build.

---

## Updating

Run the installer again to replace the binary with the latest published release.
Use the same installation directory as before (`command -v agent-harness` shows
which binary your shell runs). For a user-owned install:

```bash
curl -fsSL https://raw.githubusercontent.com/BA-CalderonMorales/agent-harness/main/scripts/install.sh | bash -s -- --dir "$HOME/.local/bin"
agent-harness --version
```

Keep `~/.local/bin` on your `PATH`. For the default `/usr/local/bin` install,
rerun the Quick Install command. Native Termux builds follow the
[Termux policy](#termux-android).
Close Agent-Harness before updating and reopen it afterward.

The binary installer leaves settings, credentials, and sessions in place. You
do not need to delete configuration or repeat onboarding. To install a specific
published version, append `--version vX.Y.Z` to the installer arguments.

For a source checkout, keep personal configuration in your user settings or
ignored `.agent-harness/settings.local.json`. Fetch and check out the desired
release tag, then run `make install`; keep your own code changes on a separate
branch so updating does not require overwriting them.

## Linux

### AMD64 (x86_64)

```bash
# Download latest release
curl -L -o agent-harness.tar.gz \
  https://github.com/BA-CalderonMorales/agent-harness/releases/latest/download/agent-harness-linux-amd64.tar.gz

# Extract
tar -xzf agent-harness.tar.gz

# Install to /usr/local/bin
sudo mv agent-harness-linux-amd64 /usr/local/bin/agent-harness
sudo chmod +x /usr/local/bin/agent-harness

# Or install to ~/.local/bin
mkdir -p ~/.local/bin
mv agent-harness-linux-amd64 ~/.local/bin/agent-harness
chmod +x ~/.local/bin/agent-harness
```

### ARM64 (aarch64)

```bash
# Download latest release
curl -L -o agent-harness.tar.gz \
  https://github.com/BA-CalderonMorales/agent-harness/releases/latest/download/agent-harness-linux-arm64.tar.gz

# Extract and install
tar -xzf agent-harness.tar.gz
sudo mv agent-harness-linux-arm64 /usr/local/bin/agent-harness
sudo chmod +x /usr/local/bin/agent-harness
```

### Package Managers

**Coming soon:**
- AUR (Arch Linux)
- Homebrew (Linux)
- Snap

---

## macOS

### Intel (AMD64)

```bash
# Download latest release
curl -L -o agent-harness.tar.gz \
  https://github.com/BA-CalderonMorales/agent-harness/releases/latest/download/agent-harness-darwin-amd64.tar.gz

# Extract and install
tar -xzf agent-harness.tar.gz
sudo mv agent-harness-darwin-amd64 /usr/local/bin/agent-harness
sudo chmod +x /usr/local/bin/agent-harness
```

### Apple Silicon (ARM64)

```bash
# Download latest release
curl -L -o agent-harness.tar.gz \
  https://github.com/BA-CalderonMorales/agent-harness/releases/latest/download/agent-harness-darwin-arm64.tar.gz

# Extract and install
tar -xzf agent-harness.tar.gz
sudo mv agent-harness-darwin-arm64 /usr/local/bin/agent-harness
sudo chmod +x /usr/local/bin/agent-harness
```

### Homebrew (Coming Soon)

```bash
# Will be available once Homebrew formula is accepted
brew install agent-harness
```

---

## Windows

### PowerShell (Recommended)

```powershell
# Download latest release
Invoke-WebRequest -Uri "https://github.com/BA-CalderonMorales/agent-harness/releases/latest/download/agent-harness-windows-amd64.exe.zip" -OutFile "agent-harness.zip"

# Extract
Expand-Archive -Path "agent-harness.zip" -DestinationPath "$env:USERPROFILE\bin"

# Add to PATH (if not already done)
[Environment]::SetEnvironmentVariable("Path", "$env:Path;$env:USERPROFILE\bin", "User")
```

### Manual Install

1. Download the appropriate `.zip` file from [releases](https://github.com/BA-CalderonMorales/agent-harness/releases)
2. Extract to a folder (e.g., `C:\Program Files\agent-harness`)
3. Add the folder to your PATH environment variable

---

## Termux (Android)

Starting with Agent-Harness 0.4.0, native Termux builds are best-effort,
not a first-class release target. A Termux installation that cannot provide
the Go version required by the selected release's `go.mod` is unsupported
for that release. The current requirement is Go 1.26.10 or newer. Do not
lower it to accommodate a delayed Termux package.

This policy follows the release's toolchain requirement rather than a
Termux app version: the app version alone does not establish which Go
compiler is installed. No specific Termux version is certified here.
Earlier Agent-Harness releases retain their historical validation status;
this policy does not promise continued maintenance or security backports
for them. Downgrading is not the recommended workaround.

The Android product goal is a [dedicated app](../os/android.md), with no APK or
release date available yet. Native Termux compatibility does not block
0.4.0 releases. Existing portability code and helper scripts remain for
contributors, without a device-compatibility guarantee.

### Experimental source builds

Check `go version` against the selected release's `go.mod` before using
`scripts/install-termux.sh` or building manually. Those helpers are not a
supported update channel. Build from a chosen release tag with a compatible
Android Go toolchain; desktop Linux release binaries are not an Android
installation path.

Using a phone terminal to SSH into a supported development host is a
separate workflow: Agent-Harness runs on that host. It does not establish
native Android support or provide the planned Android app.


## Docker

### Published Images

Release tags publish `linux/amd64` and `linux/arm64` images to GHCR. Use the
release tag (`0.3.40`), the minor tag (`0.3`), or `latest`:

```bash
docker pull ghcr.io/ba-calderonmorales/agent-harness:0.3.40

# Run interactively
docker run -it --rm \
  -v $(pwd):/workspace \
  -e OPENROUTER_API_KEY=$OPENROUTER_API_KEY \
  ghcr.io/ba-calderonmorales/agent-harness:0.3.40
```

The image runs as the unprivileged `sandbox` user (uid 1000) with
`/workspace` as the working directory. Host files you mount must be readable
and writable by that uid. For a kernel-enforced boundary rather than plain
container isolation, see [Running under OpenShell](openshell.md).

### Building Your Own Image

```bash
# Clone the repository
git clone https://github.com/BA-CalderonMorales/agent-harness.git
cd agent-harness

# Build the image
docker build -t agent-harness:latest .

# Run
docker run -it --rm -v $(pwd):/workspace agent-harness:latest
```

### Docker Compose

Create a `docker-compose.yml`:

```yaml
version: '3.8'

services:
  agent-harness:
    image: ghcr.io/ba-calderonmorales/agent-harness:latest
    volumes:
      - .:/workspace
      - ~/.config/agent-harness:/home/sandbox/.config/agent-harness
      - ~/.local/share/agent-harness:/home/sandbox/.local/share/agent-harness
    environment:
      - OPENROUTER_API_KEY=${OPENROUTER_API_KEY}
    working_dir: /workspace
    stdin_open: true
    tty: true
```

Run with:
```bash
docker-compose run --rm agent-harness
```

---

## Build from Source

### Prerequisites

- Go 1.26.10 or later (the current patch on the 1.26 line; the
  standard-library advisories this build avoids are fixed by 1.26.10)
- Git

### Build

```bash
# Clone the repository
git clone https://github.com/BA-CalderonMorales/agent-harness.git
cd agent-harness

# Build
go build -o agent-harness ./cmd/agent-harness

# Or install to $GOPATH/bin
go install ./cmd/agent-harness
```

### Cross-Compilation

```bash
# Build for Linux AMD64
GOOS=linux GOARCH=amd64 go build -o agent-harness-linux-amd64 ./cmd/agent-harness

# Build for macOS ARM64
GOOS=darwin GOARCH=arm64 go build -o agent-harness-darwin-arm64 ./cmd/agent-harness

# Build for Windows AMD64
GOOS=windows GOARCH=amd64 go build -o agent-harness-windows-amd64.exe ./cmd/agent-harness
```

---

## Post-Installation

### Verify Installation

```bash
agent-harness --version
```

### First Run Setup

agent-harness is local-first. A cloned repo includes `agent-harness.yml`,
which points to a local OpenAI-compatible `llama.cpp` server and the intended
default DeepReinforce Ornith-1.0 GGUF model.

Before chatting, start the configured local model server:

```bash
llama-server -m ./models/ornith-1.0-9b-Q4_K_M.gguf -c 8192 --host 127.0.0.1 --port 8080
```

Then run:

```bash
agent-harness --diagnose
agent-harness
```

Hosted providers remain available. Use `/login` in the TUI, or set
`AH_PROVIDER`, `AH_MODEL`, and `AH_API_KEY`. Remote credentials are encrypted
with AES-256-GCM and stored at `~/.config/agent-harness/credentials.enc` with
0600 permissions.

See [Local Model Setup](local-models.md) for model download and YAML details.

### Configuration Directory

agent-harness uses the following directories:

- **Root config**: `./agent-harness.yml`
- **Config**: `~/.config/agent-harness/settings.json`
- **Credentials**: `~/.config/agent-harness/credentials.enc`
- **Sessions**: `~/.local/share/agent-harness/sessions/`
- **Skills**: `./.agent-harness/skills/`
- **Local Config**: `./.agent-harness/settings.local.json`

`XDG_CONFIG_HOME` and `XDG_DATA_HOME` change the corresponding roots.
`AGENT_HARNESS_CONFIG_HOME` and `AGENT_HARNESS_DATA_HOME` override the complete
application paths. The credential store follows the config home, so a profile
carries its own keys. Existing settings, sessions, and credentials in
`~/.agent-harness` migrate at startup; unknown files remain in place.

---

## Troubleshooting

### Permission Denied

If you get a "permission denied" error:

```bash
# Make sure the binary is executable
chmod +x /path/to/agent-harness

# Or use sudo for system-wide installation
sudo mv agent-harness /usr/local/bin/
```

### Command Not Found

If `agent-harness` is not in your PATH:

```bash
# Check if it's installed
which agent-harness

# If not found, add to PATH
export PATH="$HOME/.local/bin:$PATH"

# Or for system-wide
export PATH="/usr/local/bin:$PATH"
```

### Credential Encryption Issues

If you forget your master password:

```bash
# Remove the encrypted credentials
rm ~/.config/agent-harness/credentials.enc

# Run setup again
agent-harness
```

### API Key Not Working

1. Verify your API key is correct
2. Check that you have credits/quota with your provider
3. Try setting the environment variable directly:
   ```bash
   export AH_PROVIDER="openrouter"
   export AH_API_KEY="sk-or-v1-..."
   agent-harness
   ```

### Local Model Not Responding

1. Run `agent-harness --diagnose` and confirm `Provider: local`
2. Confirm `endpoint_url` matches your local server
3. Check that the server exposes `/v1/chat/completions`
4. Confirm `model_path` points to an existing GGUF file

### Getting Help

```bash
# Show help
agent-harness --help

# Show version
agent-harness --version

# Run with verbose output
agent-harness --verbose
```

---

## Uninstallation

### Remove Binary

```bash
# If installed to /usr/local/bin
sudo rm /usr/local/bin/agent-harness

# If installed to ~/.local/bin
rm ~/.local/bin/agent-harness
```

### Remove Configuration

```bash
# Remove all configuration and sessions
rm -rf ~/.agent-harness
```

### Remove Project Settings

```bash
# Remove project-specific settings
rm -rf ./.agent-harness
```
