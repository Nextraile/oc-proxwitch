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
  check_size AGENTS.md 100
fi
if [[ -f README.md ]]; then
  check_size README.md 250
fi
if [[ -f CONTRIBUTING.md ]]; then
  check_size CONTRIBUTING.md 150
fi

while IFS= read -r -d '' f; do
  check_size "$f" 300
done < <(find docs -name '*.md' -print0)

exit "$fail"
