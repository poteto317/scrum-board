#!/usr/bin/env bash
# Fail if CI workflows use mutable action refs (#106 / #178).
# Default: check secret-scan.yml and dependency-vuln.yml.
# Override: WORKFLOW_ACTION_PINS_FILE=/path/to/one.yml
# Usage: ./scripts/check-workflow-action-pins.sh [--selftest]
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

fail() {
  echo "check-workflow-action-pins: $1" >&2
  exit 1
}

# Each actions/checkout step must include persist-credentials: false in its own with: block
# (before the next step list item). Do not count unrelated steps' persist-credentials lines.
check_checkout_persist_credentials() {
  local path="$1"
  # Capture awk exit outside `if !` — otherwise $? is the if's status (0), not awk's.
  local rc=0
  awk '
    BEGIN { checkouts=0 }
    /^[[:space:]]*-[[:space:]]+uses:[[:space:]]+actions\/checkout@/ {
      if (in_checkout && !has_persist) { exit 2 }
      in_checkout=1; in_with=0; has_persist=0; checkouts++
      next
    }
    in_checkout && /^[[:space:]]*-[[:space:]]+/ {
      if (!has_persist) { exit 2 }
      in_checkout=0; in_with=0
    }
    in_checkout && /^[[:space:]]+with:[[:space:]]*$/ {
      in_with=1
      next
    }
    # Only accept persist-credentials under this step'\''s with: block (not step-level).
    in_checkout && in_with && /^[[:space:]]+persist-credentials:[[:space:]]*false([[:space:]]|$)/ {
      has_persist=1
    }
    END {
      if (in_checkout && !has_persist) { exit 2 }
      if (checkouts < 1) { exit 3 }
    }
  ' "$path" || rc=$?
  if [[ "$rc" -ne 0 ]]; then
    if [[ "$rc" -eq 3 ]]; then
      fail "$path: missing actions/checkout"
    fi
    fail "$path: each actions/checkout step needs persist-credentials: false in its with: block"
  fi
}

check_file() {
  local path="$1"
  [[ -f "$path" ]] || fail "missing $path"

  local line_num=0
  local line
  local uses_count=0
  while IFS= read -r line || [[ -n "$line" ]]; do
    line_num=$((line_num + 1))
    if ! grep -qE '^[[:space:]]*-[[:space:]]+uses:' <<<"$line"; then
      continue
    fi
    uses_count=$((uses_count + 1))
    if ! grep -qE '^[[:space:]]*-[[:space:]]+uses:[[:space:]]+[^@[:space:]]+@[0-9a-f]{40}([[:space:]]|#|$)' <<<"$line"; then
      fail "line ${line_num}: uses must pin full commit SHA (owner/repo@40hex): ${line}"
    fi
  done < "$path"

  if [[ "$path" == *secret-scan.yml ]]; then
    [[ "$uses_count" -eq 3 ]] || fail "expected 3 pinned uses in $path, got ${uses_count}"
    grep -qF 'gitleaks/gitleaks-action@' "$path" || fail "missing gitleaks/gitleaks-action pin in $path"
    grep -qF 'actions/checkout@' "$path" || fail "missing actions/checkout pin in $path"
  elif [[ "$path" == *dependency-vuln.yml ]]; then
    [[ "$uses_count" -ge 1 ]] || fail "expected at least 1 pinned uses in $path"
    grep -qF 'actions/checkout@' "$path" || fail "missing actions/checkout pin in $path"
  fi

  check_checkout_persist_credentials "$path"
}

expect_fail() {
  local path="$1"
  local label="$2"
  if ( check_file "$path" ); then
    fail "selftest expected failure ($label)"
  fi
}

run_selftest() {
  local tmp
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' RETURN

  local good_secret="$tmp/secret-scan.yml"
  local good_dep="$tmp/dependency-vuln.yml"
  local bad_ref="$tmp/bad-ref.yml"
  local bad_persist="$tmp/bad-persist.yml"

  cat >"$good_secret" <<'EOF'
jobs:
  x:
    steps:
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
        with:
          persist-credentials: false
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: gitleaks/gitleaks-action@dcedce43c6f43de0b836d1fe38946645c9c638dc # v2
EOF

  cat >"$good_dep" <<'EOF'
jobs:
  x:
    steps:
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
        with:
          persist-credentials: false
      - uses: actions/setup-go@d35c59abb061a4a6fb18e82ac0862c26744d6ab5 # v5.6.0
EOF

  cat >"$bad_ref" <<'EOF'
jobs:
  x:
    steps:
      - uses: actions/checkout@v4
        with:
          persist-credentials: false
EOF

  cat >"$bad_persist" <<'EOF'
jobs:
  x:
    steps:
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
EOF

  local bad_step_level="$tmp/bad-step-level.yml"
  cat >"$bad_step_level" <<'EOF'
jobs:
  x:
    steps:
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
        persist-credentials: false
EOF

  local bad_second="$tmp/bad-second-checkout.yml"
  cat >"$bad_second" <<'EOF'
jobs:
  a:
    steps:
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
        with:
          persist-credentials: false
  b:
    steps:
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
        with:
          fetch-depth: 0
EOF

  check_file "$good_secret"
  check_file "$good_dep"
  expect_fail "$bad_ref" "mutable @v4 ref"
  expect_fail "$bad_persist" "missing persist-credentials"
  expect_fail "$bad_step_level" "persist-credentials outside with:"
  expect_fail "$bad_second" "second checkout missing persist-credentials"
  echo "ok: selftest"
}

if [[ "${1:-}" == "--selftest" ]]; then
  run_selftest
  exit 0
fi

if [[ -n "${WORKFLOW_ACTION_PINS_FILE:-}" ]]; then
  check_file "$WORKFLOW_ACTION_PINS_FILE"
else
  check_file "$ROOT/.github/workflows/secret-scan.yml"
  check_file "$ROOT/.github/workflows/dependency-vuln.yml"
fi
echo "ok: workflow action pins"
