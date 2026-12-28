#!/usr/bin/env python3
"""Compare the mux routes registered in backend/internal/kanban/*.go to docs/openapi.yaml paths (optional local check)."""
from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
KANBAN_DIR = ROOT / "backend" / "internal" / "kanban"
OPENAPI = ROOT / "docs" / "openapi.yaml"

# Keep in sync with backend/internal/kanban/auth_middleware.go
# (sessionExempt). That file is the source of truth.
EXEMPT = {
    ("GET", "/api/auth/google/challenge"),
    ("POST", "/api/auth/google"),
    ("GET", "/api/auth/github/start"),
    ("GET", "/api/auth/github/callback"),
    ("GET", "/api/auth/apple/start"),
    ("GET", "/api/auth/apple/callback"),
    ("GET", "/api/auth/x/start"),
    ("GET", "/api/auth/x/callback"),
    ("POST", "/api/auth/signup"),
    ("POST", "/api/auth/trial"),
    ("POST", "/api/auth/login"),
    ("POST", "/api/auth/firebase"),
    ("POST", "/api/auth/logout"),
    ("POST", "/api/trash/purge"),
    ("POST", "/api/sessions/purge"),
    ("POST", "/api/ai-chat-images/purge"),
    ("POST", "/api/trials/purge"),
    ("POST", "/api/recurring/run"),
    ("POST", "/api/sprints/run-weekly"),
    ("POST", "/api/archive/auto-archive"),
    ("GET", "/api/public-config"),
    ("GET", "/api/health"),
}
SCHEDULER_EXEMPT = {
    ("POST", "/api/trash/purge"),
    ("POST", "/api/sessions/purge"),
    ("POST", "/api/ai-chat-images/purge"),
    ("POST", "/api/trials/purge"),
    ("POST", "/api/recurring/run"),
    ("POST", "/api/sprints/run-weekly"),
    ("POST", "/api/archive/auto-archive"),
}
# Cookie session required; API key alone is rejected by the handler.
COOKIE_ONLY = {
    ("GET", "/api/ai/claude-key"),
    ("GET", "/api/ai/openai-key"),
    ("PUT", "/api/ai/claude-key"),
    ("PUT", "/api/ai/openai-key"),
    ("GET", "/api/users/me/google"),
    ("POST", "/api/users/me/google"),
    ("GET", "/api/users/me/github"),
    ("POST", "/api/users/me/github/start"),
    ("GET", "/api/users/me/apple"),
    ("POST", "/api/users/me/apple/start"),
    ("GET", "/api/users/me/x"),
    ("POST", "/api/users/me/x/start"),
    ("POST", "/api/auth/change-password"),
    ("POST", "/api/auth/logout-all"),
    ("GET", "/api/users/me/api-keys"),
    ("POST", "/api/users/me/api-keys"),
    ("POST", "/api/users/me/api-keys/projects/{projectId}"),
    ("DELETE", "/api/users/me/api-keys/{id}"),
}


def kanban_go_files() -> list[Path]:
    """Non-test Go files of the kanban package, in file name order."""
    return sorted(p for p in KANBAN_DIR.glob("*.go") if not p.name.endswith("_test.go"))


def extract_routes(text: str) -> list[tuple[str, str]]:
    """Routes registered as mux.HandleFunc("METHOD /path", ...) in one Go source.

    The registration functions must name their parameter `mux` and pass the pattern as a string
    literal; lines starting with // are skipped (a /* */ block is not). Anything else is not seen by
    this check. Whether a registration function is called from registerAllRoutes, and duplicate
    routes, are checked by TestRoutes in backend/internal/kanban, not here.
    """
    code = "\n".join(line for line in text.splitlines() if not line.lstrip().startswith("//"))
    return re.findall(r'mux\.HandleFunc\("([A-Z]+) ([^"]+)"', code)


def registered_routes() -> list[tuple[str, str]]:
    routes: list[tuple[str, str]] = []
    for path in kanban_go_files():
        routes += extract_routes(path.read_text(encoding="utf-8"))
    return routes


def main() -> int:
    if not kanban_go_files():
        print(f"no Go files found in {KANBAN_DIR}", file=sys.stderr)
        return 2
    try:
        import yaml  # type: ignore
    except ImportError:
        print("PyYAML required: pip install pyyaml", file=sys.stderr)
        return 2

    doc = yaml.safe_load(OPENAPI.read_text(encoding="utf-8"))
    paths = doc.get("paths") or {}
    missing = []
    security_bad = []
    for method, path in registered_routes():
        op = (paths.get(path) or {}).get(method.lower())
        if not op:
            missing.append(f"{method} {path}")
            continue
        sec = op.get("security")
        key = (method, path)
        if key in SCHEDULER_EXEMPT:
            required = [{"schedulerJobToken": []}, {"cookieAuth": []}]
            if sec != required:
                security_bad.append(f"{method} {path}: expected schedulerJobToken OR cookieAuth, got {sec!r}")
        elif key in EXEMPT:
            if sec != []:
                security_bad.append(f"{method} {path}: expected security [], got {sec!r}")
        elif key in COOKIE_ONLY:
            required = [{"cookieAuth": []}]
            if sec != required:
                security_bad.append(f"{method} {path}: expected cookieAuth only, got {sec!r}")
        else:
            required = [{"cookieAuth": []}, {"apiKeyAuth": []}]
            if sec != required:
                security_bad.append(f"{method} {path}: expected cookieAuth OR apiKeyAuth, got {sec!r}")

    # openapi paths/methods not registered
    registered_set = {(m, p) for m, p in registered_routes()}
    surplus = []
    for path, methods in paths.items():
        for method in methods:
            key = (method.upper(), path)
            if key not in registered_set:
                surplus.append(f"{method.upper()} {path}")

    if missing or security_bad or surplus:
        for line in missing:
            print("missing:", line)
        for line in security_bad:
            print("security:", line)
        for line in surplus:
            print("surplus:", line)
        return 1
    print(f"ok: {len(registered_routes())} operations match openapi + security policy")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
