#!/usr/bin/env bash
# Run the checks of dependency-vuln.yml and secret-scan.yml on this computer: GitHub Actions is off for the repository.
# It checks a commit, not the working tree, and runs what the commit contains only in throwaway containers that get
# no credentials and no file of yours but that commit and its history. They do have a network, except gitleaks.
# To check a pull request of someone else (or of Dependabot), do not check it out: this script itself runs here.
# Usage: ./scripts/security-checks.sh [commit]   (default HEAD; needs git and Docker; a few minutes)
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

NODE_IMAGE=node:26@sha256:92161bd46fb90ae229ff170d73c37f231bb152f52d2264b72b8ac5d00c760f21
GITLEAKS_IMAGE=ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f

fail() {
  echo "security-checks: $1" >&2
  exit 1
}

commit="$(git -C "$ROOT" rev-parse --verify --quiet "${1:-HEAD}^{commit}")" || fail "no such commit: ${1:-HEAD}"
# What is checked must be what main becomes. Older branches also lack scripts/deploy-guards.sh.
git -C "$ROOT" merge-base --is-ancestor origin/main "$commit" ||
  fail "the commit does not contain origin/main: fetch, and rebase the branch first"
if [[ $# -eq 0 && -n "$(git -C "$ROOT" status --porcelain)" ]]; then
  echo "security-checks: uncommitted changes are not checked" >&2
fi
docker info >/dev/null 2>&1 || fail "Docker is not running"

work="$(mktemp -d)"
label="security-checks=$work"
cleanup() {
  # A signal does not reach docker run through the subshell of a check, nor a process that is PID 1 in a container.
  # docker run goes first: it could still be pulling the image, and start the container after the rm.
  local pid
  for pid in $(jobs -p); do
    kill -STOP "$pid" 2>/dev/null || true # it must not start another one
    pkill -KILL -P "$pid" || true
    kill -KILL "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
  docker ps -aq --filter "label=$label" | xargs docker rm -f >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
src="$work/src"
# A repository with nothing but the history of the commit: no other branch, no .env, no git settings of yours.
git init -q "$src"
git -C "$ROOT" push -q --no-verify "$src" "$commit:refs/heads/checked"
git -C "$src" -c core.hooksPath=/dev/null checkout -q checked

one_line() { # <what> <file> <sed script that prints the value>
  local found
  found="$(git -C "$src" show "checked:$2" | sed -nE "$3")" # not the file: it could be a link
  [[ -n "$found" && "$found" != *$'\n'* ]] || fail "expected one $1 in $2"
  echo "$found"
}
go_image="$(one_line "Go image" deploy/Dockerfile 's/^FROM .*(golang:[^ @]+@sha256:[0-9a-f]{64})( .*)?$/\1/p')"
govulncheck="$(one_line govulncheck .github/workflows/dependency-vuln.yml \
  's/^ *run: go run (golang\.org\/x\/vuln\/cmd\/govulncheck@[0-9a-f]{40}) .*$/\1/p')"
go_floor="$(one_line toolchain backend/go.mod 's/^toolchain (go[0-9.]+)$/\1/p')"

# Limited, so that the checks do not slow each other down until a test of mcp times out.
in_container() { docker run --rm --label "$label" --cpus 3 -v "$src:/src:ro" "$@"; }

vulnerabilities() { # with the Go of production, then with the floor in go.mod: the standard library is that of the go in use
  in_container -w /src/backend -e GOTOOLCHAIN=local "$go_image" sh -ec "
    go install $govulncheck
    result=0
    for GOTOOLCHAIN in local $go_floor; do
      go version
      govulncheck ./... || result=1
    done
    exit \$result"
}
npm_audit() { # <directory>
  # The audit reads the lock file only; the dry run fails when it does not match package.json.
  in_container -w "/src/$1" "$NODE_IMAGE" sh -ec 'npm ci --dry-run --ignore-scripts >/dev/null; npm audit --omit=dev'
}
mcp_regression() {
  in_container "$NODE_IMAGE" sh -ec 'cp -r /src/mcp /tmp/mcp; cd /tmp/mcp; npm ci; npm test; npm run build'
}
deploy_guards() {
  in_container -w /src "$NODE_IMAGE" sh -ec \
    'apt-get update -qq; apt-get install -qq -y --no-install-recommends gettext-base >/dev/null; ./scripts/deploy-guards.sh'
}
secrets() {
  # The commit must not be able to hide a secret: only the history is mounted, without the settings of gitleaks and
  # git in the files. What to ignore comes from the checkout of this script.
  echo '* !diff' >"$src/.git/info/attributes"
  docker run --rm --label "$label" --cpus 3 --network none \
    -v "$src/.git:/src/.git:ro" -v "$ROOT/.gitleaksignore:/trusted/.gitleaksignore:ro" \
    "$GITLEAKS_IMAGE" git --redact --verbose --no-banner --no-color --ignore-gitleaks-allow \
    --gitleaks-ignore-path /trusted/.gitleaksignore /src 2>&1 | tee "$work/scan"
  # gitleaks also succeeds when it could not read the history.
  grep -qE ' [1-9][0-9]* commits scanned' "$work/scan"
}

names=()
pids=()
start() { # <name> <function> [argument...]
  local name="$1"
  shift
  "$@" >"$work/$name.log" 2>&1 &
  names+=("$name")
  pids+=("$!")
}
echo "checking $(git -C "$src" log -1 --format='%h %s')"
start govulncheck vulnerabilities
start npm-audit-frontend npm_audit frontend
start npm-audit-mcp npm_audit mcp
start mcp-regression mcp_regression
start deploy-guards deploy_guards
start gitleaks secrets

failed=0
for i in "${!names[@]}"; do
  if wait "${pids[$i]}"; then
    echo "ok: ${names[$i]}"
  else
    failed=1
    echo "FAILED: ${names[$i]}"
    sed 's/^/  /' "$work/${names[$i]}.log"
  fi
done
own="$(git -C "$ROOT" diff --name-status --no-renames origin/main "$commit" -- .github/workflows .gitleaksignore '*.npmrc' \
  scripts/check-'*' scripts/deploy-guards.sh scripts/lib scripts/security-checks.sh mcp/package.json)"
if [[ -n "$own" ]]; then
  echo "The commit changes what the checks do. Read the diff of:"
  sed 's/^/  /' <<<"$own"
fi
exit "$failed"
