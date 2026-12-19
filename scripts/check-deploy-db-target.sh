#!/usr/bin/env bash
# Fail if deploy-gcp.sh stops handling its two DB targets the way the TiDB move needs:
#   Cloud SQL (CLOUDSQL_INSTANCE): DB_SOCKET, --add-cloudsql-instances, roles/cloudsql.client.
#   External DB (DB_ADDRESS, e.g. TiDB Cloud Starter): DB_ADDRESS + DB_TLS=true, Cloud SQL attachment
#   cleared, no roles/cloudsql.client.
# Two parts: (1) wiring in the script body, (2) resolve_db_target and the cloudsql.client grant in
# ensure_runtime_sa against a stubbed gcloud.
# Usage: ./scripts/check-deploy-db-target.sh   (no arguments)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEPLOY="$ROOT/scripts/deploy-gcp.sh"

fail() {
  echo "check-deploy-db-target: $1" >&2
  exit 1
}

[ -f "$DEPLOY" ] || fail "missing $DEPLOY"

# (1) Wiring.
grep -Fq 'resolve_db_target' "$DEPLOY" || fail "deploy-gcp.sh does not resolve the DB target"
! grep -Eq '^require CLOUDSQL_INSTANCE' "$DEPLOY" || fail "CLOUDSQL_INSTANCE must not be required (DB_ADDRESS is the other target)"
grep -Fq 'echo "DB_SOCKET: $(yaml_env_value "$DB_SOCKET")"' "$DEPLOY" || fail "Cloud SQL target no longer writes DB_SOCKET"
grep -Fq 'echo "DB_ADDRESS: $(yaml_env_value "$DB_ADDRESS")"' "$DEPLOY" || fail "external target does not write DB_ADDRESS"
grep -Fq 'echo "DB_TLS: $(yaml_env_value true)"' "$DEPLOY" || fail "external target does not write DB_TLS=true"
grep -Fq 'CLOUDSQL_FLAG="--add-cloudsql-instances=${CLOUDSQL_INSTANCE}"' "$DEPLOY" || fail "Cloud SQL target lost --add-cloudsql-instances"
grep -Fq 'CLOUDSQL_FLAG="--clear-cloudsql-instances"' "$DEPLOY" || fail "external target does not clear the Cloud SQL attachment"
deploy_line="$(grep -n '^gcloud run deploy' "$DEPLOY" | head -1 | cut -d: -f1)"
[ -n "$deploy_line" ] || fail "could not find the gcloud run deploy line"
sed -n "${deploy_line},\$p" "$DEPLOY" | grep -F '"$CLOUDSQL_FLAG"' >/dev/null || fail "gcloud run deploy does not pass \$CLOUDSQL_FLAG"
! sed -n "${deploy_line},\$p" "$DEPLOY" | grep -Fq -- '--add-cloudsql-instances="$CLOUDSQL_INSTANCE"' || fail "gcloud run deploy still hard-codes --add-cloudsql-instances"
resolve_line="$(grep -n '^resolve_db_target$' "$DEPLOY" | head -1 | cut -d: -f1)"
build_line="$(grep -n '^docker buildx build' "$DEPLOY" | head -1 | cut -d: -f1)"
[ -n "$resolve_line" ] && [ -n "$build_line" ] && [ "$resolve_line" -lt "$build_line" ] ||
  fail "resolve_db_target must run before docker build and before any secret is written"

# (2) Behaviour.
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin"
cat >"$WORK/bin/gcloud" <<'STUB'
#!/usr/bin/env bash
echo "$*" >>"$STUB_LOG"
exit 0
STUB
chmod +x "$WORK/bin/gcloud"
sed -n '/^resolve_db_target()/,/^}/p;/^ensure_runtime_sa()/,/^}/p' "$DEPLOY" >"$WORK/funcs.sh"
grep -q '^resolve_db_target()' "$WORK/funcs.sh" || fail "could not extract resolve_db_target"
grep -q '^ensure_runtime_sa()' "$WORK/funcs.sh" || fail "could not extract ensure_runtime_sa"

# Args: env assignments... -- shell snippet. Sets RC; stdout in $WORK/out, stderr in $WORK/err, gcloud calls in $WORK/log.
run_case() {
  local envs=()
  while [ "$1" != "--" ]; do envs+=("$1"); shift; done
  shift
  : >"$WORK/log"
  RC=0
  env -u CLOUDSQL_INSTANCE -u DB_ADDRESS -u DB_TLS PATH="$WORK/bin:$PATH" STUB_LOG="$WORK/log" GCP_PROJECT=p \
    ${envs[@]+"${envs[@]}"} \
    bash -euo pipefail -c 'source "$1"; REQ_SECRET_ID=(s1); OPT_SECRET_ID=(); eval "$2"' _ "$WORK/funcs.sh" "$1" \
    >"$WORK/out" 2>"$WORK/err" || RC=$?
}

expect_stop() { # label err-pattern
  [ "$RC" -ne 0 ] || fail "$1: should stop"
  grep -qi -- "$2" "$WORK/err" || fail "$1: stopped for another reason: $(cat "$WORK/err")"
  [ ! -s "$WORK/log" ] || fail "$1: called gcloud before stopping"
}

run_case -- 'resolve_db_target'
expect_stop "neither target" "CLOUDSQL_INSTANCE or DB_ADDRESS must be set"

run_case CLOUDSQL_INSTANCE=p:asia-northeast1:db DB_ADDRESS=h:4000 -- 'resolve_db_target'
expect_stop "both targets" "only one"

run_case 'CLOUDSQL_INSTANCE= ' 'DB_ADDRESS=  ' -- 'resolve_db_target'
expect_stop "whitespace only" "must be set"

for bad in 'h' 'h:port' 'h:4000/db' 'user@h:4000' 'h:4000 x'; do
  run_case "DB_ADDRESS=$bad" -- 'resolve_db_target'
  expect_stop "malformed DB_ADDRESS '$bad'" "host:port"
done

run_case DB_ADDRESS=h:4000 DB_TLS=false -- 'resolve_db_target'
expect_stop "external without TLS" "over TLS"

run_case CLOUDSQL_INSTANCE=p:asia-northeast1:db -- 'resolve_db_target; echo "$DB_MODE|$DB_SOCKET"'
[ "$RC" -eq 0 ] || fail "Cloud SQL target: $(cat "$WORK/err")"
[ "$(cat "$WORK/out")" = "cloudsql|/cloudsql/p:asia-northeast1:db" ] || fail "Cloud SQL target: got $(cat "$WORK/out")"

run_case 'DB_ADDRESS= gateway01.ap-northeast-1.prod.aws.tidbcloud.com:4000 ' -- 'resolve_db_target; echo "$DB_MODE|$DB_ADDRESS|$DB_SOCKET"'
[ "$RC" -eq 0 ] || fail "external target: $(cat "$WORK/err")"
[ "$(cat "$WORK/out")" = "external|gateway01.ap-northeast-1.prod.aws.tidbcloud.com:4000|" ] || fail "external target: got $(cat "$WORK/out")"

run_case DB_ADDRESS=h:4000 DB_TLS=true -- 'resolve_db_target; echo "$DB_MODE"'
[ "$RC" -eq 0 ] && [ "$(cat "$WORK/out")" = external ] || fail "external target with DB_TLS=true should pass"

# The CLI may be run from a shell where CLOUDSQL_INSTANCE was exported for Cloud SQL and DB_ADDRESS for local
# Compose; both together must stop, not silently pick one (covered above). Grants:
run_case CLOUDSQL_INSTANCE=p:r:db -- 'resolve_db_target; ensure_runtime_sa sa@p.iam.gserviceaccount.com 0'
[ "$RC" -eq 0 ] || fail "Cloud SQL grant: $(cat "$WORK/err")"
grep -q 'projects add-iam-policy-binding p .*--role=roles/cloudsql.client' "$WORK/log" ||
  fail "Cloud SQL target must grant roles/cloudsql.client"

run_case DB_ADDRESS=h:4000 -- 'resolve_db_target; ensure_runtime_sa sa@p.iam.gserviceaccount.com 0'
[ "$RC" -eq 0 ] || fail "external grant: $(cat "$WORK/err")"
! grep -q 'roles/cloudsql.client' "$WORK/log" || fail "external target must not grant roles/cloudsql.client"
grep -q 'secrets add-iam-policy-binding s1 .*secretAccessor' "$WORK/log" ||
  fail "external target must still grant secretAccessor"

echo "ok: deploy DB target"
