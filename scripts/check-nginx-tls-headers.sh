#!/usr/bin/env bash
# Fail if deploy/nginx.conf loses X-Forwarded-Proto passthrough, HSTS (#94), or CSP (#102).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CONF="$ROOT/deploy/nginx.conf"

grep -q 'map \$http_x_forwarded_proto \$forwarded_proto' "$CONF"
grep -q 'proxy_set_header X-Forwarded-Proto \$forwarded_proto' "$CONF"
grep -q 'add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;' "$CONF"
grep -q 'server_tokens off;' "$CONF"
for config in "$CONF" "$ROOT/frontend/nginx.conf"; do
  grep -Fq "frame-ancestors 'none'" "$config"
  grep -Fq 'add_header Referrer-Policy strict-origin-when-cross-origin always;' "$config"
done
grep -q 'add_header Content-Security-Policy' "$CONF"
# #273: frame-src must be host-fixed (not https: wildcard). Keep in sync with FE/BE defaults.
for csp_file in \
  "$CONF" \
  "$ROOT/frontend/nginx.conf" \
  "$ROOT/frontend/src/index.html"
do
  grep -Fq "script-src 'self' https://accounts.google.com/gsi/client;" "$csp_file"
  grep -Fq "style-src 'self' 'unsafe-inline' https://accounts.google.com/gsi/style;" "$csp_file"
  grep -Fq "connect-src 'self' https://accounts.google.com/gsi/ https://identitytoolkit.googleapis.com;" "$csp_file"
  grep -Fq 'frame-src https://draw-my-map.example https://accounts.google.com/gsi/' "$csp_file"
  grep -q 'frame-src https://draw-my-map.example' "$csp_file" || {
    echo "error: $csp_file must set frame-src https://draw-my-map.example" >&2
    exit 1
  }
  if grep -E 'frame-src[[:space:]]+https:' "$csp_file" | grep -qv 'draw-my-map.example'; then
    echo "error: $csp_file must not use wildcard frame-src https:" >&2
    exit 1
  fi
done
# Keep rate limits on the form login, sign-up, trial and other API requests. Sign-up and trial count
# accounts per network, so they also need the client address.
grep -q 'location /api/' "$CONF"
awk '
  /location = \/api\/auth\/login/,/^    \}/ { if ($0 ~ /limit_req zone=api_login /) login_limit=1 }
  /location = \/api\/auth\/signup/,/^    \}/ {
    if ($0 ~ /limit_req zone=api_signup /) signup_limit=1
    if ($0 ~ /proxy_set_header X-Real-IP \$remote_addr;/) signup_ip=1
  }
  /location = \/api\/auth\/trial/,/^    \}/ {
    if ($0 ~ /limit_req zone=api_trial /) trial_limit=1
    if ($0 ~ /proxy_set_header X-Real-IP \$remote_addr;/) trial_ip=1
  }
  /location \/api\//,/^    \}/ { if ($0 ~ /limit_req zone=api_general /) api_limit=1 }
  END { exit (login_limit && signup_limit && signup_ip && trial_limit && trial_ip && api_limit) ? 0 : 1 }
' "$CONF" || {
  echo "error: rate limits required in /api/auth/login, /api/auth/signup, /api/auth/trial and /api/ locations (and X-Real-IP for sign-up and trial)" >&2
  exit 1
}
if grep -q 'proxy_set_header X-Forwarded-Proto \$scheme' "$CONF"; then
  echo "error: proxy_set_header X-Forwarded-Proto \$scheme must not appear (use \$forwarded_proto)" >&2
  exit 1
fi

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
PORT=8080 envsubst '${PORT}' < "$CONF" > "$tmp"
grep -q 'map \$http_x_forwarded_proto \$forwarded_proto' "$tmp"
grep -q 'proxy_set_header X-Forwarded-Proto \$forwarded_proto' "$tmp"
grep -q 'Strict-Transport-Security' "$tmp"
grep -q 'server_tokens off' "$tmp"
grep -q 'Content-Security-Policy' "$tmp"
echo "ok: nginx Forwarded-Proto passthrough + HSTS + CSP"
