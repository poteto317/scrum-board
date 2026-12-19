#!/usr/bin/env bash
# Build deploy/Dockerfile, push to Artifact Registry, deploy Cloud Run (+ Cloud SQL or an external
# MySQL-compatible DB such as TiDB Cloud Starter).
# Passwords (ADMIN_INITIAL_PASSWORD, DB_PASSWORD) and optional
# ANTHROPIC_API_KEY / OPENAI_API_KEY are written to Secret Manager and mounted with --set-secrets —
# never left as plaintext Cloud Run env vars.
# Non-secret config still uses --env-vars-file (avoids comma/= parsing issues in --set-env-vars).
#
# Required: GCP_PROJECT, DB_USER, DB_PASSWORD, DB_NAME,
#   AUTH_USER, ADMIN_INITIAL_PASSWORD, SCHEDULER_JOB_TOKEN (32 bytes or more, no whitespace;
#   e.g. openssl rand -hex 32 — the server refuses to start with a shorter one)
# DB target, exactly one of:
#   CLOUDSQL_INSTANCE (PROJECT:REGION:INSTANCE) — Cloud SQL over the Unix socket (DB_SOCKET,
#     --add-cloudsql-instances, runtime SA gets roles/cloudsql.client), or
#   DB_ADDRESS (host:port) — external DB over TCP with TLS (DB_TLS=true is always set; the
#     Cloud SQL attachment is cleared and roles/cloudsql.client is not granted). Leaving Cloud SQL
#     does not remove an earlier cloudsql.client grant; remove it by hand once Cloud SQL is gone.
# Optional: GCP_REGION (default asia-northeast1), AR_REPO, SERVICE_NAME, PUBLIC_ORIGIN,
#   ANTHROPIC_API_KEY (non-empty → SM mount; empty → omit from --set-secrets, clears prior mount),
#   OPENAI_API_KEY (same; non-empty → people can choose OpenAI in the project chat, and the project's
#   text goes there), OPENAI_MODEL (unset → gpt-6-luna). Pass both every time too,
#   AI_CHAT_DAILY_LIMIT, AI_FORMAT_DAILY_LIMIT (AI uses per person and day; unset → 20, 0 → no limit.
#   Each deploy replaces every env var, so pass a changed value every time),
#   AI_SELF_SIGNUP_DAILY_LIMIT (AI uses a day of everyone who signed up or is on a trial, together;
#   unset → 200, 0 → no limit. Pass a changed value every time too),
#   SIGNUP_ENABLED (true → anyone can create an account; unset → off; read "会員登録" in README.md first),
#   SIGNUP_DAILY_LIMIT (accounts in 24 hours, unset → 100). Pass both every time too: a deploy without
#   SIGNUP_ENABLED turns sign-up off,
#   TRIAL_ENABLED (true → anyone can try the app for 24 hours without an account; unset → off; read
#   "お試し" in README.md first: it needs the trials purge job), TRIAL_DAILY_LIMIT (trials in 24 hours,
#   unset → 50). Pass both every time too: a deploy without TRIAL_ENABLED ends the running trials,
#   GITHUB_OAUTH_CLIENT_ID and GITHUB_OAUTH_CLIENT_SECRET (both non-empty → GitHub login on;
#   the secret is SM mounted),
#   APPLE_LOGIN_CLIENT_ID, APPLE_LOGIN_TEAM_ID, APPLE_LOGIN_KEY_ID and APPLE_LOGIN_PRIVATE_KEY (all
#   non-empty → Apple login on; the private key is SM mounted),
#   X_LOGIN_CLIENT_ID and X_LOGIN_CLIENT_SECRET (both non-empty → X login on; the secret is SM mounted.
#   X charges for each login: read "X でログインする" in README.md first),
#   SECRET_ID_*,
#   RUNTIME_SERVICE_ACCOUNT (full email; skip create; must already exist),
#   ATTACHMENT_GCS_BUCKET (default ${GCP_PROJECT}-attachments; created if missing; the runtime SA gets
#   roles/storage.objectUser on that bucket only). Without it every attachment upload returns 503.
#   The deployer needs storage.buckets.get/create/setIamPolicy (e.g. roles/storage.admin); otherwise
#   create the private bucket and the grant by hand, then deploy with SKIP_ATTACHMENT_BUCKET_SETUP=1
#   (and ATTACHMENT_GCS_BUCKET if the name differs from the default).
#   The role is granted on the whole bucket, so pass a bucket used for attachments only.
# Runtime SA default: ${SERVICE_NAME}-runtime@${GCP_PROJECT}.iam.gserviceaccount.com
#   (account-id = ${SERVICE_NAME}-runtime must be 6–30 chars). Grants: cloudsql.client (Cloud SQL
#   target only) + secretAccessor on mounted secrets. Deploy uses --service-account (not the Compute default).
#   Deployer needs roles/iam.serviceAccountUser on that SA (grant manually if deploy fails).
# Memory: Cloud Run runs with 1Gi. A video is up to 25 MiB and is held in memory. Downloads:
#   at most 8 videos at once (attachments and AI chat together; 8 x 25 MiB = 200 MiB), the rest
#   get a 503. Uploads: about 3 copies of a video each, 4 concurrent slots, on top of that.
#   Request bodies that nginx keeps: up to about 376 MiB (80 x 2 MiB + 8 x 27 MiB, deploy/nginx.conf).
#   So 512Mi is not enough.
# Cloud SQL: AI chat stores videos (up to 25 MiB) in a row, so set the instance flag
#   max_allowed_packet to 32 MiB or more (33554432), e.g.
#   gcloud sql instances patch INSTANCE --database-flags=max_allowed_packet=33554432
#   (it restarts the instance; this script does not change the database flags).
#   First start after this change also rebuilds project_ai_chat_images (bytes MEDIUMBLOB -> LONGBLOB,
#   a table copy). On a large table run the ALTER by hand before deploying so startup stays short.
# Post-deploy check (optional): describe serviceAccountName; IAM for cloudsql.client + accessors.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

require() {
  local name="$1"
  if [[ -z "${!name:-}" ]]; then
    echo "error: $name must be set" >&2
    exit 1
  fi
}

GCP_REGION="${GCP_REGION:-asia-northeast1}"
AR_REPO="${AR_REPO:-scrum-board}"
SERVICE_NAME="${SERVICE_NAME:-scrum-board}"
IMAGE_NAME="${IMAGE_NAME:-app}"

SECRET_ID_DB_PASSWORD="${SECRET_ID_DB_PASSWORD:-scrum-board-db-password}"
SECRET_ID_ADMIN_INITIAL_PASSWORD="${SECRET_ID_ADMIN_INITIAL_PASSWORD:-scrum-board-admin-initial-password}"
SECRET_ID_SCHEDULER_JOB_TOKEN="${SECRET_ID_SCHEDULER_JOB_TOKEN:-scrum-board-scheduler-job-token}"
SECRET_ID_ANTHROPIC_API_KEY="${SECRET_ID_ANTHROPIC_API_KEY:-scrum-board-anthropic-api-key}"
SECRET_ID_OPENAI_API_KEY="${SECRET_ID_OPENAI_API_KEY:-scrum-board-openai-api-key}"
SECRET_ID_GITHUB_OAUTH_CLIENT_SECRET="${SECRET_ID_GITHUB_OAUTH_CLIENT_SECRET:-scrum-board-github-oauth-client-secret}"
SECRET_ID_APPLE_LOGIN_PRIVATE_KEY="${SECRET_ID_APPLE_LOGIN_PRIVATE_KEY:-scrum-board-apple-login-private-key}"
SECRET_ID_X_LOGIN_CLIENT_SECRET="${SECRET_ID_X_LOGIN_CLIENT_SECRET:-scrum-board-x-login-client-secret}"

GITHUB_OAUTH_CLIENT_ID_TRIMMED="$(printf '%s' "${GITHUB_OAUTH_CLIENT_ID:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
GITHUB_OAUTH_CLIENT_SECRET_TRIMMED="$(printf '%s' "${GITHUB_OAUTH_CLIENT_SECRET:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
MOUNT_GITHUB_OAUTH=0
if [[ -n "$GITHUB_OAUTH_CLIENT_ID_TRIMMED" && -n "$GITHUB_OAUTH_CLIENT_SECRET_TRIMMED" ]]; then
  MOUNT_GITHUB_OAUTH=1
elif [[ -n "$GITHUB_OAUTH_CLIENT_ID_TRIMMED$GITHUB_OAUTH_CLIENT_SECRET_TRIMMED" ]]; then
  echo "warning: set both GITHUB_OAUTH_CLIENT_ID and GITHUB_OAUTH_CLIENT_SECRET; GitHub login stays off" >&2
fi

APPLE_LOGIN_CLIENT_ID_TRIMMED="$(printf '%s' "${APPLE_LOGIN_CLIENT_ID:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
APPLE_LOGIN_TEAM_ID_TRIMMED="$(printf '%s' "${APPLE_LOGIN_TEAM_ID:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
APPLE_LOGIN_KEY_ID_TRIMMED="$(printf '%s' "${APPLE_LOGIN_KEY_ID:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
APPLE_LOGIN_PRIVATE_KEY_TRIMMED="$(printf '%s' "${APPLE_LOGIN_PRIVATE_KEY:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
MOUNT_APPLE_LOGIN=0
if [[ -n "$APPLE_LOGIN_CLIENT_ID_TRIMMED" && -n "$APPLE_LOGIN_TEAM_ID_TRIMMED" && -n "$APPLE_LOGIN_KEY_ID_TRIMMED" && -n "$APPLE_LOGIN_PRIVATE_KEY_TRIMMED" ]]; then
  MOUNT_APPLE_LOGIN=1
elif [[ -n "$APPLE_LOGIN_CLIENT_ID_TRIMMED$APPLE_LOGIN_TEAM_ID_TRIMMED$APPLE_LOGIN_KEY_ID_TRIMMED$APPLE_LOGIN_PRIVATE_KEY_TRIMMED" ]]; then
  echo "warning: set all of APPLE_LOGIN_CLIENT_ID, APPLE_LOGIN_TEAM_ID, APPLE_LOGIN_KEY_ID and APPLE_LOGIN_PRIVATE_KEY; Apple login stays off" >&2
fi

X_LOGIN_CLIENT_ID_TRIMMED="$(printf '%s' "${X_LOGIN_CLIENT_ID:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
X_LOGIN_CLIENT_SECRET_TRIMMED="$(printf '%s' "${X_LOGIN_CLIENT_SECRET:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
MOUNT_X_LOGIN=0
if [[ -n "$X_LOGIN_CLIENT_ID_TRIMMED" && -n "$X_LOGIN_CLIENT_SECRET_TRIMMED" ]]; then
  MOUNT_X_LOGIN=1
elif [[ -n "$X_LOGIN_CLIENT_ID_TRIMMED$X_LOGIN_CLIENT_SECRET_TRIMMED" ]]; then
  echo "warning: set both X_LOGIN_CLIENT_ID and X_LOGIN_CLIENT_SECRET; X login stays off" >&2
fi

ANTHROPIC_API_KEY_TRIMMED="$(printf '%s' "${ANTHROPIC_API_KEY:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
MOUNT_ANTHROPIC=0
if [[ -n "$ANTHROPIC_API_KEY_TRIMMED" ]]; then
  if [[ -n "${ANTHROPIC_CHAT_SECRET:-}" ]]; then
    echo "Choose either ANTHROPIC_CHAT_SECRET or ANTHROPIC_API_KEY" >&2
    exit 1
  fi
  MOUNT_ANTHROPIC=1
fi

OPENAI_API_KEY_TRIMMED="$(printf '%s' "${OPENAI_API_KEY:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
OPENAI_MODEL_TRIMMED="$(printf '%s' "${OPENAI_MODEL:-}" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
MOUNT_OPENAI=0
if [[ -n "$OPENAI_API_KEY_TRIMMED" ]]; then
  if [[ -n "${OPENAI_CHAT_SECRET:-}" ]]; then
    echo "Choose either OPENAI_CHAT_SECRET or OPENAI_API_KEY" >&2
    exit 1
  fi
  MOUNT_OPENAI=1
fi

require GCP_PROJECT
require GCP_REGION
require AR_REPO
require SERVICE_NAME

# Cloud Run + DB (required for deploy)
require DB_USER
require DB_PASSWORD
require DB_NAME
require AUTH_USER
require ADMIN_INITIAL_PASSWORD
require SCHEDULER_JOB_TOKEN

# Resolve the DB target from CLOUDSQL_INSTANCE / DB_ADDRESS (exactly one). Sets DB_MODE (cloudsql|external)
# and DB_SOCKET (cloudsql only). Stops before docker or gcloud runs when the input is ambiguous or malformed.
resolve_db_target() {
  local cloudsql="${CLOUDSQL_INSTANCE:-}" address="${DB_ADDRESS:-}"
  cloudsql="$(printf '%s' "$cloudsql" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
  address="$(printf '%s' "$address" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
  if [[ -n "$cloudsql" && -n "$address" ]]; then
    echo "error: set only one of CLOUDSQL_INSTANCE (Cloud SQL) or DB_ADDRESS (external DB), not both" >&2
    exit 1
  fi
  if [[ -z "$cloudsql" && -z "$address" ]]; then
    echo "error: CLOUDSQL_INSTANCE or DB_ADDRESS must be set" >&2
    exit 1
  fi
  if [[ -n "$cloudsql" ]]; then
    DB_MODE=cloudsql
    CLOUDSQL_INSTANCE="$cloudsql"
    DB_SOCKET="/cloudsql/${cloudsql}"
    return
  fi
  if [[ ! "$address" =~ ^[A-Za-z0-9.-]+:[0-9]{1,5}$ ]]; then
    echo "error: DB_ADDRESS must be host:port (e.g. gateway01.ap-northeast-1.prod.aws.tidbcloud.com:4000)" >&2
    exit 1
  fi
  if [[ "${DB_TLS:-true}" != "true" ]]; then
    echo "error: an external DB_ADDRESS is always reached over TLS; unset DB_TLS or set it to true" >&2
    exit 1
  fi
  DB_MODE=external
  DB_ADDRESS="$address"
  DB_SOCKET=""
}

# The server refuses to start with a token under 32 bytes. Reject it before docker build/push and before
# anything is written to Secret Manager, so a weak value never becomes the `latest` secret version (#337).
# shellcheck source=lib/scheduler-token.sh
source "$ROOT/scripts/lib/scheduler-token.sh"
require_scheduler_token_strength

# Reject reuse of a legacy edge password if still present in the deployment environment.
if [[ "$ADMIN_INITIAL_PASSWORD" == "${AUTH_PASSWORD:-}" ]]; then
  echo "error: ADMIN_INITIAL_PASSWORD must differ from AUTH_PASSWORD" >&2
  exit 1
fi

resolve_db_target

# PUBLIC_ORIGIN: required by entrypoint (must be http(s)://). If unset, bootstrap with
# https://example.com then overwrite with the real SERVICE_URL after deploy (below).
# Do not use https://placeholder.invalid — entrypoint rejects that host.
PUBLIC_ORIGIN="${PUBLIC_ORIGIN:-https://example.com}"

if [ -n "$(git -C "$ROOT" status --porcelain)" ]; then
  echo "error: git working tree must be clean (IMAGE_TAG is git rev-parse HEAD)" >&2
  exit 1
fi

IMAGE_REPO="${GCP_REGION}-docker.pkg.dev/${GCP_PROJECT}/${AR_REPO}/${IMAGE_NAME}"
IMAGE_TAG="$(git -C "$ROOT" rev-parse HEAD)"
IMAGE_URI="${IMAGE_REPO}:${IMAGE_TAG}"
IMAGE_URI_LATEST="${IMAGE_REPO}:latest"

# Create secret if missing; always add a new version from VALUE. Never print VALUE.
ensure_secret() {
  local secret_id="$1"
  local value="$2"
  if ! gcloud secrets describe "$secret_id" --project="$GCP_PROJECT" &>/dev/null; then
    echo "==> Creating secret ${secret_id}"
    gcloud secrets create "$secret_id" \
      --project="$GCP_PROJECT" \
      --replication-policy=automatic \
      --quiet
  fi
  echo "==> Adding secret version ${secret_id}"
  printf '%s' "$value" | gcloud secrets versions add "$secret_id" \
    --project="$GCP_PROJECT" \
    --data-file=- \
    --quiet >/dev/null
}

# Resolve dedicated Cloud Run runtime SA email (never the project Compute default).
resolve_runtime_sa() {
  local sa account_id
  if [[ -n "${RUNTIME_SERVICE_ACCOUNT:-}" ]]; then
    sa="$RUNTIME_SERVICE_ACCOUNT"
    if [[ "$sa" != *@* ]]; then
      echo "error: RUNTIME_SERVICE_ACCOUNT must be a full service account email" >&2
      exit 1
    fi
    printf '%s' "$sa"
    return
  fi
  account_id="${SERVICE_NAME}-runtime"
  if [[ ${#account_id} -lt 6 || ${#account_id} -gt 30 ]]; then
    echo "error: runtime SA account-id '${account_id}' must be 6-30 characters (SERVICE_NAME='${SERVICE_NAME}')" >&2
    echo "error: set RUNTIME_SERVICE_ACCOUNT to an existing SA email, or shorten SERVICE_NAME" >&2
    exit 1
  fi
  # GCP account-id: lowercase letter, then letters/digits/hyphens, not ending in hyphen.
  if [[ ! "$account_id" =~ ^[a-z]([a-z0-9-]*[a-z0-9])?$ ]]; then
    echo "error: runtime SA account-id '${account_id}' has invalid characters (use lowercase SERVICE_NAME or RUNTIME_SERVICE_ACCOUNT)" >&2
    exit 1
  fi
  printf '%s' "${account_id}@${GCP_PROJECT}.iam.gserviceaccount.com"
}

# Create (when allow_create=1) and grant minimal roles. Uses REQ_SECRET_ID / OPT_SECRET_ID globals
# (accessor target list — same arrays as ensure_secret). Does not print secret values.
# Does not return the email (resolve_runtime_sa does). Args: email allow_create(0|1).
ensure_runtime_sa() {
  local email="$1"
  local allow_create="${2:-0}"
  local account_id="${email%%@*}"

  local desc_err status=0
  desc_err="$(mktemp)"
  gcloud iam service-accounts describe "$email" --project="$GCP_PROJECT" >/dev/null 2>"$desc_err" || status=$?
  if [[ "$status" -ne 0 ]]; then
    if ! grep -qiE 'NOT_FOUND|NotFound|was not found|does not exist' "$desc_err" 2>/dev/null; then
      echo "error: failed to describe runtime service account ${email}" >&2
      cat "$desc_err" >&2 || true
      rm -f "$desc_err"
      exit 1
    fi
    rm -f "$desc_err"
    if [[ "$allow_create" -ne 1 ]]; then
      echo "error: runtime service account ${email} does not exist; create it or fix RUNTIME_SERVICE_ACCOUNT" >&2
      exit 1
    fi
    echo "==> Creating runtime service account ${email}"
    local create_err
    create_err="$(mktemp)"
    if ! gcloud iam service-accounts create "$account_id" \
      --project="$GCP_PROJECT" \
      --display-name="Scrum Board Cloud Run runtime" \
      --quiet 2>"$create_err"; then
      if grep -qiE 'ALREADY_EXISTS|already exists' "$create_err" 2>/dev/null; then
        rm -f "$create_err"
      else
        echo "error: failed to create runtime service account ${email}" >&2
        cat "$create_err" >&2 || true
        rm -f "$create_err"
        exit 1
      fi
    else
      rm -f "$create_err"
    fi
  else
    rm -f "$desc_err"
  fi

  if [[ "$DB_MODE" == cloudsql ]]; then
    echo "==> Granting roles/cloudsql.client to ${email}"
    if ! gcloud projects add-iam-policy-binding "$GCP_PROJECT" \
      --member="serviceAccount:${email}" \
      --role="roles/cloudsql.client" \
      --quiet >/dev/null; then
      echo "error: failed to grant roles/cloudsql.client to ${email}" >&2
      exit 1
    fi
  else
    echo "==> External DB: not granting roles/cloudsql.client to ${email}"
  fi

  echo "==> Granting secretAccessor to runtime SA ${email}"
  # bash 3.2 + set -u: empty OPT_SECRET_ID[@] is unbound if expanded beside REQ.
  local ACCESSOR_SECRETS=("${REQ_SECRET_ID[@]}")
  if [[ "${#OPT_SECRET_ID[@]}" -gt 0 ]]; then
    ACCESSOR_SECRETS+=("${OPT_SECRET_ID[@]}")
  fi
  local secret_id
  for secret_id in "${ACCESSOR_SECRETS[@]}"; do
    if ! gcloud secrets add-iam-policy-binding "$secret_id" \
      --project="$GCP_PROJECT" \
      --member="serviceAccount:${email}" \
      --role="roles/secretmanager.secretAccessor" \
      --quiet >/dev/null; then
      echo "error: failed to grant secretAccessor on ${secret_id} to ${email}" >&2
      exit 1
    fi
  done
}

# Ensure the attachment bucket exists and is private (uniform access + public access prevention):
# create it when missing, stop when an existing one is not private. Args: bucket
ensure_attachment_bucket() {
  local bucket="$1" desc_out desc_err
  desc_err="$(mktemp)"
  if desc_out="$(gcloud storage buckets describe "gs://${bucket}" --project="$GCP_PROJECT" \
    --format='yaml(uniform_bucket_level_access,public_access_prevention)' 2>"$desc_err")"; then
    rm -f "$desc_err"
    echo "==> Attachment bucket gs://${bucket} exists"
    # An existing bucket (e.g. one passed in ATTACHMENT_GCS_BUCKET) must be private too.
    if ! grep -q 'public_access_prevention: enforced' <<<"$desc_out" ||
      ! grep -qi 'uniform_bucket_level_access: true' <<<"$desc_out"; then
      echo "error: gs://${bucket} must have public access prevention enforced and uniform bucket-level access" >&2
      exit 1
    fi
  else
    # Create only when the bucket is really missing; any other failure (permissions, outage) stops here.
    if ! grep -qiE 'NOT_FOUND|not found: 404|HTTPError 404' "$desc_err"; then
      echo "error: cannot describe gs://${bucket} (needs storage.buckets.get):" >&2
      cat "$desc_err" >&2 || true
      rm -f "$desc_err"
      exit 1
    fi
    rm -f "$desc_err"
    echo "==> Creating attachment bucket gs://${bucket}"
    if ! gcloud storage buckets create "gs://${bucket}" \
      --project="$GCP_PROJECT" \
      --location="$GCP_REGION" \
      --uniform-bucket-level-access \
      --public-access-prevention \
      --quiet >/dev/null; then
      echo "error: failed to create attachment bucket gs://${bucket}" >&2
      exit 1
    fi
  fi
}

# Let the runtime SA read/write/delete objects in the attachment bucket (bucket-level, not project-wide).
# Args: bucket sa_email
grant_attachment_bucket_access() {
  local bucket="$1" email="$2"
  echo "==> Granting roles/storage.objectUser on gs://${bucket} to ${email}"
  if ! gcloud storage buckets add-iam-policy-binding "gs://${bucket}" \
    --project="$GCP_PROJECT" \
    --member="serviceAccount:${email}" \
    --role="roles/storage.objectUser" \
    --quiet >/dev/null; then
    echo "error: failed to grant roles/storage.objectUser on gs://${bucket} to ${email}" >&2
    exit 1
  fi
}

# Classify env keys in a Cloud Run env yaml (one file read).
# Args: yaml_file key [key...]
# Prints one line per key: KEY<TAB>secret|plain|missing
# Reads yaml from file path (never via environment — may contain secrets).
classify_env_keys_yaml() {
  local yaml_file="$1"
  shift
  python3 - "$yaml_file" "$@" <<'PY'
import re, sys
path = sys.argv[1]
keys = sys.argv[2:]
text = "\n" + open(path, encoding="utf-8").read()
blocks = re.split(r"\n\s*- name: ", text)
states = {}
for b in blocks:
    name = b.split("\n", 1)[0].strip()
    if name not in keys or name in states:
        continue
    if "secretKeyRef" in b or "valueFrom:" in b:
        states[name] = "secret"
    elif re.search(r"(?m)^\s*value:", b):
        states[name] = "plain"
    else:
        states[name] = "plain"  # unknown shape: treat as bad
for key in keys:
    print(f"{key}\t{states.get(key, 'missing')}")
PY
}

classify_env_key_yaml() {
  local yaml_file="$1"
  local key="$2"
  classify_env_keys_yaml "$yaml_file" "$key" | cut -f2
}

# Aggregate password keys. Prints: ok | plaintext | missing
# Writes classify output to a temp file so python failures propagate under set -e
# (process substitution would swallow a non-zero exit).
classify_password_env_yaml() {
  local yaml_file="$1"
  local key state
  local any_missing=0 any_plain=0
  local tmp
  tmp="$(mktemp)"
  classify_env_keys_yaml "$yaml_file" DB_PASSWORD ADMIN_INITIAL_PASSWORD >"$tmp"
  while IFS=$'\t' read -r key state; do
    case "$state" in
      missing) any_missing=1 ;;
      plain) any_plain=1 ;;
    esac
  done <"$tmp"
  rm -f "$tmp"
  if [[ "$any_missing" -eq 1 ]]; then
    echo "missing"
  elif [[ "$any_plain" -eq 1 ]]; then
    echo "plaintext"
  else
    echo "ok"
  fi
}

# After a deploy an AI key must be a secret reference when it was given, and absent when it was not.
# Args: the variable, 1 when it was given, its state (classify_env_keys_yaml).
assert_ai_key_env() {
  local key="$1" given="$2" state="$3"
  if [[ "$given" -eq 1 && "$state" != "secret" ]]; then
    echo "error: ${key} must be a secret reference after deploy (got ${state})" >&2
    return 1
  fi
  if [[ "$given" -ne 1 && "$state" != "missing" ]]; then
    echo "error: ${key} must be absent when unset (got ${state})" >&2
    return 1
  fi
  if [[ "$given" -eq 1 ]]; then
    echo "==> ${key} secret env assert ok"
  else
    echo "==> ${key} absent (not configured) assert ok"
  fi
}

yaml_env_value() {
  local s="$1"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  printf '"%s"' "$s"
}

echo "==> Ensuring Secret Manager API"
gcloud services enable secretmanager.googleapis.com \
  --project="$GCP_PROJECT" \
  --quiet

echo "==> Ensuring Artifact Registry repository ${AR_REPO} (${GCP_REGION})"
if ! gcloud artifacts repositories describe "$AR_REPO" \
  --location="$GCP_REGION" \
  --project="$GCP_PROJECT" &>/dev/null; then
  gcloud artifacts repositories create "$AR_REPO" \
    --repository-format=docker \
    --location="$GCP_REGION" \
    --project="$GCP_PROJECT" \
    --description="scrum-board production images"
fi

echo "==> Configuring docker auth for ${GCP_REGION}-docker.pkg.dev"
gcloud auth configure-docker "${GCP_REGION}-docker.pkg.dev" --quiet

echo "==> Building image from deploy/Dockerfile (linux/amd64 for Cloud Run) tag=${IMAGE_TAG}"
docker buildx build --load --platform linux/amd64 -f deploy/Dockerfile -t "$IMAGE_URI" -t "$IMAGE_URI_LATEST" .

echo "==> Pushing ${IMAGE_URI} and :latest"
docker push "$IMAGE_URI"
docker push "$IMAGE_URI_LATEST"

# Publish secret versions only after the image is ready to deploy (avoid advancing
# secret versions while build/push can still fail).
# Required secrets: env_name secret_id value (parallel arrays).
REQ_SECRET_ENV=(DB_PASSWORD ADMIN_INITIAL_PASSWORD SCHEDULER_JOB_TOKEN)
REQ_SECRET_ID=(
  "$SECRET_ID_DB_PASSWORD"
  "$SECRET_ID_ADMIN_INITIAL_PASSWORD"
  "$SECRET_ID_SCHEDULER_JOB_TOKEN"
)
REQ_SECRET_VAL=(
  "$DB_PASSWORD"
  "$ADMIN_INITIAL_PASSWORD"
  "$SCHEDULER_JOB_TOKEN"
)
if [[ "${#REQ_SECRET_ENV[@]}" -ne "${#REQ_SECRET_ID[@]}" || "${#REQ_SECRET_ENV[@]}" -ne "${#REQ_SECRET_VAL[@]}" ]]; then
  echo "error: REQ_SECRET_* parallel arrays length mismatch" >&2
  exit 1
fi
# Optional secrets (same shape); empty when their settings are unset.
OPT_SECRET_ENV=()
OPT_SECRET_ID=()
OPT_SECRET_VAL=()
if [[ "$MOUNT_ANTHROPIC" -eq 1 ]]; then
  OPT_SECRET_ENV+=(ANTHROPIC_API_KEY)
  OPT_SECRET_ID+=("$SECRET_ID_ANTHROPIC_API_KEY")
  OPT_SECRET_VAL+=("$ANTHROPIC_API_KEY_TRIMMED")
fi
if [[ "$MOUNT_OPENAI" -eq 1 ]]; then
  OPT_SECRET_ENV+=(OPENAI_API_KEY)
  OPT_SECRET_ID+=("$SECRET_ID_OPENAI_API_KEY")
  OPT_SECRET_VAL+=("$OPENAI_API_KEY_TRIMMED")
fi
if [[ "$MOUNT_GITHUB_OAUTH" -eq 1 ]]; then
  OPT_SECRET_ENV+=(GITHUB_OAUTH_CLIENT_SECRET)
  OPT_SECRET_ID+=("$SECRET_ID_GITHUB_OAUTH_CLIENT_SECRET")
  OPT_SECRET_VAL+=("$GITHUB_OAUTH_CLIENT_SECRET_TRIMMED")
fi
if [[ "$MOUNT_APPLE_LOGIN" -eq 1 ]]; then
  OPT_SECRET_ENV+=(APPLE_LOGIN_PRIVATE_KEY)
  OPT_SECRET_ID+=("$SECRET_ID_APPLE_LOGIN_PRIVATE_KEY")
  OPT_SECRET_VAL+=("$APPLE_LOGIN_PRIVATE_KEY_TRIMMED")
fi
if [[ "$MOUNT_X_LOGIN" -eq 1 ]]; then
  OPT_SECRET_ENV+=(X_LOGIN_CLIENT_SECRET)
  OPT_SECRET_ID+=("$SECRET_ID_X_LOGIN_CLIENT_SECRET")
  OPT_SECRET_VAL+=("$X_LOGIN_CLIENT_SECRET_TRIMMED")
fi
if [[ "${#OPT_SECRET_ENV[@]}" -ne "${#OPT_SECRET_ID[@]}" || "${#OPT_SECRET_ENV[@]}" -ne "${#OPT_SECRET_VAL[@]}" ]]; then
  echo "error: OPT_SECRET_* parallel arrays length mismatch" >&2
  exit 1
fi

for i in "${!REQ_SECRET_ID[@]}"; do
  ensure_secret "${REQ_SECRET_ID[$i]}" "${REQ_SECRET_VAL[$i]}"
done
for i in "${!OPT_SECRET_ID[@]}"; do
  ensure_secret "${OPT_SECRET_ID[$i]}" "${OPT_SECRET_VAL[$i]}"
done

RUNTIME_SA="$(resolve_runtime_sa)"
RUNTIME_SA_ALLOW_CREATE=1
if [[ -n "${RUNTIME_SERVICE_ACCOUNT:-}" ]]; then
  RUNTIME_SA_ALLOW_CREATE=0
fi
ensure_runtime_sa "$RUNTIME_SA" "$RUNTIME_SA_ALLOW_CREATE"

ATTACHMENT_GCS_BUCKET="${ATTACHMENT_GCS_BUCKET:-${GCP_PROJECT}-attachments}"
if [[ "${SKIP_ATTACHMENT_BUCKET_SETUP:-}" == 1 ]]; then
  echo "==> Skipping attachment bucket setup (SKIP_ATTACHMENT_BUCKET_SETUP=1); gs://${ATTACHMENT_GCS_BUCKET} must already be private and writable by ${RUNTIME_SA}"
else
  ensure_attachment_bucket "$ATTACHMENT_GCS_BUCKET"
  grant_attachment_bucket_access "$ATTACHMENT_GCS_BUCKET" "$RUNTIME_SA"
fi

# Cloud SQL: attach the instance and use its Unix socket. External DB: TCP + TLS, and clear any
# Cloud SQL attachment left from an earlier deploy (--env-vars-file already drops DB_SOCKET).
if [[ "$DB_MODE" == cloudsql ]]; then
  CLOUDSQL_FLAG="--add-cloudsql-instances=${CLOUDSQL_INSTANCE}"
else
  CLOUDSQL_FLAG="--clear-cloudsql-instances"
fi

ENV_VARS_FILE="$(mktemp)"
ENV_YAML_FILE="$(mktemp)"
KEYS_STATE_FILE=""
trap 'rm -f "$ENV_VARS_FILE" "$ENV_YAML_FILE" ${KEYS_STATE_FILE:+"$KEYS_STATE_FILE"}' EXIT
{
  echo "DB_USER: $(yaml_env_value "$DB_USER")"
  echo "DB_NAME: $(yaml_env_value "$DB_NAME")"
  if [[ "$DB_MODE" == cloudsql ]]; then
    echo "DB_SOCKET: $(yaml_env_value "$DB_SOCKET")"
  else
    echo "DB_ADDRESS: $(yaml_env_value "$DB_ADDRESS")"
    echo "DB_TLS: $(yaml_env_value true)"
  fi
  echo "PUBLIC_ORIGIN: $(yaml_env_value "$PUBLIC_ORIGIN")"
  if [[ -n "${GOOGLE_CLIENT_ID:-}" ]]; then
    echo "GOOGLE_CLIENT_ID: $(yaml_env_value "$GOOGLE_CLIENT_ID")"
  fi
  if [[ "$MOUNT_GITHUB_OAUTH" -eq 1 ]]; then
    echo "GITHUB_OAUTH_CLIENT_ID: $(yaml_env_value "$GITHUB_OAUTH_CLIENT_ID_TRIMMED")"
  fi
  if [[ "$MOUNT_APPLE_LOGIN" -eq 1 ]]; then
    echo "APPLE_LOGIN_CLIENT_ID: $(yaml_env_value "$APPLE_LOGIN_CLIENT_ID_TRIMMED")"
    echo "APPLE_LOGIN_TEAM_ID: $(yaml_env_value "$APPLE_LOGIN_TEAM_ID_TRIMMED")"
    echo "APPLE_LOGIN_KEY_ID: $(yaml_env_value "$APPLE_LOGIN_KEY_ID_TRIMMED")"
  fi
  if [[ "$MOUNT_X_LOGIN" -eq 1 ]]; then
    echo "X_LOGIN_CLIENT_ID: $(yaml_env_value "$X_LOGIN_CLIENT_ID_TRIMMED")"
  fi
  for chat_var in ANTHROPIC_CHAT_SECRET OPENAI_CHAT_SECRET ANTHROPIC_CHAT_MODELS OPENAI_CHAT_MODELS ANTHROPIC_MODEL; do
    if [[ -n "${!chat_var:-}" ]]; then
      echo "$chat_var: $(yaml_env_value "${!chat_var}")"
    fi
  done
  if [[ ( "$MOUNT_OPENAI" -eq 1 || -n "${OPENAI_CHAT_SECRET:-}" ) && -n "$OPENAI_MODEL_TRIMMED" ]]; then
    echo "OPENAI_MODEL: $(yaml_env_value "$OPENAI_MODEL_TRIMMED")"
  fi
  if [[ -n "${AI_CHAT_DAILY_LIMIT:-}" ]]; then
    echo "AI_CHAT_DAILY_LIMIT: $(yaml_env_value "$AI_CHAT_DAILY_LIMIT")"
  fi
  if [[ -n "${AI_FORMAT_DAILY_LIMIT:-}" ]]; then
    echo "AI_FORMAT_DAILY_LIMIT: $(yaml_env_value "$AI_FORMAT_DAILY_LIMIT")"
  fi
  if [[ -n "${AI_SELF_SIGNUP_DAILY_LIMIT:-}" ]]; then
    echo "AI_SELF_SIGNUP_DAILY_LIMIT: $(yaml_env_value "$AI_SELF_SIGNUP_DAILY_LIMIT")"
  fi
  if [[ -n "${SIGNUP_ENABLED:-}" ]]; then
    echo "SIGNUP_ENABLED: $(yaml_env_value "$SIGNUP_ENABLED")"
  fi
  if [[ -n "${SIGNUP_DAILY_LIMIT:-}" ]]; then
    echo "SIGNUP_DAILY_LIMIT: $(yaml_env_value "$SIGNUP_DAILY_LIMIT")"
  fi
  if [[ -n "${TRIAL_ENABLED:-}" ]]; then
    echo "TRIAL_ENABLED: $(yaml_env_value "$TRIAL_ENABLED")"
  fi
  if [[ -n "${TRIAL_DAILY_LIMIT:-}" ]]; then
    echo "TRIAL_DAILY_LIMIT: $(yaml_env_value "$TRIAL_DAILY_LIMIT")"
  fi
  echo "AUTH_USER: $(yaml_env_value "$AUTH_USER")"
  echo "ATTACHMENT_GCS_BUCKET: $(yaml_env_value "$ATTACHMENT_GCS_BUCKET")"
} >"$ENV_VARS_FILE"

SET_SECRETS=""
for i in "${!REQ_SECRET_ENV[@]}"; do
  [[ -n "$SET_SECRETS" ]] && SET_SECRETS+=","
  SET_SECRETS+="${REQ_SECRET_ENV[$i]}=${REQ_SECRET_ID[$i]}:latest"
done
for i in "${!OPT_SECRET_ENV[@]}"; do
  SET_SECRETS+=",${OPT_SECRET_ENV[$i]}=${OPT_SECRET_ID[$i]}:latest"
done

echo "==> Deploying Cloud Run service ${SERVICE_NAME} (secrets via Secret Manager, SA ${RUNTIME_SA})"
# Needs roles/iam.serviceAccountUser on RUNTIME_SA for the deployer (grant manually if this fails).
# gcloud forbids combining --env-vars-file with --remove-env-vars on one invoke;
# mount secrets here, then strip any leftover plaintext secret env keys in one update.
gcloud run deploy "$SERVICE_NAME" \
  --image="$IMAGE_URI" \
  --region="$GCP_REGION" \
  --project="$GCP_PROJECT" \
  --platform=managed \
  --allow-unauthenticated \
  --service-account="$RUNTIME_SA" \
  --port=8080 \
  "$CLOUDSQL_FLAG" \
  --env-vars-file="$ENV_VARS_FILE" \
  --set-secrets="$SET_SECRETS" \
  --min-instances=0 \
  --max-instances=2 \
  --cpu=1 \
  --memory=1Gi \
  --cpu-boost \
  --timeout=300 \
  --startup-probe=tcpSocket.port=8080,periodSeconds=1,failureThreshold=240,timeoutSeconds=1

gcloud run services describe "$SERVICE_NAME" \
  --region="$GCP_REGION" \
  --project="$GCP_PROJECT" \
  --format='yaml(spec.template.spec.containers[0].env)' >"$ENV_YAML_FILE"

REMOVE_ENV_KEYS=()
ANTHROPIC_STATE=missing
OPENAI_STATE=missing
KEYS_STATE_FILE="$(mktemp)"
classify_env_keys_yaml "$ENV_YAML_FILE" \
  DB_PASSWORD ADMIN_INITIAL_PASSWORD ANTHROPIC_API_KEY OPENAI_API_KEY >"$KEYS_STATE_FILE"
while IFS=$'\t' read -r key state; do
  if [[ "$state" == "plain" ]]; then
    REMOVE_ENV_KEYS+=("$key")
  fi
  case "$key" in
    ANTHROPIC_API_KEY) ANTHROPIC_STATE="$state" ;;
    OPENAI_API_KEY) OPENAI_STATE="$state" ;;
  esac
done <"$KEYS_STATE_FILE"
rm -f "$KEYS_STATE_FILE"

if [[ "${#REMOVE_ENV_KEYS[@]}" -gt 0 ]]; then
  REMOVE_JOINED="$(IFS=,; echo "${REMOVE_ENV_KEYS[*]}")"
  echo "==> Removing leftover plaintext env vars (${REMOVE_JOINED})"
  gcloud run services update "$SERVICE_NAME" \
    --region="$GCP_REGION" \
    --project="$GCP_PROJECT" \
    --remove-env-vars="$REMOVE_JOINED" \
    --quiet
  gcloud run services describe "$SERVICE_NAME" \
    --region="$GCP_REGION" \
    --project="$GCP_PROJECT" \
    --format='yaml(spec.template.spec.containers[0].env)' >"$ENV_YAML_FILE"
  ANTHROPIC_STATE="$(classify_env_key_yaml "$ENV_YAML_FILE" ANTHROPIC_API_KEY)"
  OPENAI_STATE="$(classify_env_key_yaml "$ENV_YAML_FILE" OPENAI_API_KEY)"
fi

case "$(classify_password_env_yaml "$ENV_YAML_FILE")" in
  ok) echo "==> secret env assert ok" ;;
  *)
    echo "error: password env keys are missing or still plaintext after deploy" >&2
    exit 1
    ;;
esac

assert_ai_key_env ANTHROPIC_API_KEY "$MOUNT_ANTHROPIC" "$ANTHROPIC_STATE"
assert_ai_key_env OPENAI_API_KEY "$MOUNT_OPENAI" "$OPENAI_STATE"

SERVICE_URL="$(gcloud run services describe "$SERVICE_NAME" \
  --region="$GCP_REGION" \
  --project="$GCP_PROJECT" \
  --format='value(status.url)')"

if [[ "$PUBLIC_ORIGIN" != "$SERVICE_URL" ]]; then
  echo "==> Setting PUBLIC_ORIGIN to service URL ${SERVICE_URL}"
  gcloud run services update "$SERVICE_NAME" \
    --region="$GCP_REGION" \
    --project="$GCP_PROJECT" \
    --update-env-vars "PUBLIC_ORIGIN=${SERVICE_URL}"
  PUBLIC_ORIGIN="$SERVICE_URL"
fi

echo ""
echo "Deployed: ${SERVICE_URL}"
if [[ "$DB_MODE" == cloudsql ]]; then
  echo "DB: Cloud SQL ${CLOUDSQL_INSTANCE} (Unix socket)"
else
  echo "DB: ${DB_ADDRESS} (TCP + TLS; Cloud SQL attachment cleared)"
fi
echo "PUBLIC_ORIGIN=${PUBLIC_ORIGIN}"
echo "Secrets: ${SECRET_ID_DB_PASSWORD}, ${SECRET_ID_ADMIN_INITIAL_PASSWORD} (values not shown)"
if [[ "$MOUNT_ANTHROPIC" -eq 1 ]]; then
  echo "Anthropic secret: ${SECRET_ID_ANTHROPIC_API_KEY} (value not shown)"
else
  if [[ -n "${ANTHROPIC_CHAT_SECRET:-}" ]]; then
    echo "Anthropic: managed in settings"
  else
    echo "Anthropic: not mounted (ANTHROPIC_API_KEY empty)"
  fi
fi
if [[ "$MOUNT_OPENAI" -eq 1 ]]; then
  echo "OpenAI: people can choose it in the project chat (model: ${OPENAI_MODEL_TRIMMED:-the default}); secret: ${SECRET_ID_OPENAI_API_KEY} (value not shown)"
else
  if [[ -n "${OPENAI_CHAT_SECRET:-}" ]]; then
    echo "OpenAI: key managed from settings"
  else
    echo "OpenAI: not mounted (OPENAI_API_KEY empty)"
  fi
fi
echo ""
echo "Smoke:"
echo "  curl -sS -o /dev/null -w '%{http_code}\\n' '${SERVICE_URL}/health'   # expect 200"
echo "  curl -sS -o /dev/null -w '%{http_code}\n' '${SERVICE_URL}/login'   # expect 200"
echo "  curl -sS -o /dev/null -w '%{http_code}\n' '${SERVICE_URL}/api/board'   # expect 401 without a session"
echo "  Open ${SERVICE_URL}/login and sign in with an app account to verify the board."
echo ""
echo "Scheduler jobs (export SCHEDULER_JOB_TOKEN first; do not put the token on the command line):"
echo "Trash purge (REQUIRED: the trash list no longer purges; daily POST /api/trash/purge):"
echo "  GCP_PROJECT=${GCP_PROJECT} PUBLIC_ORIGIN=${PUBLIC_ORIGIN} ./scripts/ensure-trash-purge-scheduler.sh"
echo "Sessions purge (recommended when logins are rare; daily 03:20 Asia/Tokyo POST /api/sessions/purge; login also purges opportunistically):"
echo "  GCP_PROJECT=${GCP_PROJECT} PUBLIC_ORIGIN=${PUBLIC_ORIGIN} ./scripts/ensure-sessions-purge-scheduler.sh"
echo "AI chat pending images purge (recommended; daily 03:40 Asia/Tokyo POST /api/ai-chat-images/purge; TTL 24h):"
echo "  GCP_PROJECT=${GCP_PROJECT} PUBLIC_ORIGIN=${PUBLIC_ORIGIN} ./scripts/ensure-ai-chat-images-purge-scheduler.sh"
echo "Trials purge (REQUIRED with TRIAL_ENABLED=true; hourly POST /api/trials/purge; the login page promises deletion after 24 hours):"
echo "  GCP_PROJECT=${GCP_PROJECT} PUBLIC_ORIGIN=${PUBLIC_ORIGIN} ./scripts/ensure-trials-purge-scheduler.sh"
echo "Archive (daily 03:30 Asia/Tokyo POST /api/archive/auto-archive):"
echo "  GCP_PROJECT=${GCP_PROJECT} PUBLIC_ORIGIN=${PUBLIC_ORIGIN} ./scripts/ensure-archive-scheduler.sh"
echo "Recurring run (every 15m POST /api/recurring/run):"
echo "  GCP_PROJECT=${GCP_PROJECT} PUBLIC_ORIGIN=${PUBLIC_ORIGIN} ./scripts/ensure-recurring-run-scheduler.sh"
