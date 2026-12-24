#!/usr/bin/env bash
# Smoke: optional ANTHROPIC arrays under bash 3.2 + set -u, and deploy-gcp.sh contracts.
# Usage: ./scripts/check-deploy-anthropic-optional.sh [--selftest]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEPLOY="$ROOT/scripts/deploy-gcp.sh"
BASH_BIN="${BASH_BIN:-/bin/bash}"

usage() {
  cat <<'EOF'
Usage: ./scripts/check-deploy-anthropic-optional.sh [--selftest]
EOF
}

case "${1:-}" in
  -h|--help) usage; exit 0 ;;
  --selftest|"") ;;
  *) usage >&2; exit 1 ;;
esac

[ -f "$DEPLOY" ] || { echo "error: missing $DEPLOY" >&2; exit 1; }

# deploy-gcp.sh contracts (grep body; avoid duplicating SET_SECRETS assembly).
grep -Fq 'SECRET_ID_ANTHROPIC_API_KEY=' "$DEPLOY" || {
  echo "error: deploy-gcp.sh missing SECRET_ID_ANTHROPIC_API_KEY" >&2
  exit 1
}
grep -Fq 'OPT_SECRET_ENV=()' "$DEPLOY" || {
  echo "error: deploy-gcp.sh missing OPT_SECRET_ENV array" >&2
  exit 1
}
grep -Fq 'MOUNT_ANTHROPIC=0' "$DEPLOY" || {
  echo "error: deploy-gcp.sh missing MOUNT_ANTHROPIC gate" >&2
  exit 1
}
grep -Fq 'ANTHROPIC_API_KEY must be a secret reference after deploy' "$DEPLOY" || {
  echo "error: deploy-gcp.sh missing secret assert message" >&2
  exit 1
}
grep -Fq 'ANTHROPIC_API_KEY must be absent when unset' "$DEPLOY" || {
  echo "error: deploy-gcp.sh missing absent assert message" >&2
  exit 1
}
# Optional secrets append only via OPT loop (empty OPT → no ANTHROPIC in SET_SECRETS).
grep -Fq 'SET_SECRETS+=",${OPT_SECRET_ENV[$i]}=${OPT_SECRET_ID[$i]}:latest"' "$DEPLOY" || {
  echo "error: deploy-gcp.sh missing OPT SET_SECRETS append" >&2
  exit 1
}
grep -Fq 'ACCESSOR_SECRETS=("${REQ_SECRET_ID[@]}")' "$DEPLOY" || {
  echo "error: deploy-gcp.sh missing safe ACCESSOR_SECRETS init" >&2
  exit 1
}
if grep -Fq 'ACCESSOR_SECRETS=("${REQ_SECRET_ID[@]}" "${OPT_SECRET_ID[@]}")' "$DEPLOY"; then
  echo "error: deploy-gcp.sh still concatenates empty OPT under set -u" >&2
  exit 1
fi
# Must not write ANTHROPIC into ENV_VARS_FILE block (non-secret yaml).
if awk '
  /ENV_VARS_FILE=.*mktemp/ { inblock=1 }
  inblock && /\} >"\$ENV_VARS_FILE"/ { inblock=0 }
  inblock && /ANTHROPIC_API_KEY/ { found=1 }
  END { exit found ? 0 : 1 }
' "$DEPLOY"; then
  echo "error: ANTHROPIC_API_KEY must not appear in ENV_VARS_FILE generation" >&2
  exit 1
fi

# bash 3.2 + set -u: empty OPT append must not unbound (mirrors deploy ACCESSOR pattern only).
"$BASH_BIN" -c '
set -euo pipefail
REQ_SECRET_ID=(id-db id-admin id-sched)
OPT_SECRET_ID=()
ACCESSOR_SECRETS=("${REQ_SECRET_ID[@]}")
if [[ "${#OPT_SECRET_ID[@]}" -gt 0 ]]; then
  ACCESSOR_SECRETS+=("${OPT_SECRET_ID[@]}")
fi
[[ "${#ACCESSOR_SECRETS[@]}" -eq 3 ]]
OPT_SECRET_ID=(id-anthropic)
ACCESSOR_SECRETS=("${REQ_SECRET_ID[@]}")
if [[ "${#OPT_SECRET_ID[@]}" -gt 0 ]]; then
  ACCESSOR_SECRETS+=("${OPT_SECRET_ID[@]}")
fi
[[ "${#ACCESSOR_SECRETS[@]}" -eq 4 ]]
'

# GitHub OAuth is optional too: both settings or neither, and the client secret only via SM.
for want in 'MOUNT_GITHUB_OAUTH=0' \
  'if [[ -n "$GITHUB_OAUTH_CLIENT_ID_TRIMMED" && -n "$GITHUB_OAUTH_CLIENT_SECRET_TRIMMED" ]]; then' \
  'set both GITHUB_OAUTH_CLIENT_ID and GITHUB_OAUTH_CLIENT_SECRET' \
  'OPT_SECRET_ENV+=(GITHUB_OAUTH_CLIENT_SECRET)'; do
  grep -Fq "$want" "$DEPLOY" || {
    echo "error: deploy-gcp.sh missing GitHub OAuth contract: $want" >&2
    exit 1
  }
done
if awk '/^} >"\$ENV_VARS_FILE"/{exit} /echo "GITHUB_OAUTH_CLIENT_SECRET/{found=1; exit} END{exit !found}' "$DEPLOY"; then
  echo "error: deploy-gcp.sh writes GITHUB_OAUTH_CLIENT_SECRET to the plaintext env file" >&2
  exit 1
fi

# Apple login too: all four settings or none, and the private key only via SM.
for want in 'MOUNT_APPLE_LOGIN=0' \
  'if [[ -n "$APPLE_LOGIN_CLIENT_ID_TRIMMED" && -n "$APPLE_LOGIN_TEAM_ID_TRIMMED" && -n "$APPLE_LOGIN_KEY_ID_TRIMMED" && -n "$APPLE_LOGIN_PRIVATE_KEY_TRIMMED" ]]; then' \
  'set all of APPLE_LOGIN_CLIENT_ID, APPLE_LOGIN_TEAM_ID, APPLE_LOGIN_KEY_ID and APPLE_LOGIN_PRIVATE_KEY' \
  'OPT_SECRET_ENV+=(APPLE_LOGIN_PRIVATE_KEY)'; do
  grep -Fq "$want" "$DEPLOY" || {
    echo "error: deploy-gcp.sh missing Apple login contract: $want" >&2
    exit 1
  }
done
if awk '/^} >"\$ENV_VARS_FILE"/{exit} /echo "APPLE_LOGIN_PRIVATE_KEY/{found=1; exit} END{exit !found}' "$DEPLOY"; then
  echo "error: deploy-gcp.sh writes APPLE_LOGIN_PRIVATE_KEY to the plaintext env file" >&2
  exit 1
fi

# A downloaded Apple key must reach neither git nor a build context (the root .dockerignore is
# covered by check-root-dockerignore.sh).
grep -Fxq '*.p8' "$ROOT/.gitignore" || { echo "error: .gitignore must contain *.p8" >&2; exit 1; }
for ignore in backend/.dockerignore frontend/.dockerignore; do
  grep -Fxq '**/*.p8' "$ROOT/$ignore" || { echo "error: $ignore must contain **/*.p8" >&2; exit 1; }
done

echo "ok: check-deploy-anthropic-optional"
