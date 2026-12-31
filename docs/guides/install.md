# Installation Guide

Installation instructions for Agent Harness (`v0.5.1`, std-only Blood).

## Quick Install

### Universal Installer (Linux / macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/BA-CalderonMorales/agent-harness/main/scripts/install.sh | bash
```

For a user-owned install directory:

```bash
curl -fsSL https://raw.githubusercontent.com/BA-CalderonMorales/agent-harness/main/scripts/install.sh | bash -s -- --dir "$HOME/.local/bin"
agent-harness --version
```

The installer leaves settings and sessions in place. Append `--version vX.Y.Z`
to install a specific release tag.

## Release Archives

Pre-built release archives are published for:

- **Linux AMD64**: `agent-harness-linux-amd64.tar.gz`
- **macOS ARM64**: `agent-harness-darwin-arm64.tar.gz`

```bash
# Linux AMD64 example
curl -L -o agent-harness.tar.gz \
  https://github.com/BA-CalderonMorales/agent-harness/releases/latest/download/agent-harness-linux-amd64.tar.gz
tar -xzf agent-harness.tar.gz
mkdir -p ~/.local/bin
mv agent-harness-linux-amd64 ~/.local/bin/agent-harness
chmod +x ~/.local/bin/agent-harness
```

## Build from Source

### Prerequisites

- Blood `0.0.26+` (`curl -fsSL https://blood-lang.org/install.sh | sh`)
- On Linux: Clang 16+ (`clang`), `curl`, and `xz-utils`
- `make` and `git`

### Build and Install

```bash
git clone https://github.com/BA-CalderonMorales/agent-harness.git
cd agent-harness

make verify      # structure gate + check + tests
make build       # release binary at ./build/agent-harness
make install     # install agent-harness + ah symlink to ~/.local/bin
```

Override the install location with `make install INSTALL_DIR=/usr/local/bin`.

## Docker

Release tags publish `linux/amd64` and `linux/arm64` images to GHCR:

```bash
docker build -t agent-harness:latest .
docker run -it --rm -v "$(pwd)":/workspace agent-harness:latest
```

The image runs as the unprivileged `sandbox` user (uid 1000) with `/workspace`
as its working directory. See [OpenShell](openshell.md) for optional
kernel-enforced sandboxing.

## Post-Installation

Verify the binary and inspect resolved configuration, hardware fit, and web
search readiness:

```bash
agent-harness --version
agent-harness --diagnose
```

Configuration and data directories:

- **Project config**: `./agent-harness.yml`
- **User settings**: `~/.config/agent-harness/settings.json`
- **Sessions**: `~/.local/share/agent-harness/sessions/`
- **Projects**: `~/.local/share/agent-harness/projects.json`
- **Local overrides**: `./.agent-harness/settings.local.json`

`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `AGENT_HARNESS_CONFIG_HOME`, and
`AGENT_HARNESS_DATA_HOME` override these roots.

## Legacy Go Builds

The final Go implementation (`v0.4.8`, including the historical Android/Termux
code) is preserved in git history at tag `v0.4.8`.
