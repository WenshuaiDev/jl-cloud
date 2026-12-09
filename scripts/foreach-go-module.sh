#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT_DIR"

if [[ $# -eq 0 ]]; then
  echo "usage: $0 <command> [args...]" >&2
  exit 2
fi

MODULES=()
while IFS= read -r module; do
  MODULES+=("$module")
done < <(awk '$1 ~ /^\.\// { sub(/^\.\//, "", $1); print $1 }' go.work)

if [[ ${#MODULES[@]} -eq 0 ]]; then
  echo "no modules found in go.work" >&2
  exit 1
fi

status=0
for module_dir in "${MODULES[@]}"; do
  echo "==> ${module_dir}: $*"
  if ! (cd "$module_dir" && "$@"); then
    status=1
  fi
done

exit "$status"
