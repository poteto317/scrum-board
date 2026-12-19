#!/usr/bin/env bash
# Smoke: optional AI keys (Anthropic, OpenAI) under bash 3.2 + set -u, and deploy-gcp.sh contracts.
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

# X login too: both settings or none, and the secret only via SM.
for want in 'MOUNT_X_LOGIN=0' \
  '"${X_LOGIN_CLIENT_ID:-}"' \
  '"${X_LOGIN_CLIENT_SECRET:-}"' \
  'if [[ -n "$X_LOGIN_CLIENT_ID_TRIMMED" && -n "$X_LOGIN_CLIENT_SECRET_TRIMMED" ]]; then' \
  'set both X_LOGIN_CLIENT_ID and X_LOGIN_CLIENT_SECRET' \
  'OPT_SECRET_ENV+=(X_LOGIN_CLIENT_SECRET)' \
  'OPT_SECRET_ID+=("$SECRET_ID_X_LOGIN_CLIENT_SECRET")' \
  'OPT_SECRET_VAL+=("$X_LOGIN_CLIENT_SECRET_TRIMMED")' \
  'echo "X_LOGIN_CLIENT_ID: $(yaml_env_value "$X_LOGIN_CLIENT_ID_TRIMMED")"'; do
  grep -Fq "$want" "$DEPLOY" || {
    echo "error: deploy-gcp.sh missing X login contract: $want" >&2
    exit 1
  }
done
if awk '/^} >"\$ENV_VARS_FILE"/{exit} /echo "X_LOGIN_CLIENT_SECRET/{found=1; exit} END{exit !found}' "$DEPLOY"; then
  echo "error: deploy-gcp.sh writes X_LOGIN_CLIENT_SECRET to the plaintext env file" >&2
  exit 1
fi

# Behaviour of all three: a login mounts its secret (the last name) and writes its other settings to
# the plaintext env file only with every setting, and the secret never appears in that file's block.
env_block="$(sed -n '/^{$/,/^} >"\$ENV_VARS_FILE"/p' "$DEPLOY")"
[[ "$env_block" == *'PUBLIC_ORIGIN'* ]] || { echo "error: could not find the env file block" >&2; exit 1; }
yaml_fn="$(sed -n '/^yaml_env_value()/,/^}/p' "$DEPLOY")"
check_login() {
  local prefix="$1" secret first block names case_name name blank got want
  shift
  names=("$@")
  first="${prefix}_${names[0]}"
  secret="${prefix}_${names[$((${#names[@]} - 1))]}"
  if [[ "$env_block" == *"$secret"* ]]; then
    echo "error: deploy-gcp.sh writes $secret to the plaintext env file" >&2
    exit 1
  fi
  block="$(sed -n -e "/^${first}_TRIMMED=/,/^fi/p" -e "/^if \[\[ \"\\\$MOUNT_${prefix}\" /,/^fi/p" "$DEPLOY")"
  # Each case leaves out one setting, every setting, or nothing. "Left out" is tried both unset and
  # blank. The settings that are given have spaces around them, which must be trimmed.
  for case_name in nothing everything "$@"; do
    for blank in "" "  "; do
      local env_args=()
      for name in "${names[@]}"; do
        if [[ "$case_name" == everything || "$case_name" == "$name" ]]; then
          [[ -z "$blank" ]] || env_args+=("${prefix}_$name=$blank")
        else
          env_args+=("${prefix}_$name= v-$name ")
        fi
      done
      want=""
      if [[ "$case_name" == nothing ]]; then
        want="$secret=id=v-${secret#"${prefix}_"}"
        for name in "${names[@]}"; do
          [[ "${prefix}_$name" == "$secret" ]] || want+=$'\n'"${prefix}_$name: \"v-$name\""
        done
      fi
      got="$(env -i PATH="$PATH" SECRET_ID_"$secret"=id ${env_args[@]+"${env_args[@]}"} "$BASH_BIN" -c "
set -euo pipefail
OPT_SECRET_ENV=(); OPT_SECRET_ID=(); OPT_SECRET_VAL=()
MOUNT_GITHUB_OAUTH=0; MOUNT_APPLE_LOGIN=0; MOUNT_X_LOGIN=0; MOUNT_OPENAI=0
$block
[[ \${#OPT_SECRET_ENV[@]} -eq 0 ]] || echo \"\${OPT_SECRET_ENV[*]}=\${OPT_SECRET_ID[*]}=\${OPT_SECRET_VAL[*]}\"
DB_USER=; DB_NAME=; DB_SOCKET=; DB_MODE=cloudsql; PUBLIC_ORIGIN=; AUTH_USER=; ATTACHMENT_GCS_BUCKET=; ENV_VARS_FILE=/dev/stdout
$yaml_fn
$env_block
" 2>/dev/null)" || { echo "error: the $prefix block of deploy-gcp.sh fails (case: $case_name)" >&2; exit 1; }
      got="$(grep "^${prefix}_" <<<"$got" || true)"
      [[ "$got" == "$want" ]] || {
        echo "error: $prefix (left out: $case_name) passes '$got', want '$want'" >&2
        exit 1
      }
    done
  done
}
check_login GITHUB_OAUTH CLIENT_ID CLIENT_SECRET
check_login APPLE_LOGIN CLIENT_ID TEAM_ID KEY_ID PRIVATE_KEY
check_login X_LOGIN CLIENT_ID CLIENT_SECRET

# A deploy replaces every variable, so the switches of sign-up and trials, and their AI limit, are written when given only.
check_switches() {
  env -i PATH="$PATH" "$@" "$BASH_BIN" -c "
set -euo pipefail
MOUNT_GITHUB_OAUTH=0; MOUNT_APPLE_LOGIN=0; MOUNT_X_LOGIN=0; MOUNT_OPENAI=0
DB_USER=; DB_NAME=; DB_SOCKET=; DB_MODE=cloudsql; PUBLIC_ORIGIN=; AUTH_USER=; ATTACHMENT_GCS_BUCKET=; ENV_VARS_FILE=/dev/stdout
$yaml_fn
$env_block
" | grep -E '^(AI_SELF_SIGNUP|SIGNUP|TRIAL)_' || true
}
want='AI_SELF_SIGNUP_DAILY_LIMIT: "0"
SIGNUP_ENABLED: "true"
SIGNUP_DAILY_LIMIT: "7"
TRIAL_ENABLED: "true"
TRIAL_DAILY_LIMIT: "8"'
got="$(check_switches AI_SELF_SIGNUP_DAILY_LIMIT=0 SIGNUP_ENABLED=true SIGNUP_DAILY_LIMIT=7 TRIAL_ENABLED=true TRIAL_DAILY_LIMIT=8)"
[[ "$got" == "$want" ]] || { echo "error: deploy-gcp.sh writes '$got' for sign-up and trials, want '$want'" >&2; exit 1; }
got="$(check_switches)"
[[ -z "$got" ]] || { echo "error: deploy-gcp.sh writes '$got' without the settings" >&2; exit 1; }

# OpenAI: the key alone turns it on, goes to Secret Manager only, and the model is a plain setting.
[[ "$env_block" != *OPENAI_API_KEY* ]] || { echo "error: deploy-gcp.sh writes OPENAI_API_KEY to the plaintext env file" >&2; exit 1; }
# nth_openai_if N: the Nth top-level "if OpenAI is on" block of deploy-gcp.sh.
nth_openai_if() {
  awk -v n="$1" '$0 == "if [[ \"$MOUNT_OPENAI\" -eq 1 ]]; then" { i++; on = (i == n) } on { print } /^fi/ { on = 0 }' "$DEPLOY"
}
openai_block="$(sed -n '/^OPENAI_API_KEY_TRIMMED=/,/^fi/p' "$DEPLOY")
$(nth_openai_if 1)"
check_openai() {
  local want="$1" got
  shift
  got="$(env -i PATH="$PATH" SECRET_ID_OPENAI_API_KEY=id "$@" "$BASH_BIN" -c "
set -euo pipefail
OPT_SECRET_ENV=(); OPT_SECRET_ID=(); OPT_SECRET_VAL=()
MOUNT_GITHUB_OAUTH=0; MOUNT_APPLE_LOGIN=0; MOUNT_X_LOGIN=0
$openai_block
[[ \${#OPT_SECRET_ENV[@]} -eq 0 ]] || echo \"OPENAI secret \${OPT_SECRET_ENV[*]}=\${OPT_SECRET_ID[*]}=\${OPT_SECRET_VAL[*]}\"
DB_USER=; DB_NAME=; DB_SOCKET=; DB_MODE=cloudsql; PUBLIC_ORIGIN=; AUTH_USER=; ATTACHMENT_GCS_BUCKET=; ENV_VARS_FILE=/dev/stdout
$yaml_fn
$env_block
")" || { echo "error: the OpenAI block of deploy-gcp.sh fails ($*)" >&2; exit 1; }
  got="$(grep -E '^(OPENAI|ANTHROPIC_CHAT_SECRET:)' <<<"$got" || true)"
  [[ "$got" == "$want" ]] || { echo "error: OpenAI ($*) passes '$got', want '$want'" >&2; exit 1; }
}
check_openai ''
check_openai '' OPENAI_API_KEY='  ' OPENAI_MODEL=m
check_openai 'ANTHROPIC_CHAT_SECRET: "projects/example/secrets/claude"' ANTHROPIC_CHAT_SECRET=projects/example/secrets/claude
check_openai $'OPENAI_CHAT_SECRET: "projects/example/secrets/chat"\nOPENAI_CHAT_MODELS: "one,two"\nOPENAI_MODEL: "first"' OPENAI_CHAT_SECRET=projects/example/secrets/chat OPENAI_CHAT_MODELS=one,two OPENAI_MODEL=first
check_openai 'OPENAI secret OPENAI_API_KEY=id=k' OPENAI_API_KEY=$' k\n' OPENAI_MODEL=' '
check_openai $'OPENAI secret OPENAI_API_KEY=id=k\nOPENAI_MODEL: "m"' OPENAI_API_KEY=k OPENAI_MODEL=$' m\n'
grep -Fq 'SECRET_ID_OPENAI_API_KEY="${SECRET_ID_OPENAI_API_KEY:-scrum-board-openai-api-key}"' "$DEPLOY" || {
  echo "error: deploy-gcp.sh missing the default name of the OpenAI secret" >&2
  exit 1
}

# After the deploy: run that part with a fake gcloud. A leftover plaintext key is removed, and both
# AI keys must then be a secret reference (given) or absent (not given).
after_block="$(sed -n '/^REMOVE_ENV_KEYS=()/,/^SERVICE_URL=/p' "$DEPLOY" | sed '$d')"
after_fns="$(sed -n '/^classify_env_keys_yaml()/,/^yaml_env_value()/p' "$DEPLOY" | sed '$d')"
[[ "$after_block" == *assert_ai_key_env* && "$after_fns" == *'assert_ai_key_env()'* ]] || {
  echo "error: could not find the checks after the deploy" >&2
  exit 1
}
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
yaml_entry() {
  case "$2" in
    secret) printf -- '- name: %s\n  valueFrom:\n    secretKeyRef:\n      name: x\n' "$1" ;;
    plain) printf -- '- name: %s\n  value: x\n' "$1" ;;
  esac
}
# Args: ok|fail, ANTHROPIC given (0|1) and state, OPENAI given and state. A state "plain>x" is
# plain first and x once the plaintext variables were removed.
check_after() {
  local want="$1" got=ok out
  { yaml_entry DB_PASSWORD secret; yaml_entry ADMIN_INITIAL_PASSWORD secret
    yaml_entry ANTHROPIC_API_KEY "${3%>*}"; yaml_entry OPENAI_API_KEY "${5%>*}"; } >"$work/before"
  { yaml_entry DB_PASSWORD secret; yaml_entry ADMIN_INITIAL_PASSWORD secret
    yaml_entry ANTHROPIC_API_KEY "${3#*>}"; yaml_entry OPENAI_API_KEY "${5#*>}"; } >"$work/after"
  rm -f "$work/removed"
  out="$("$BASH_BIN" -c "
set -euo pipefail
gcloud() {
  if [[ \"\$*\" == *'services update'* ]]; then echo \"\$*\" >'$work/removed'
  elif [[ -e '$work/removed' ]]; then cat '$work/after'
  else cat '$work/before'; fi
}
SERVICE_NAME=s; GCP_REGION=r; GCP_PROJECT=p; MOUNT_ANTHROPIC=$2; MOUNT_OPENAI=$4; ENV_YAML_FILE='$work/env'
gcloud describe >'$work/env'
$after_fns
$after_block
" 2>&1)" || got=fail
  [[ "$got" == "$want" ]] || { echo "error: after a deploy with $*: $got: $out" >&2; exit 1; }
  if [[ "$5" == plain* ]] && ! grep -q -- '--remove-env-vars=.*OPENAI_API_KEY' "$work/removed"; then
    echo "error: a plaintext OPENAI_API_KEY is not removed after a deploy" >&2
    exit 1
  fi
}
check_after ok 1 secret 1 secret
check_after ok 0 missing 0 missing
check_after ok 1 secret 0 missing
check_after ok 0 missing 1 secret
check_after ok 0 missing 0 'plain>missing'
check_after fail 0 missing 1 'plain>missing'
check_after fail 0 missing 0 'plain>plain'
check_after fail 0 missing 1 missing
check_after fail 0 missing 0 secret
check_after fail 1 missing 0 missing
check_after fail 0 secret 0 missing

# The summary says whether OpenAI is on: a key exported for something else must not go unnoticed.
summary="$(nth_openai_if 2)"
for on in 0 1; do
  got="$("$BASH_BIN" -c "set -euo pipefail; MOUNT_OPENAI=$on; OPENAI_MODEL_TRIMMED=m; SECRET_ID_OPENAI_API_KEY=id; OPENAI_API_KEY_TRIMMED=SENTINEL
$summary")"
  case "$on$got" in
    *SENTINEL*) echo "error: the summary shows the OpenAI key" >&2; exit 1 ;;
    '0OpenAI: not mounted'* | '1OpenAI: people can choose it'*'(model: m)'*) ;;
    *) echo "error: the summary does not say whether OpenAI is on ($on): $got" >&2; exit 1 ;;
  esac
done

# A downloaded Apple key must reach neither git nor a build context (the root .dockerignore is
# covered by check-root-dockerignore.sh).
grep -Fxq '*.p8' "$ROOT/.gitignore" || { echo "error: .gitignore must contain *.p8" >&2; exit 1; }
for ignore in backend/.dockerignore frontend/.dockerignore; do
  grep -Fxq '**/*.p8' "$ROOT/$ignore" || { echo "error: $ignore must contain **/*.p8" >&2; exit 1; }
done

echo "ok: check-deploy-anthropic-optional"
