#!/usr/bin/env bash
# Fail if deploy-gcp.sh stops wiring the attachment bucket (#335). Without ATTACHMENT_GCS_BUCKET on
# Cloud Run every attachment upload returns 503, and --env-vars-file replaces all non-secret env vars,
# so the variable has to be written on every deploy.
# Two parts: (1) the deploy script still writes the variable and calls the bucket functions,
# (2) the bucket functions behave as designed against a stubbed gcloud.
# Usage: ./scripts/check-deploy-attachment-bucket.sh   (no arguments: both parts always run)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEPLOY="$ROOT/scripts/deploy-gcp.sh"

fail() {
  echo "check-deploy-attachment-bucket: $1" >&2
  exit 1
}

[ -f "$DEPLOY" ] || fail "missing $DEPLOY"

# (1) Wiring: the variable and the two calls.
grep -Fq 'echo "ATTACHMENT_GCS_BUCKET: $(yaml_env_value "$ATTACHMENT_GCS_BUCKET")"' "$DEPLOY" ||
  fail "deploy-gcp.sh does not write ATTACHMENT_GCS_BUCKET to the env vars file"
grep -Fq 'ensure_attachment_bucket "$ATTACHMENT_GCS_BUCKET"' "$DEPLOY" ||
  fail "deploy-gcp.sh does not call ensure_attachment_bucket"
grep -Fq 'grant_attachment_bucket_access "$ATTACHMENT_GCS_BUCKET" "$RUNTIME_SA"' "$DEPLOY" ||
  fail "deploy-gcp.sh does not call grant_attachment_bucket_access"

grep -Fq 'ATTACHMENT_GCS_BUCKET="${ATTACHMENT_GCS_BUCKET:-${GCP_PROJECT}-attachments}"' "$DEPLOY" ||
  fail "deploy-gcp.sh lost the default bucket name \${GCP_PROJECT}-attachments"
grep -Fq 'SKIP_ATTACHMENT_BUCKET_SETUP' "$DEPLOY" || fail "deploy-gcp.sh lost the SKIP_ATTACHMENT_BUCKET_SETUP switch"
# Both calls must run before the Cloud Run deploy, and the env var file must be written before it too.
deploy_line="$(grep -n '^gcloud run deploy' "$DEPLOY" | head -1 | cut -d: -f1)"
[ -n "$deploy_line" ] || fail "could not find the gcloud run deploy line"
for needle in 'ensure_attachment_bucket "$ATTACHMENT_GCS_BUCKET"' 'grant_attachment_bucket_access "$ATTACHMENT_GCS_BUCKET" "$RUNTIME_SA"' 'echo "ATTACHMENT_GCS_BUCKET: '; do
  line="$(grep -nF "$needle" "$DEPLOY" | tail -1 | cut -d: -f1)"
  [ "$line" -lt "$deploy_line" ] || fail "'$needle' must come before gcloud run deploy"
done

# (2) Behaviour against a stubbed gcloud. The stub texts follow what gcloud really prints
# (checked against the production bucket and a missing bucket on 2026-12-18).
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin"
cat >"$WORK/bin/gcloud" <<'STUB'
#!/usr/bin/env bash
# Records every call. STUB_DESCRIBE: ok|noncompliant|noprevention|nouniform|notfound|denied. STUB_FAIL: create|grant|"".
echo "$*" >>"$STUB_LOG"
case "$*" in
  *"buckets describe"*)
    case "$STUB_DESCRIBE" in
      ok) printf 'public_access_prevention: enforced\nuniform_bucket_level_access: true\n' ;;
      noncompliant) printf 'public_access_prevention: inherited\nuniform_bucket_level_access: false\n' ;;
      noprevention) printf 'public_access_prevention: inherited\nuniform_bucket_level_access: true\n' ;;
      nouniform) printf 'public_access_prevention: enforced\nuniform_bucket_level_access: false\n' ;;
      notfound) echo "ERROR: (gcloud.storage.buckets.describe) gs://b not found: 404." >&2; exit 1 ;;
      denied) echo "ERROR: (gcloud.storage.buckets.describe) HTTPError 403: caller does not have storage.buckets.get access (project 404404)" >&2; exit 1 ;;
    esac ;;
  *"buckets create"*) [ "${STUB_FAIL:-}" = create ] && { echo "ERROR: create failed" >&2; exit 1; } ;;
  *"add-iam-policy-binding"*) [ "${STUB_FAIL:-}" = grant ] && { echo "ERROR: grant failed" >&2; exit 1; } ;;
esac
exit 0
STUB
chmod +x "$WORK/bin/gcloud"
sed -n '/^ensure_attachment_bucket()/,/^}/p;/^grant_attachment_bucket_access()/,/^}/p' "$DEPLOY" >"$WORK/funcs.sh"
[ -s "$WORK/funcs.sh" ] || fail "could not extract the bucket functions from deploy-gcp.sh"

# Runs one call in a fresh bash with the same flags as deploy-gcp.sh (set -euo pipefail), so a failure
# that the script does not turn into an explicit exit still stops it the way it would in a real deploy.
# Args: describe-mode stub-fail call...   Sets: RC. Leaves the gcloud calls in $WORK/log, stderr in $WORK/err.
run_bash() {
  local mode="$1" stub_fail="$2"
  shift 2
  : >"$WORK/log"
  RC=0
  env PATH="$WORK/bin:$PATH" STUB_LOG="$WORK/log" STUB_DESCRIBE="$mode" STUB_FAIL="$stub_fail" \
    GCP_PROJECT=p GCP_REGION=r bash -euo pipefail -c 'source "$1"; shift; "$@"' _ "$WORK/funcs.sh" "$@" \
    >/dev/null 2>"$WORK/err" || RC=$?
}

expect_stop() { # label err-pattern
  [ "$RC" -ne 0 ] || fail "$1: should stop the deploy"
  grep -qi -- "$2" "$WORK/err" || fail "$1: stopped for another reason: $(cat "$WORK/err")"
}

run_bash ok "" ensure_attachment_bucket b
[ "$RC" -eq 0 ] || fail "existing compliant bucket: should pass"
! grep -q 'buckets create' "$WORK/log" || fail "existing compliant bucket: must not be created again"

run_bash noncompliant "" ensure_attachment_bucket b
expect_stop "existing non-compliant bucket" "public access prevention"
! grep -q 'buckets create' "$WORK/log" || fail "existing non-compliant bucket: must not be created"

for mode in noprevention nouniform; do
  run_bash "$mode" "" ensure_attachment_bucket b
  expect_stop "existing bucket ($mode)" "public access prevention"
  ! grep -q 'buckets create' "$WORK/log" || fail "existing bucket ($mode): must not be created"
done

run_bash notfound "" ensure_attachment_bucket b
[ "$RC" -eq 0 ] || fail "missing bucket: should be created"
create_line="$(grep 'buckets create' "$WORK/log" || true)"
for want in 'gs://b' '--project=p' '--location=r' '--uniform-bucket-level-access' '--public-access-prevention'; do
  grep -qF -- "$want" <<<"$create_line" || fail "missing bucket: create call lacks $want"
done

run_bash denied "" ensure_attachment_bucket b
expect_stop "describe denied (a 404 inside a 403 message is not 'not found')" "cannot describe"
! grep -q 'buckets create' "$WORK/log" || fail "describe denied: must not try to create"

run_bash notfound create ensure_attachment_bucket b
expect_stop "create fails" "failed to create"

run_bash ok "" grant_attachment_bucket_access b sa@example.iam
[ "$RC" -eq 0 ] || fail "grant: should pass"
grep -q 'buckets add-iam-policy-binding gs://b .*--member=serviceAccount:sa@example.iam .*--role=roles/storage.objectUser' "$WORK/log" ||
  fail "grant: must bind roles/storage.objectUser on the bucket for the runtime SA"

run_bash ok grant grant_attachment_bucket_access b sa@example.iam
expect_stop "grant fails" "failed to grant"

echo "ok: deploy attachment bucket"
