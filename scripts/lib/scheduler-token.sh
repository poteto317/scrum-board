# shellcheck shell=bash
# Shared by the scripts that put SCHEDULER_JOB_TOKEN into Cloud Scheduler or Secret Manager (#337).
# Source it, then call require_scheduler_token_strength right after `require SCHEDULER_JOB_TOKEN`
# and before any gcloud/docker call.
#
# The server refuses to start with a token under 32 bytes (backend/cmd/server checkSchedulerJobToken),
# so a short value is rejected here, before it reaches Secret Manager or a job config. Generate one with
# `openssl rand -hex 32`. The value is never printed.
#
# Bytes are counted under LC_ALL=C, as the Go side counts them (a prefix `LC_ALL=C cmd` would not affect
# ${#var} in the same shell, hence the `local`). Only ASCII whitespace is rejected here; a token padded with
# non-ASCII whitespace is trimmed and rejected by the server's own check.
require_scheduler_token_strength() {
  local LC_ALL=C
  local token="${SCHEDULER_JOB_TOKEN:-}"
  if [[ "${#token}" -lt 32 ]]; then
    echo "error: SCHEDULER_JOB_TOKEN must be at least 32 bytes (generate one with: openssl rand -hex 32)" >&2
    exit 1
  fi
  if [[ "$token" =~ [[:space:]] ]]; then
    echo "error: SCHEDULER_JOB_TOKEN must not contain whitespace" >&2
    exit 1
  fi
}
