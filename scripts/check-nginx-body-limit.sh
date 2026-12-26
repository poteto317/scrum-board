#!/usr/bin/env bash
# Fail if the nginx configs accept large request bodies outside the upload routes (#417).
# Usage: ./scripts/check-nginx-body-limit.sh [--selftest] [-h|--help]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

usage() {
  cat <<'USAGE'
目的: nginx が大きい本文を受けるのを、アップロードの 2 つの経路だけに限っていることを検証する。
      nginx は本文を受け終えてから Go へ渡すので、認証の前にたまる量はここの上限で決まる。
  - client_max_body_size は、server 直下の 2m と、アップロードの location の 27m だけ
  - アップロードの location は、添付と AI チャットの画像の 2 つの経路だけに一致する
  - deploy/nginx.conf は、本文のある要求を数える limit_conn（IP ごとと全体）を、その location に付ける
使い方:
  ./scripts/check-nginx-body-limit.sh
  ./scripts/check-nginx-body-limit.sh --selftest
USAGE
}

case "${1:-}" in
  -h|--help) usage; exit 0 ;;
  --selftest|"") ;;
  *) usage >&2; exit 1 ;;
esac

UPLOAD_LOCATION='location ~ ^/api/(?:items/by-number/[^/]+/attachments|projects/[^/]+/ai-chat-images)$ {'

# Prints "<enclosing block>|<line>" for each line, without comments and with spaces collapsed.
# The server block itself is printed as "server".
lines_with_block() {
  sed 's/#.*//' "$1" | awk '
    { $1=$1 }
    NF == 0 { next }
    /\{$/ { depth++; block[depth] = ($1 == "server") ? "server" : $0; print block[depth-1] "|" $0; next }
    /^\}$/ { depth--; next }
    { print block[depth] "|" $0 }
  '
}

expect_lines() { # what, label, actual lines, expected lines
  if [ "$(sort <<<"$3")" != "$(sort <<<"$4")" ]; then
    { echo "error: $2: unexpected $1 (< expected, > actual)"; diff <(sort <<<"$4") <(sort <<<"$3") || true; } >&2
    return 1
  fi
}

check_sizes() {
  local conf="$1" label="$2" lines
  [ -f "$conf" ] || { echo "error: missing $label ($conf)" >&2; return 1; }
  lines="$(lines_with_block "$conf")"
  expect_lines "client_max_body_size" "$label" "$(grep -F 'client_max_body_size' <<<"$lines" || true)" \
"server|client_max_body_size 2m;
$UPLOAD_LOCATION|client_max_body_size 27m;" || return 1
  # An included file could set another size, and this script does not read it.
  if grep -qE '\|include ' <<<"$lines"; then
    echo "error: $label must not include other files" >&2; return 1
  fi
  # Either would take the uploads away from their location, and with it the 27m.
  expect_lines "location that can hide the uploads" "$label" \
    "$(grep -E '\|location (\^~|~\*?) \^?/api' <<<"$lines" || true)" "server|$UPLOAD_LOCATION"
}

check_connections() {
  local conf="$1" label="$2"
  expect_lines "limit on simultaneous uploads" "$label" \
    "$(lines_with_block "$conf" | grep -E 'upload_(client|total)|limit_conn' || true)" \
'|map $http_content_length$http_transfer_encoding $upload_client {
map $http_content_length$http_transfer_encoding $upload_client {|default $binary_remote_addr;
map $http_content_length$http_transfer_encoding $upload_client {|"" "";
map $http_content_length$http_transfer_encoding $upload_client {|0 "";
|map $upload_client $upload_total {
map $upload_client $upload_total {|default all;
map $upload_client $upload_total {|"" "";
|limit_conn_zone $upload_client zone=upload_client:10m;
|limit_conn_zone $upload_total zone=upload_total:1m;'"
$UPLOAD_LOCATION|limit_conn upload_client 4;
$UPLOAD_LOCATION|limit_conn upload_total 8;
$UPLOAD_LOCATION|limit_conn_status 503;"
}

check_deploy() { check_sizes "$1" "$2" && check_connections "$1" "$2"; }

if [[ "${1:-}" == "--selftest" ]]; then
  tmp="$(mktemp)"
  trap 'rm -f "$tmp" "$tmp.b"' EXIT
  cat >"$tmp" <<'CONF'
map $http_content_length$http_transfer_encoding $upload_client {
    default $binary_remote_addr;
    ""      "";
    0       "";
}
map $upload_client $upload_total {
    default all;
    ""      "";
}
limit_conn_zone $upload_client zone=upload_client:10m;
limit_conn_zone $upload_total zone=upload_total:1m;
server {
    client_max_body_size 2m; # small
    location ~ ^/api/(?:items/by-number/[^/]+/attachments|projects/[^/]+/ai-chat-images)$ {
        client_max_body_size 27m;
        limit_conn upload_client 4;
        limit_conn upload_total 8;
        limit_conn_status 503;
    }
    location /api/ {
        proxy_pass http://127.0.0.1:8081;
    }
}
CONF
  check_deploy "$tmp" "selftest-complete" || { echo "error: --selftest expected success" >&2; exit 1; }
  expect_fail() { # name, sed-expression
    sed "$2" "$tmp" >"$tmp.b"
    if cmp -s "$tmp" "$tmp.b"; then echo "error: --selftest changed nothing: $1" >&2; exit 1; fi
    if check_deploy "$tmp.b" "selftest-$1" 2>/dev/null; then
      echo "error: --selftest expected failure: $1" >&2; exit 1
    fi
  }
  expect_fail server-large 's/size 2m/size 27m/'
  expect_fail server-missing '/size 2m/d'
  expect_fail server-commented 's/^\( *client_max_body_size 2m\)/# \1/'
  expect_fail unlimited 's/size 2m/size 0/'
  expect_fail other-location 's/^\( *\)proxy_pass.*/&client_max_body_size 27m;/'
  expect_fail prefix-match 's/ai-chat-images)\$/ai-chat-images)/'
  expect_fail route-missing 's/|projects[^)]*//'
  expect_fail no-client-limit '/limit_conn upload_client/d'
  expect_fail no-total-limit '/limit_conn upload_total/d'
  expect_fail commented-limit 's/^\( *limit_conn upload_total\)/# \1/'
  expect_fail not-counted '/default *all/d'
  expect_fail only-post 's/\$http_content_length\$http_transfer_encoding/$request_method/'
  expect_fail chunked-not-counted 's/\$http_transfer_encoding//'
  expect_fail exception '/default *all/s/$/ ~^[1-9] "";/'
  expect_fail dry-run 's/limit_conn_status 503;/& limit_conn_dry_run on;/'
  expect_fail include 's/^\( *\)client_max_body_size 2m;/&include extra.conf;/'
  expect_fail hidden-by-prefix 's/location \/api\//location ^~ \/api\//'
  expect_fail hidden-by-regex 's/location \/api\//location ~ ^\/api\//'
  expect_fail one-key-for-all 's/\$binary_remote_addr/all/'
  expect_fail no-zone '/limit_conn_zone \$upload_total/d'
  echo "ok: check-nginx-body-limit --selftest"
  exit 0
fi

check_deploy "$ROOT/deploy/nginx.conf" "deploy/nginx.conf"
check_sizes "$ROOT/frontend/nginx.conf" "frontend/nginx.conf"
echo "ok: nginx accepts large bodies only on the upload routes (deploy + frontend)"
