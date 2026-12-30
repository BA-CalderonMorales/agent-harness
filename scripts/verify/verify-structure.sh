#!/usr/bin/env bash
#
# verify-structure: enforce the one-concept-per-file house rule and clean
# domain layout under src/.
#
# Reports every non-test .blood file over the 400-line budget and any loose
# .blood file placed directly at src/. Pass --strict to fail on violations.

set -euo pipefail

BUDGET=400
STRICT=0
if [[ "${1:-}" == "--strict" ]]; then
	STRICT=1
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SRC="$ROOT/src"

if [[ ! -d "$SRC" ]]; then
	printf '[fail] structure: missing src/ directory\n'
	exit 1
fi

over=0
loose=0
total=0

while IFS= read -r -d '' file; do
	loose=$((loose + 1))
	printf '  [loose] %s (move into a domain folder under src/<domain>/)\n' "${file#"$ROOT"/}"
done < <(find "$SRC" -maxdepth 1 -name '*.blood' -type f -print0 | sort -z)

while IFS= read -r -d '' file; do
	total=$((total + 1))
	lines=$(wc -l <"$file")
	if ((lines > BUDGET)); then
		over=$((over + 1))
		printf '  [over] %4d lines  %s\n' "$lines" "${file#"$ROOT"/}"
	fi
done < <(find "$SRC" \
	-name '*.blood' \
	! -path '*/tests/*' \
	! -name '*_tests.blood' \
	-type f -print0 | sort -z)

if ((over == 0 && loose == 0)); then
	printf '[ok] structure: %d non-test Blood files, all within %d lines, 0 loose files at src/\n' "$total" "$BUDGET"
	exit 0
fi

if ((over > 0)); then
	printf '[warn] structure: %d file(s) over the %d-line budget (test files exempt)\n' "$over" "$BUDGET"
fi
if ((loose > 0)); then
	printf '[warn] structure: %d loose file(s) directly under src/\n' "$loose"
fi
if ((STRICT == 1)); then
	printf '[fail] structure: violations found (strict mode)\n'
	exit 1
fi
exit 0
