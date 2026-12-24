#!/usr/bin/env bash
# Fail if a script that wires SCHEDULER_JOB_TOKEN into Cloud Scheduler or Secret Manager (#337) stops
# rejecting a weak token before it touches gcloud/docker. The server refuses to start with a token under
# 32 bytes, so a short value would otherwise only fail after the deploy.
# Runs the 6 ensure-*-scheduler.sh scripts and deploy-gcp.sh against stubbed gcloud/docker/openssl:
#   (a) a 31-byte token exits non-zero with the fixed strength message, and never prints the value
#   (b) no stub is called
#   (c) a 32-byte token does not get the strength message, and the script goes on to its next step
#   (d) a token with whitespace is rejected
#   (e) a token with fewer than 32 characters but at least 32 bytes (multibyte) passes the check
#   (f) the same holds when the script is started by a relative path from another directory
# Usage: ./scripts/check-scheduler-token-strength.sh   (no arguments)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

fail() {
  echo "check-scheduler-token-strength: $1" >&2
  exit 1
}

SCRIPTS="ensure-trash-purge-scheduler.sh ensure-sessions-purge-scheduler.sh ensure-ai-chat-images-purge-scheduler.sh ensure-trials-purge-scheduler.sh ensure-archive-scheduler.sh ensure-recurring-run-scheduler.sh deploy-gcp.sh"
for s in $SCRIPTS; do
  [ -f "$ROOT/scripts/$s" ] || fail "missing scripts/$s"
done
[ -f "$ROOT/scripts/lib/scheduler-token.sh" ] || fail "missing scripts/lib/scheduler-token.sh"

# (e) and the byte count need a UTF-8 locale to prove that the check counts bytes, not characters.
UTF8=""
for loc in en_US.UTF-8 C.UTF-8 en_US.utf8; do
  if LC_ALL="$loc" bash -c 'x=あ; [ "${#x}" -eq 1 ]' 2>/dev/null; then
    UTF8="$loc"
    break
  fi
done
[ -n "$UTF8" ] || fail "no UTF-8 locale available (checked en_US.UTF-8, C.UTF-8, en_US.utf8); the multibyte case cannot be proven"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin"
for tool in gcloud docker openssl; do
  cat >"$WORK/bin/$tool" <<'STUB'
#!/usr/bin/env bash
echo "$(basename "$0") $*" >>"$STUB_LOG"
exit 1
STUB
  chmod +x "$WORK/bin/$tool"
done

MSG_SHORT="SCHEDULER_JOB_TOKEN must be at least 32 bytes"
MSG_SPACE="SCHEDULER_JOB_TOKEN must not contain whitespace"

# Args: dir script token. Sets RC. Leaves stdout+stderr in $WORK/out and the stub calls in $WORK/log.
# `|| RC=$?` keeps this script alive when the script under test exits non-zero (set -e).
run_script() {
  local dir="$1" script="$2" token="$3"
  : >"$WORK/log"
  RC=0
  (
    cd "$dir"
    env PATH="$WORK/bin:$PATH" LC_ALL="$UTF8" STUB_LOG="$WORK/log" \
      GCP_PROJECT=p GCP_REGION=r AR_REPO=r SERVICE_NAME=s CLOUDSQL_INSTANCE=i DB_USER=u DB_PASSWORD=pw DB_NAME=d \
      AUTH_USER=a ADMIN_INITIAL_PASSWORD=bp PUBLIC_ORIGIN=https://example.run.app \
      SCHEDULER_JOB_TOKEN="$token" \
      bash "$script"
  ) >"$WORK/out" 2>&1 || RC=$?
}

expect_rejected() { # label message token-value
  [ "$RC" -ne 0 ] || fail "$1: should stop"
  grep -qF -- "$2" "$WORK/out" || fail "$1: stopped for another reason: $(head -c 300 "$WORK/out")"
  [ ! -s "$WORK/log" ] || fail "$1: called a stub before rejecting: $(cat "$WORK/log")"
  if [ -n "$3" ] && grep -qF -- "$3" "$WORK/out"; then fail "$1: the output contains the token value"; fi
}

# A valid token must get past the strength check: no strength message, and the script went on to its next step
# (a stub was called, or deploy-gcp.sh reached its clean-working-tree check, which comes after the strength check).
# Without the second part a broken check that rejects everything silently would still pass here.
expect_accepted() { # label
  if grep -qF -e "$MSG_SHORT" -e "$MSG_SPACE" "$WORK/out"; then fail "$1: rejected a valid token: $(head -c 300 "$WORK/out")"; fi
  if [ ! -s "$WORK/log" ] && ! grep -qF "git working tree must be clean" "$WORK/out"; then
    fail "$1: stopped before its next step for an unknown reason: $(head -c 300 "$WORK/out")"
  fi
}

TOK31="$(printf 'a%.0s' $(seq 1 31))"
TOK32="$(printf 'b%.0s' $(seq 1 32))"
TOKJA="$(printf 'あ%.0s' $(seq 1 11))" # 11 characters, 33 bytes
TOKSPACE="${TOK32}x y"

# Retired nginx credentials must not be needed or reused for the initial admin.
unset AUTH_PASSWORD
AUTH_PASSWORD=bp run_script "$ROOT" "scripts/deploy-gcp.sh" "$TOK32"
expect_rejected "legacy password reuse" "ADMIN_INITIAL_PASSWORD must differ from AUTH_PASSWORD" "$TOK32"

for s in $SCRIPTS; do
  run_script "$ROOT" "scripts/$s" "$TOK31"
  expect_rejected "$s with 31 bytes" "$MSG_SHORT" "$TOK31"

  run_script "$ROOT" "scripts/$s" "$TOKSPACE"
  expect_rejected "$s with whitespace" "$MSG_SPACE" "$TOKSPACE"

  run_script "$ROOT" "scripts/$s" "$TOK32"
  expect_accepted "$s with 32 bytes"

  run_script "$ROOT" "scripts/$s" "$TOKJA"
  expect_accepted "$s with a multibyte token (fewer than 32 characters, at least 32 bytes)"

  # (f) relative path from another directory.
  run_script "$ROOT/scripts" "./$s" "$TOK31"
  expect_rejected "$s started from scripts/ by a relative path" "$MSG_SHORT" "$TOK31"
  run_script "$ROOT/backend" "../scripts/$s" "$TOK31"
  expect_rejected "$s started from backend/ by a relative path" "$MSG_SHORT" "$TOK31"
done

echo "check-scheduler-token-strength: ok"
