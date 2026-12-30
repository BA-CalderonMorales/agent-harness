.PHONY: help build test mutation-test run clean install fmt lint release release-dry-run verify-structure verify complexity smoke-lemonade smoke-record blood-build blood-run blood-check blood-test blood-verify blood-bench blood-ask blood-agent blood-setup blood-diagnose blood-install blood-clean

BINARY_NAME := agent-harness
BUILD_DIR := ./build
RUN_ARGS ?=
MUTATION_TARGETS ?=
COMPLEXITY_ARGS ?=
RELEASE_ARGS ?=

ifeq ($(OS),Windows_NT)
# PowerShell can invoke native GNU Make without adding Git's Unix tools to
# the user's PATH. GIT_BASH_ROOT can override a nonstandard Git install.
GIT_WINDOWS_EXE := $(subst \,/,$(shell where.exe git.exe))
GIT_BASH_ROOT ?= $(subst /cmd/git.exe,,$(GIT_WINDOWS_EXE))
SHELL := $(GIT_BASH_ROOT)/bin/bash.exe
export PATH := $(GIT_BASH_ROOT)/usr/bin;$(PATH)
BINARY_NAME := agent-harness.exe
TEST_GUARD := powershell.exe -NoProfile -File scripts/verify/memguard.ps1
else
TEST_GUARD := bash scripts/verify/memguard.sh
endif

# Leave room for compilers and the OS on an 8GB development machine.
# These soft Go runtime limits remain configurable through the environment.
export GOMEMLIMIT ?= 2GiB
export GOGC ?= 100

# Hard RSS ceiling for test runs. GOMEMLIMIT is soft — a live-heap leak
# walks straight past it (tui.test did, twice) — so the memguard kills
# the run before the kernel's OOM killer takes the host.
MEMGUARD_MB ?= 8192
MAIN_PKG := ./cmd/agent-harness

# Std-only Blood port (feat/blood-rewrite).
BLOOD_DIR := ./blood
BLOOD_BINARY_NAME := agent-harness-blood
BLOOD_BINARY := $(BUILD_DIR)/$(BLOOD_BINARY_NAME)
BLOOD ?= $(shell command -v blood 2>/dev/null || echo $(HOME)/.blood/bin/blood)
BLOOD_BUILD_FLAGS ?= --release
BLOOD_INSTALL_DIR ?= $(HOME)/.local/bin
PROMPT ?=
BLOOD_SRCS := $(shell find $(BLOOD_DIR)/src -name '*.blood' 2>/dev/null) $(BLOOD_DIR)/package.blood

# VERSION comes from git. The release tag on main is the only place a
# version lives, and git describe reports how far a build sits from it:
# v0.4.2 on the tag itself, v0.4.2-3-gabc1234 three commits later, and a
# -dirty suffix for uncommitted changes. Outside a git checkout it is dev.
VERSION := $(shell git describe --tags --match 'v[0-9]*' --always --dirty 2>/dev/null || echo dev)
GIT_TAG := $(shell git describe --tags --exact-match 2>/dev/null || echo none)
BUILD_TIME := $(shell date -u +%Y-%m-%d_%H:%M:%S)
GIT_SHA := $(shell git rev-parse --short HEAD)
LDFLAGS := -s -w -X main.Version=$(VERSION) -X main.GitTag=$(GIT_TAG) -X main.BuildTime=$(BUILD_TIME) -X main.GitSHA=$(GIT_SHA)

help:
	@printf 'Agent Harness make targets\n\n'
	@printf '  make run            Build (if stale) and run the built binary\n'
	@printf '  make build          Build %s with git version metadata\n' "$(BINARY_NAME)"
	@printf '  make test           Run the full Go test suite\n'
	@printf '  make mutation-test  Run mutation tests for behavior-critical packages\n'
	@printf '  make lint           Run golangci-lint across the repo\n'
	@printf '  make fmt            Format all Go packages\n'
	@printf '  make install        Install %s and the ah shortcut into GOPATH/GOBIN\n' "$(BINARY_NAME)"
	@printf '  make clean          Remove build artifacts\n'
	@printf '  make release        Tag origin/main as the next version and push it\n'
	@printf '  make release-dry-run  Show the next version and its commits, change nothing\n'
	@printf '  make verify         Run structure check and the full Go test suite\n'
	@printf '  make complexity     Report function and package complexity hot spots\n'
	@printf '  make smoke-lemonade Run one live turn against local Lemonade (opt-in, never CI)\n'
	@printf '  make smoke-record   Live A/B of record vs summary compaction (opt-in, never CI)\n'
	@printf '\nBlood port targets (feat/blood-rewrite)\n\n'
	@printf '  make blood-run      Build (if stale) and run the 6-tab Blood TUI\n'
	@printf '  make blood-build    Rebuild %s (%s)\n' "$(BLOOD_BINARY_NAME)" "$(BLOOD_BUILD_FLAGS)"
	@printf '  make blood-check    Run blood check in %s\n' "$(BLOOD_DIR)"
	@printf '  make blood-test     Run the Blood test suite\n'
	@printf '  make blood-verify   Check <= 400-line cap, blood check, and blood test\n'
	@printf '  make blood-bench    Run Blood release micro-benchmarks\n'
	@printf '  make blood-ask      Stream one answer (PROMPT="..." [RUN_ARGS="--json"])\n'
	@printf '  make blood-agent    Run headless agent loop (PROMPT="..." [RUN_ARGS="--yes"])\n'
	@printf '  make blood-setup    Probe server and list hardware-ranked models\n'
	@printf '  make blood-diagnose Run read-only configuration & hardware diagnostic\n'
	@printf '  make blood-install  Install %s and ahb shortcut to %s\n' "$(BLOOD_BINARY_NAME)" "$(BLOOD_INSTALL_DIR)"
	@printf '  make blood-clean    Remove %s\n' "$(BLOOD_BINARY)"

build:
	@printf '==> Building %s\n' "$(BINARY_NAME)"
	@printf '    Version:    %s\n' "$(VERSION)"
	@printf '    Git tag:    %s\n' "$(GIT_TAG)"
	@printf '    Git SHA:    %s\n' "$(GIT_SHA)"
	@printf '    Build time: %s UTC\n' "$(BUILD_TIME)"
	@mkdir -p "$(BUILD_DIR)"
	@go build -trimpath -ldflags "$(LDFLAGS)" -o "$(BUILD_DIR)/$(BINARY_NAME)" "$(MAIN_PKG)" || { \
		status=$$?; \
		printf '\n[fail] Build failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Binary ready: %s\n' "$(BUILD_DIR)/$(BINARY_NAME)"

# A release is a tag on origin/main; release.yml builds and publishes it.
# RELEASE_ARGS passes options, e.g. RELEASE_ARGS="--bump minor".
release:
	@sh scripts/release/release.sh $(RELEASE_ARGS)

release-dry-run:
	@sh scripts/release/release.sh --dry-run $(RELEASE_ARGS)

test:
	@printf '==> Running Go tests\n'
	@printf '    GOMEMLIMIT: %s (soft heap goal)\n' "$(GOMEMLIMIT)"
	@printf '    memguard:   %sMB RSS ceiling (hard OOM guard)\n' "$(MEMGUARD_MB)"
	@$(TEST_GUARD) "$(MEMGUARD_MB)" go test -v -timeout 15m ./... || { \
		status=$$?; \
		printf '\n[fail] Go tests failed with exit status %s. Review the failing package output above.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Go tests passed\n'

mutation-test:
	@printf '==> Running mutation tests\n'
	@printf '    Targets: defaults from scripts/verify/mutation-test.sh\n'
	@bash scripts/verify/mutation-test.sh $(MUTATION_TARGETS) || { \
		status=$$?; \
		printf '\n[fail] Mutation tests failed with exit status %s. Review surviving mutants or setup errors above.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Mutation tests passed\n'

run: build
	@printf '==> Starting Agent Harness\n'
	@printf '    Command: %s/%s\n\n' "$(BUILD_DIR)" "$(BINARY_NAME)"
	@$(BUILD_DIR)/$(BINARY_NAME) $(RUN_ARGS) || { \
		status=$$?; \
		printf '\n[fail] Agent Harness exited with status %s.\n' "$$status"; \
		printf '       If the app panicked, inspect the panic/output above first.\n'; \
		exit $$status; \
	}

clean:
	@printf '==> Cleaning build artifacts\n'
	@rm -rf "$(BUILD_DIR)"
	@printf '[ok] Removed %s\n' "$(BUILD_DIR)"

install:
	@printf '==> Installing %s\n' "$(BINARY_NAME)"
	@go install -trimpath -ldflags "$(LDFLAGS)" "$(MAIN_PKG)" || { \
		status=$$?; \
		printf '\n[fail] Install failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Installed %s %s\n' "$(BINARY_NAME)" "$(VERSION)"
ifneq ($(OS),Windows_NT)
	@bindir="$$(go env GOBIN)"; [ -n "$$bindir" ] || bindir="$$(go env GOPATH | cut -d: -f1)/bin"; \
	link="$$bindir/ah"; \
	if { [ ! -e "$$link" ] && [ ! -L "$$link" ]; } || [ "$$(readlink "$$link")" = "$(BINARY_NAME)" ]; then \
		ln -sfn "$(BINARY_NAME)" "$$link" && printf '[ok] Linked %s -> %s\n' "$$link" "$(BINARY_NAME)"; \
	else \
		printf '[skip] %s already exists and is not ours; ah was not linked\n' "$$link"; \
	fi && \
	sh scripts/verify/check-install-path.sh "$$bindir" "$(BINARY_NAME)"
endif

fmt:
	@printf '==> Formatting Go packages\n'
	@go fmt ./... || { \
		status=$$?; \
		printf '\n[fail] go fmt failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Go packages formatted\n'

lint:
	@printf '==> Running golangci-lint\n'
	@golangci-lint run ./... || { \
		status=$$?; \
		printf '\n[fail] Lint failed with exit status %s. Review diagnostics above.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Lint passed\n'

verify-structure:
	@printf '==> Checking file structure (<= 400 lines per source file)\n'
	@bash scripts/verify/verify-structure.sh

# Opt-in live check of the real client against a local Lemonade server.
# Needs the server running; never wired into CI.
smoke-lemonade:
	@AH_LIVE_LEMONADE=1 go test ./internal/runtime/llm/ -run TestLiveLemonadeSmoke -count=1 -v -timeout 10m

# Opt-in live A/B: compaction from the session record vs a model-written
# summary, on a real Lemonade server. Never wired into CI.
smoke-record:
	@AH_LIVE_LEMONADE=1 go test ./internal/agent/loop/ -run TestLiveRecordCompactionAB -count=1 -v -timeout 60m

verify: verify-structure
	@printf '==> Running tests\n'
	@go test ./... || { \
		status=$$?; \
		printf '\n[fail] Tests failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] All checks passed\n'

# Advisory by default: prints the ranked hot spots without failing. Add
# -strict or -max-complexity=N when ratcheting a threshold.
complexity:
	@printf '==> Complexity report (source only, tests excluded)\n'
	@cd scripts/verify/complexity-report && go run . -root ../../.. $(COMPLEXITY_ARGS)

$(BLOOD_BINARY): $(BLOOD_SRCS)
	@command -v "$(BLOOD)" >/dev/null 2>&1 || [ -x "$(BLOOD)" ] || { \
		printf '[fail] Blood compiler not found at %s (set BLOOD=/path/to/blood).\n' "$(BLOOD)"; \
		exit 1; \
	}
	@printf '==> Building %s (%s)\n' "$(BLOOD_BINARY_NAME)" "$(BLOOD_BUILD_FLAGS)"
	@mkdir -p "$(BUILD_DIR)"
	@cd "$(BLOOD_DIR)" && "$(BLOOD)" build $(BLOOD_BUILD_FLAGS) -o "../$(BLOOD_BINARY)" || { \
		status=$$?; \
		printf '\n[fail] Blood build failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Binary ready: %s\n' "$(BLOOD_BINARY)"

blood-build:
	@command -v "$(BLOOD)" >/dev/null 2>&1 || [ -x "$(BLOOD)" ] || { \
		printf '[fail] Blood compiler not found at %s (set BLOOD=/path/to/blood).\n' "$(BLOOD)"; \
		exit 1; \
	}
	@printf '==> Building %s (%s)\n' "$(BLOOD_BINARY_NAME)" "$(BLOOD_BUILD_FLAGS)"
	@mkdir -p "$(BUILD_DIR)"
	@cd "$(BLOOD_DIR)" && "$(BLOOD)" build $(BLOOD_BUILD_FLAGS) -o "../$(BLOOD_BINARY)" || { \
		status=$$?; \
		printf '\n[fail] Blood build failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Binary ready: %s\n' "$(BLOOD_BINARY)"

blood-run: $(BLOOD_BINARY)
	@printf '==> Starting Agent Harness (Blood)\n'
	@printf '    Command: %s %s\n\n' "$(BLOOD_BINARY)" "$(RUN_ARGS)"
	@$(BLOOD_BINARY) $(RUN_ARGS) || { \
		status=$$?; \
		printf '\n[fail] Agent Harness (Blood) exited with status %s.\n' "$$status"; \
		exit $$status; \
	}

blood-check:
	@printf '==> Checking Blood package\n'
	@cd "$(BLOOD_DIR)" && "$(BLOOD)" check || { \
		status=$$?; \
		printf '\n[fail] Blood check failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Blood check passed\n'

blood-test:
	@printf '==> Running Blood tests\n'
	@cd "$(BLOOD_DIR)" && "$(BLOOD)" test || { \
		status=$$?; \
		printf '\n[fail] Blood tests failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Blood tests passed\n'

blood-verify:
	@printf '==> Checking Blood file structure (<= 400 lines per non-test source file)\n'
	@over="$$(find "$(BLOOD_DIR)/src" -name '*.blood' ! -path '*/tests/*' -exec wc -l {} + | awk '$$1 > 400 && $$2 != "total" { print $$1, $$2 }')"; \
	if [ -n "$$over" ]; then \
		printf '[fail] Blood source files over 400 lines:\n%s\n' "$$over"; \
		exit 1; \
	fi; \
	count="$$(find "$(BLOOD_DIR)/src" -name '*.blood' ! -path '*/tests/*' | wc -l | tr -d ' ')"; \
	printf '[ok] %s/%s non-test Blood files <= 400 lines\n' "$$count" "$$count"
	@$(MAKE) --no-print-directory blood-check blood-test
	@printf '[ok] All Blood checks passed\n'

blood-bench:
	@printf '==> Running Blood release micro-benchmarks\n'
	@cd "$(BLOOD_DIR)" && "$(BLOOD)" run agent_harness.bench.main --release || { \
		status=$$?; \
		printf '\n[fail] Blood benchmark failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}

blood-ask: $(BLOOD_BINARY)
	@if [ -z "$(strip $(PROMPT))" ]; then \
		printf 'usage: make blood-ask PROMPT="your question" [RUN_ARGS="--json"]\n'; \
		exit 1; \
	fi
	@$(BLOOD_BINARY) ask $(RUN_ARGS) "$(PROMPT)"

blood-agent: $(BLOOD_BINARY)
	@if [ -z "$(strip $(PROMPT))" ]; then \
		printf 'usage: make blood-agent PROMPT="your task" [RUN_ARGS="--yes"]\n'; \
		exit 1; \
	fi
	@$(BLOOD_BINARY) run $(RUN_ARGS) "$(PROMPT)"

blood-setup: $(BLOOD_BINARY)
	@$(BLOOD_BINARY) setup --models $(RUN_ARGS)

blood-diagnose: $(BLOOD_BINARY)
	@$(BLOOD_BINARY) --diagnose $(RUN_ARGS)

blood-install: $(BLOOD_BINARY)
	@printf '==> Installing %s to %s\n' "$(BLOOD_BINARY_NAME)" "$(BLOOD_INSTALL_DIR)"
	@mkdir -p "$(BLOOD_INSTALL_DIR)"
	@cp "$(BLOOD_BINARY)" "$(BLOOD_INSTALL_DIR)/$(BLOOD_BINARY_NAME)"
	@chmod 0755 "$(BLOOD_INSTALL_DIR)/$(BLOOD_BINARY_NAME)"
	@printf '[ok] Installed %s/%s\n' "$(BLOOD_INSTALL_DIR)" "$(BLOOD_BINARY_NAME)"
	@link="$(BLOOD_INSTALL_DIR)/ahb"; \
	if { [ ! -e "$$link" ] && [ ! -L "$$link" ]; } || [ "$$(readlink "$$link")" = "$(BLOOD_BINARY_NAME)" ]; then \
		ln -sfn "$(BLOOD_BINARY_NAME)" "$$link" && printf '[ok] Linked %s -> %s\n' "$$link" "$(BLOOD_BINARY_NAME)"; \
	else \
		printf '[skip] %s already exists and is not ours; ahb was not linked\n' "$$link"; \
	fi

blood-clean:
	@printf '==> Cleaning %s\n' "$(BLOOD_BINARY)"
	@rm -f "$(BLOOD_BINARY)"
	@printf '[ok] Removed %s\n' "$(BLOOD_BINARY)"
