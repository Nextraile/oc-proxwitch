#!/usr/bin/env bash
set -euo pipefail

fail=0

# --- Link check ---
if ! command -v lychee >/dev/null 2>&1; then
  echo "LINK VIOLATION: lychee not found on PATH. Install: cargo install lychee --locked" >&2
  fail=1
else
  if ! lychee --offline --no-progress --include-fragments \
    docs/ AGENTS.md CONTRIBUTING.md README.md; then
    echo "LINK VIOLATION: lychee reported broken links" >&2
    fail=1
  fi
fi

# --- Size check ---
check_size() {
  local file="$1" limit="$2"
  local lines
  lines=$(wc -l < "$file")
  if (( lines > limit )); then
    echo "SIZE VIOLATION: $file has $lines lines (limit: $limit)" >&2
    fail=1
  fi
}

if [[ -f AGENTS.md ]]; then
  check_size AGENTS.md 80
fi
if [[ -f README.md ]]; then
  check_size README.md 200
fi
if [[ -f CONTRIBUTING.md ]]; then
  check_size CONTRIBUTING.md 150
fi

while IFS= read -r -d '' f; do
  check_size "$f" 300
done < <(find docs -name '*.md' -print0)

# --- Environment variable documentation coverage ---
if [[ -f .env.example ]]; then
  env_fail=0
  env_count=0
  while IFS= read -r raw || [[ -n "$raw" ]]; do
    raw="${raw%$'\r'}"
    [[ "$raw" =~ ^[[:space:]]*# ]] && continue
    [[ "$raw" =~ ^[[:space:]]*$ ]] && continue
    if [[ "$raw" =~ ^[[:space:]]*([A-Za-z_][A-Za-z0-9_]*)= ]]; then
      key="${BASH_REMATCH[1]}"
      env_count=$((env_count + 1))
      if ! grep -Eq "(^|[^A-Za-z0-9_])${key}([^A-Za-z0-9_]|$)" README.md; then
        echo "ENV DOC VIOLATION: $key" >&2
        echo "  $key is set in .env.example but is missing from README.md; document it in the Configuration table (or README prose) with its default and purpose" >&2
        fail=1
        env_fail=1
      fi
    fi
  done < .env.example
  if (( env_fail == 0 )); then
    echo "ENV DOC OK: all $env_count .env.example keys are documented in README.md"
  fi
fi

if (( fail == 0 )); then
  echo "DOCS CHECK OK"
else
  echo "DOCS CHECK FAIL" >&2
fi
exit "$fail"
