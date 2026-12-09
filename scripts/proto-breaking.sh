#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT_DIR"
source "$ROOT_DIR/scripts/resolve-buf.sh"

BASE_REF=${1:-}
if [[ -z "$BASE_REF" ]]; then
  if [[ -n "${GITHUB_BASE_REF:-}" ]]; then
    BASE_REF="origin/${GITHUB_BASE_REF}"
  elif git rev-parse --verify --quiet origin/develop >/dev/null; then
    BASE_REF="origin/develop"
  elif git rev-parse --verify --quiet origin/main >/dev/null; then
    BASE_REF="origin/main"
  elif git rev-parse --verify --quiet HEAD^ >/dev/null; then
    BASE_REF="HEAD^"
  else
    echo "no protobuf breaking-change baseline available; skipping"
    exit 0
  fi
fi

status=0
for module_dir in iot-platform/contracts iot-platform/controlapi; do
  if ! git cat-file -e "${BASE_REF}:${module_dir}/buf.yaml" 2>/dev/null; then
    echo "==> ${module_dir}: no buf baseline at ${BASE_REF}; bootstrap skip"
    continue
  fi

  echo "==> ${module_dir}: "$BUF_BIN" breaking against ${BASE_REF}"
  if ! "$BUF_BIN" breaking "$module_dir" --against ".git#ref=${BASE_REF},subdir=${module_dir}"; then
    status=1
  fi
done

exit "$status"
