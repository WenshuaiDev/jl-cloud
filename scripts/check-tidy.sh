#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT_DIR"

MODULES=()
while IFS= read -r module; do
  MODULES+=("$module")
done < <(awk '$1 ~ /^\.\// { sub(/^\.\//, "", $1); print $1 }' go.work)
status=0
for module_dir in "${MODULES[@]}"; do
  before=$( { cat "$module_dir/go.mod" 2>/dev/null || true; cat "$module_dir/go.sum" 2>/dev/null || true; } | shasum -a 256 | awk '{print $1}' )
  echo "==> ${module_dir}: go mod tidy check"
  ./scripts/tidy-go-module.sh "$module_dir"
  after=$( { cat "$module_dir/go.mod" 2>/dev/null || true; cat "$module_dir/go.sum" 2>/dev/null || true; } | shasum -a 256 | awk '{print $1}' )
  if [[ "$before" != "$after" ]]; then
    echo "go.mod/go.sum are not tidy in ${module_dir}; changes were left in place for inspection" >&2
    status=1
  fi
done
exit "$status"
