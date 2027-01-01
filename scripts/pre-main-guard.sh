#!/usr/bin/env bash
# SPEC-0041 T019: pre-main contract guard (mechanism-first, governance live §3).
# Rule (AGENTS §5, contracts/ai/cb/BINDING.md):
#   - feature/dev branches MAY bind the frozen C-B draft (pseudo-version require
#     + local replace), keyed by the BINDING registration;
#   - the CONTRACT reference in go.mod at a main merge MUST be a formal
#     contracts/ai tag: no draft pseudo-version (-0.<date>-<sha>), no local
#     path replace, no prerelease suffix.
# Wired into `make verify` (always safe off-main) and the main-merge checklist.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

branch="$(git rev-parse --abbrev-ref HEAD)"
if [ "$branch" != "main" ]; then
  echo "pre-main-guard: branch=$branch — draft binding allowed (registration: contracts/ai/cb/BINDING.md)"
  exit 0
fi

fail=0
if grep -qE '^replace[[:space:]]+github.com/lWoHvYe/mall-ai/contracts/ai[[:space:]]+=>' go.mod; then
  echo "BLOCK: go.mod carries a local replace for contracts/ai (draft binding must not reach main)" >&2
  fail=1
fi
if grep -E '^[[:space:]]*github.com/lWoHvYe/mall-ai/contracts/ai[[:space:]]+v[^[:space:]]+' go.mod | grep -qE -- '-(0\.|pre|alpha|beta|rc)'; then
  echo "BLOCK: contracts/ai referenced by pseudo/prerelease version on main (formal tag required)" >&2
  fail=1
fi
if ! grep -E '^[[:space:]]*github.com/lWoHvYe/mall-ai/contracts/ai[[:space:]]+v[0-9]+\.[0-9]+\.[0-9]+$' go.mod >/dev/null; then
  echo "BLOCK: contracts/ai require is not a clean formal tag (expected vX.Y.Z)" >&2
  fail=1
fi
[ "$fail" -eq 0 ] && echo "pre-main-guard: main — contracts/ai reference is a formal tag"
exit $fail
