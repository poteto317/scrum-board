#!/usr/bin/env bash
# Run every scripts/check-*.sh, then the --selftest of those that have one. Needs bash, python3, openssl and envsubst.
# Used by .github/workflows/secret-scan.yml and scripts/security-checks.sh.
# Usage: ./scripts/deploy-guards.sh
set -euo pipefail
cd "$(dirname "$0")/.."

checks=(scripts/check-*.sh)
for f in "${checks[@]}" scripts/lib/*.sh; do
  bash -n "$f"
done
for f in "${checks[@]}"; do
  "./$f"
done
selftests=0
for f in "${checks[@]}"; do
  if grep -q -- '--selftest' "$f"; then
    "./$f" --selftest
    selftests=$((selftests + 1))
  fi
done
echo "ok: ${#checks[@]} deploy guards, $selftests selftests"
