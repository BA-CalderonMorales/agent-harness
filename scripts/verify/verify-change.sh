#!/usr/bin/env bash
# Verification: Complete change verification
# Purpose: Run all verification steps before committing
# Usage: ./scripts/verify/verify-change.sh [--quick]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

cd "$PROJECT_ROOT"

QUICK_MODE=false
while [[ $# -gt 0 ]]; do
    case "$1" in
        --quick)
            QUICK_MODE=true
            shift
            ;;
        *)
            shift
            ;;
    esac
done

echo "=============================================="
echo "  VERIFICATION FEEDBACK LOOP"
echo "  Agent Harness Change Verification"
echo "=============================================="
echo ""

START_TIME=$(date +%s)

echo "[STEP 1/4] Structure Verification"
make --no-print-directory verify-structure
echo ""

echo "[STEP 2/4] Type and Ownership Check"
make --no-print-directory check
echo ""

if [[ "$QUICK_MODE" == true ]]; then
    echo "[STEP 3/4] Test Verification (SKIPPED - quick mode)"
    echo ""
else
    echo "[STEP 3/4] Test Verification"
    make --no-print-directory test
    echo ""
fi

echo "[STEP 4/4] Release Build Verification"
make --no-print-directory build
echo ""

END_TIME=$(date +%s)
DURATION=$((END_TIME - START_TIME))

echo "=============================================="
echo "  VERIFICATION: ALL CHECKS PASSED"
echo "  Duration: ${DURATION}s"
echo "=============================================="
