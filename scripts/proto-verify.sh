#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT_DIR"
source "$ROOT_DIR/scripts/resolve-buf.sh"

for module_dir in iot-platform/contracts iot-platform/controlapi; do
  echo "==> ${module_dir}: buf format"
  (cd "$module_dir" && "$BUF_BIN" format --diff --exit-code .)

  echo "==> ${module_dir}: buf lint"
  (cd "$module_dir" && "$BUF_BIN" lint .)
done

./scripts/proto-breaking.sh
./scripts/proto-generate.sh

if [[ "${CI:-false}" == "true" ]]; then
  if [[ -n $(git status --porcelain -- iot-platform/contracts/gen iot-platform/controlapi/gen) ]]; then
    echo "generated protobuf artifacts are stale; run ./scripts/proto-generate.sh" >&2
    git status --short -- iot-platform/contracts/gen iot-platform/controlapi/gen >&2
    exit 1
  fi
fi
