#!/usr/bin/env bash
# Ensure a Cloud Scheduler job that POSTs /api/recurring/run with X-Scheduler-Token.
# Effective minimum interval is this schedule's granularity (default every 15 minutes),
# even if a rule's cron is finer.
#
# Usage (after deploy; same env as deploy-gcp.sh):
#   export SCHEDULER_JOB_TOKEN=...   # do not put the token on the command line
#   GCP_PROJECT=... PUBLIC_ORIGIN=https://....run.app ./scripts/ensure-recurring-run-scheduler.sh
#
# Required: GCP_PROJECT, SCHEDULER_JOB_TOKEN (32 bytes or more, no whitespace; openssl rand -hex 32), PUBLIC_ORIGIN
# Optional overrides:
#   GCP_REGION (default: asia-northeast1)
#   SCHEDULER_JOB_NAME (default: scrum-board-recurring-run)
#   SCHEDULER_CRON (default: */15 * * * *  — every 15 minutes Asia/Tokyo)
#   SCHEDULER_TZ (default: Asia/Tokyo)
#
# Idempotent: create-or-update via gcloud scheduler jobs update / create.
set -euo pipefail

require() {
  local name="$1"
  if [[ -z "${!name:-}" ]]; then
    echo "error: $name must be set" >&2
    exit 1
  fi
}

GCP_REGION="${GCP_REGION:-asia-northeast1}"
SCHEDULER_JOB_NAME="${SCHEDULER_JOB_NAME:-scrum-board-recurring-run}"
SCHEDULER_CRON="${SCHEDULER_CRON:-*/15 * * * *}"
SCHEDULER_TZ="${SCHEDULER_TZ:-Asia/Tokyo}"

require GCP_PROJECT
require GCP_REGION
require SCHEDULER_JOB_TOKEN
require PUBLIC_ORIGIN

# A token under 32 bytes is refused by the server at startup; reject it before any gcloud call (#337).
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/scheduler-token.sh
source "$SCRIPT_DIR/lib/scheduler-token.sh"
require_scheduler_token_strength

echo "==> Ensuring Cloud Scheduler API is enabled"
gcloud services enable cloudscheduler.googleapis.com --project="$GCP_PROJECT"

ORIGIN="${PUBLIC_ORIGIN%/}"
if [[ "$ORIGIN" != https://* ]]; then
  echo "error: PUBLIC_ORIGIN must start with https:// (got: $ORIGIN)" >&2
  exit 1
fi
if [[ "$ORIGIN" == https://*/* || "$ORIGIN" == *"?"* || "$ORIGIN" == *"#"* ]]; then
  echo "error: PUBLIC_ORIGIN must be an origin only (no path/query/fragment): $ORIGIN" >&2
  exit 1
fi
URI="${ORIGIN}/api/recurring/run"

# Single --headers/--update-headers string (flag cannot be repeated; first '=' splits key/value).
if [[ "$SCHEDULER_JOB_TOKEN" == *","* ]]; then
  echo "error: SCHEDULER_JOB_TOKEN must not contain a comma (breaks gcloud --headers CSV)" >&2
  exit 1
fi
HTTP_HEADERS="Content-Type=application/json,X-Scheduler-Token=${SCHEDULER_JOB_TOKEN}"

echo "==> Ensuring Cloud Scheduler job ${SCHEDULER_JOB_NAME}"
echo "    URI: ${URI}"
echo "    Cron: ${SCHEDULER_CRON} (${SCHEDULER_TZ})"
echo "    Note: effective shortest fire interval is bounded by this schedule."

if gcloud scheduler jobs describe "$SCHEDULER_JOB_NAME" \
  --location="$GCP_REGION" \
  --project="$GCP_PROJECT" &>/dev/null; then
  gcloud scheduler jobs update http "$SCHEDULER_JOB_NAME" \
    --location="$GCP_REGION" \
    --project="$GCP_PROJECT" \
    --schedule="$SCHEDULER_CRON" \
    --time-zone="$SCHEDULER_TZ" \
    --uri="$URI" \
    --http-method=POST \
    --update-headers="$HTTP_HEADERS" \
    --attempt-deadline=120s \
    >/dev/null 2>&1 || {
      echo "error: failed to update Cloud Scheduler job ${SCHEDULER_JOB_NAME}" >&2
      exit 1
    }
  echo "Updated existing job ${SCHEDULER_JOB_NAME}"
else
  gcloud scheduler jobs create http "$SCHEDULER_JOB_NAME" \
    --location="$GCP_REGION" \
    --project="$GCP_PROJECT" \
    --schedule="$SCHEDULER_CRON" \
    --time-zone="$SCHEDULER_TZ" \
    --uri="$URI" \
    --http-method=POST \
    --headers="$HTTP_HEADERS" \
    --attempt-deadline=120s \
    >/dev/null 2>&1 || {
      echo "error: failed to create Cloud Scheduler job ${SCHEDULER_JOB_NAME}" >&2
      exit 1
    }
  echo "Created job ${SCHEDULER_JOB_NAME}"
fi

echo ""
echo "Manual check:"
echo "  curl -sS -H \"Content-Type: application/json\" -H \"X-Scheduler-Token: \$SCHEDULER_JOB_TOKEN\" -X POST \"\$URI\" -d '{}'"
