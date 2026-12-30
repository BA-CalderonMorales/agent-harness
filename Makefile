.PHONY: help build run check lint test eval-gate eval-live eval-ab eval-ratchet verify-structure verify bench map ask agent setup diagnose install clean release release-dry-run

BLOOD ?= $(shell command -v blood 2>/dev/null || echo $(HOME)/.blood/bin/blood)
BINARY_NAME := agent-harness
BUILD_DIR := ./build
BINARY := $(BUILD_DIR)/$(BINARY_NAME)
INSTALL_DIR ?= $(HOME)/.local/bin
RUN_ARGS ?=
PROMPT ?=
RELEASE_ARGS ?=

help:
	@printf 'Agent Harness make targets\n\n'
	@printf '  make run              Build (if stale) and launch the 6-tab TUI\n'
	@printf '  make build            Compile release binary to %s\n' "$(BINARY)"
	@printf '  make check            Typecheck and ownership-check the package\n'
	@printf '  make lint             Run lint checks across src/\n'
	@printf '  make test             Run the test suite\n'
	@printf '  make eval-gate        Deterministic black-box PTY eval gate (Linux bwrap)\n'
	@printf '  make eval-live        Live unattended evals (CASE=..., MODEL=..., TIMEOUT=...)\n'
	@printf '  make eval-ab          Paired binary A/B gate (BASELINE=..., CANDIDATE=...)\n'
	@printf '  make eval-ratchet     Bounded recursive self-improvement ratchet\n'
	@printf '  make verify-structure Check <= 400-line cap and domain layout (strict)\n'
	@printf '  make verify           Run verify-structure, check, and test\n'
	@printf '  make bench            Run release micro-benchmarks\n'
	@printf '  make map              Print package tree and module map\n'
	@printf '  make ask              Stream one answer: make ask PROMPT="..."\n'
	@printf '  make agent            Run headless agent loop: make agent PROMPT="..."\n'
	@printf '  make setup            Probe server and rank models by hardware\n'
	@printf '  make diagnose         Run ReadOnlyHost configuration diagnostic\n'
	@printf '  make install          Install %s and ah shortcut to %s\n' "$(BINARY_NAME)" "$(INSTALL_DIR)"
	@printf '  make clean            Remove build artifacts\n'
	@printf '  make release          Tag origin/main as the next version and push it\n'
	@printf '  make release-dry-run  Show the next version and its commits, change nothing\n'

build:
	@mkdir -p "$(BUILD_DIR)"
	@printf '==> Building %s\n' "$(BINARY_NAME)"
	@"$(BLOOD)" build --release -o "$(BINARY)" || { \
		status=$$?; \
		printf '\n[fail] Build failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Binary ready: %s\n' "$(BINARY)"

run: build
	@printf '==> Starting Agent Harness\n'
	@"$(BINARY)" $(RUN_ARGS) || { \
		status=$$?; \
		printf '\n[fail] Agent Harness exited with status %s.\n' "$$status"; \
		exit $$status; \
	}

check:
	@printf '==> Checking package\n'
	@"$(BLOOD)" check || { \
		status=$$?; \
		printf '\n[fail] Check failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Check passed\n'

lint:
	@printf '==> Linting package\n'
	@"$(BLOOD)" lint || { \
		status=$$?; \
		printf '\n[fail] Lint failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Lint passed\n'

test:
	@printf '==> Running tests\n'
	@"$(BLOOD)" test || { \
		status=$$?; \
		printf '\n[fail] Tests failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Tests passed\n'

eval-gate: build
	@printf '==> Running black-box PTY eval gate\n'
	@AH_EVAL_TEST_BINARY="$(CURDIR)/build/$(BINARY_NAME)" PYTHONPATH=evals python3 -m unittest discover -s evals/tests -p 'test_*.py' -v || { \
		status=$$?; \
		printf '\n[fail] Eval gate failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}
	@printf '[ok] Eval gate passed\n'

eval-live: build
	@printf '==> Running live unattended evals\n'
	@python3 evals/runners/interactive.py run $(or $(CASE),greeting coding) --unattended --model "$(or $(MODEL),auto)" --timeout "$(or $(TIMEOUT),120)"

eval-ab:
	@if [ -z "$(strip $(BASELINE))" ] || [ -z "$(strip $(CANDIDATE))" ]; then \
		printf 'usage: make eval-ab BASELINE=/path/to/a CANDIDATE=/path/to/b [RUN_ARGS="--repeats 2"]\n'; \
		exit 1; \
	fi
	@python3 evals/runners/campaign.py --baseline "$(BASELINE)" --candidate "$(CANDIDATE)" $(RUN_ARGS)

eval-ratchet: build
	@python3 evals/runners/ratchet.py --model "$(or $(MODEL),auto)" --families $(or $(FAMILIES),bugfix edit_target paths) $(RUN_ARGS)

verify-structure:
	@printf '==> Checking file structure (<= 400 lines, clean domain folders)\n'
	@bash scripts/verify/verify-structure.sh --strict

verify: verify-structure check test
	@printf '[ok] All checks passed\n'

bench:
	@printf '==> Running release micro-benchmarks\n'
	@"$(BLOOD)" run agent_harness.bench.main --release || { \
		status=$$?; \
		printf '\n[fail] Benchmark failed with exit status %s.\n' "$$status"; \
		exit $$status; \
	}

map:
	@"$(BLOOD)" map

ask: build
	@if [ -z "$(strip $(PROMPT))" ]; then \
		printf 'usage: make ask PROMPT="your question" [RUN_ARGS="--json"]\n'; \
		exit 1; \
	fi
	@"$(BINARY)" ask $(RUN_ARGS) "$(PROMPT)"

agent: build
	@if [ -z "$(strip $(PROMPT))" ]; then \
		printf 'usage: make agent PROMPT="your task" [RUN_ARGS="--yes"]\n'; \
		exit 1; \
	fi
	@"$(BINARY)" run $(RUN_ARGS) "$(PROMPT)"

setup: build
	@"$(BINARY)" setup --models $(RUN_ARGS)

diagnose: build
	@"$(BINARY)" --diagnose $(RUN_ARGS)

install: build
	@printf '==> Installing %s to %s\n' "$(BINARY_NAME)" "$(INSTALL_DIR)"
	@mkdir -p "$(INSTALL_DIR)"
	@cp "$(BINARY)" "$(INSTALL_DIR)/$(BINARY_NAME)"
	@chmod 0755 "$(INSTALL_DIR)/$(BINARY_NAME)"
	@printf '[ok] Installed %s/%s\n' "$(INSTALL_DIR)" "$(BINARY_NAME)"
	@link="$(INSTALL_DIR)/ah"; \
	if { [ ! -e "$$link" ] && [ ! -L "$$link" ]; } || [ "$$(readlink "$$link")" = "$(BINARY_NAME)" ]; then \
		ln -sfn "$(BINARY_NAME)" "$$link" && printf '[ok] Linked %s -> %s\n' "$$link" "$(BINARY_NAME)"; \
	else \
		printf '[skip] %s already exists and is not ours; ah was not linked\n' "$$link"; \
	fi
	@sh scripts/verify/check-install-path.sh "$(INSTALL_DIR)" "$(BINARY_NAME)"

clean:
	@printf '==> Cleaning %s\n' "$(BUILD_DIR)"
	@rm -rf "$(BUILD_DIR)"
	@printf '[ok] Removed %s\n' "$(BUILD_DIR)"

release:
	@sh scripts/release/release.sh $(RELEASE_ARGS)

release-dry-run:
	@sh scripts/release/release.sh --dry-run $(RELEASE_ARGS)
