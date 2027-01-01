#!/usr/bin/env bash
# SPEC-0041 T019: pre-main contract guard (mechanism-first, governance live §3).
# Rule (AGENTS §5, contracts/ai/cb/BINDING.md):
#   - feature/dev branches MAY bind the frozen C-B draft (pseudo-version require
#     + local replace), keyed by the BINDING registration;
#   - the CONTRACT reference in go.mod at a main merge MUST be a formal
#     contracts/ai tag: no draft pseudo-version (-0.<date>-<sha>), no local
#     path replace, no prerelease suffix.
# Wired into `make verify` (always safe off-main) and the main-merge checklist.
# Decision logic lives in decide() and is exercised by an embedded 4-state
# self-test on every run (parity with gin check-contracts-ai.sh --self-test;
# SPEC-0041 CODE-REVIEW F2).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

# decide <gomod-file> <branch-label> ; exit 0 = allowed, 1 = blocked
decide() {
  local gomod="$1" branch="$2" fail=0
  if [ "$branch" != "main" ]; then
    echo "pre-main-guard: branch=$branch — draft binding allowed (registration: contracts/ai/cb/BINDING.md)"
    return 0
  fi
  if grep -qE '^replace[[:space:]]+github.com/lWoHvYe/mall-ai/contracts/ai[[:space:]]+=>' "$gomod"; then
    echo "BLOCK: go.mod carries a local replace for contracts/ai (draft binding must not reach main)" >&2
    fail=1
  fi
  if grep -E '^[[:space:]]*github.com/lWoHvYe/mall-ai/contracts/ai[[:space:]]+v[^[:space:]]+' "$gomod" | grep -qE -- '-(0\.|pre|alpha|beta|rc)'; then
    echo "BLOCK: contracts/ai referenced by pseudo/prerelease version on main (formal tag required)" >&2
    fail=1
  fi
  if ! grep -E '^[[:space:]]*github.com/lWoHvYe/mall-ai/contracts/ai[[:space:]]+v[0-9]+\.[0-9]+\.[0-9]+$' "$gomod" >/dev/null; then
    echo "BLOCK: contracts/ai require is not a clean formal tag (expected vX.Y.Z)" >&2
    fail=1
  fi
  [ "$fail" -eq 0 ] && echo "pre-main-guard: main — contracts/ai reference is a formal tag"
  return $fail
}

# --- embedded self-test (4 states) ---
selftest() {
  local dir tmpfail=0
  dir="$(mktemp -d)"
  printf 'module m\n\nrequire (\n\tgithub.com/lWoHvYe/mall-ai/contracts/ai v1.0.1-0.20270101073409-e52bc1ceb10b\n)\n\nreplace github.com/lWoHvYe/mall-ai/contracts/ai => ./contracts/ai\n' > "$dir/draft.go.mod"
  printf 'module m\n\nrequire (\n\tgithub.com/lWoHvYe/mall-ai/contracts/ai v1.0.1-0.20270101073409-e52bc1ceb10b\n)\n' > "$dir/pseudo.go.mod"
  printf 'module m\n\nrequire (\n\tgithub.com/lWoHvYe/mall-ai/contracts/ai v1.1.0\n)\n' > "$dir/tag.go.mod"
  # 1) dev branch with draft binding => allow
  decide "$dir/draft.go.mod" "feature/x" >/dev/null 2>&1 || { echo "self-test FAILED: dev+draft must pass" >&2; tmpfail=1; }
  # 2) main + local replace => block
  decide "$dir/draft.go.mod" "main" >/dev/null 2>&1 && { echo "self-test FAILED: main+replace must block" >&2; tmpfail=1; }
  # 3) main + pseudo-version => block
  decide "$dir/pseudo.go.mod" "main" >/dev/null 2>&1 && { echo "self-test FAILED: main+pseudo must block" >&2; tmpfail=1; }
  # 4) main + formal tag => allow
  decide "$dir/tag.go.mod" "main" >/dev/null 2>&1 || { echo "self-test FAILED: main+tag must pass" >&2; tmpfail=1; }
  rm -rf "$dir"
  [ "$tmpfail" -eq 0 ] && echo "pre-main-guard: self-test OK (4 states)"
  return $tmpfail
}

selftest || exit 1

branch="$(git rev-parse --abbrev-ref HEAD)"
decide go.mod "$branch"
exit $?
